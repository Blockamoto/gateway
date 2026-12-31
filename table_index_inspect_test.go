package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestRC11ArchiveInspection is an opt-in preflight for a whole, contiguous
// archive with all four original lookups. Use a quiescent profile. It never
// opens a database for writing, acquires ownership or attempts repair.
// Validate every directory and sample payloads at piece boundaries, interiors
// and selected milestones. Opt into the full page scan separately.
func TestRC11ArchiveInspection(t *testing.T) {
	root := os.Getenv("GATEWAY_RC11_INSPECT")
	if root == "" {
		t.Skip("set GATEWAY_RC11_INSPECT to a complete profile")
	}
	if !filepath.IsAbs(root) {
		t.Fatal("use an absolute profile path")
	}
	ctx := t.Context()
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin")}
	// Read only the two supported presets. The reader for an earlier
	// candidate belongs to that candidate's own checkout.
	data, err := os.ReadFile(filepath.Join(root, candidateProfileFile))
	if err != nil || string(data) != candidateProfileData {
		t.Fatal("expected a complete profile for", gatewayCandidate, err)
	}
	a.sourcesOnly = candidateStartsBlank()
	p, err := a.pinTableStoreLocked()
	if err != nil || p.legacyTransactions {
		t.Fatal("unknown storage", err)
	}
	if err = p.pinTransactions(); err != nil {
		t.Fatal(err)
	}
	if err = p.resolveTimeline(); err != nil {
		t.Fatal(err)
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		t.Fatal(e)
	}
	defer v.close()
	heads := map[string]locatorHead{}
	points := []int64{0, 1, 9, 170, 91842, 91880, 250000, 481824, 709632, 761249, 830000, 980000}
	var last int64 = -1
	nfiles := 0
	full := os.Getenv("GATEWAY_RC11_ALL_PAGES") == "1"
	var groups, pages, physical int64
	var scratch []byte
	var stream *bufio.Reader
	if full {
		scratch = make([]byte, coreBlockMessageBytes)
		stream = bufio.NewReaderSize(nil, 1<<20)
	}
	for _, id := range locatorIDs {
		h, e := readLocatorHead(p, id)
		if e != nil || len(h.Pieces) == 0 {
			t.Fatalf("%s head: %v", id, e)
		}
		if e = h.checkCoverage(ctx, p, v); e != nil {
			t.Fatalf("%s coverage: %v", id, e)
		}
		for _, part := range slices.Concat(h.Pieces, h.Runs) {
			r, e := part.open(p, id)
			if e != nil {
				t.Fatalf("%s part %s: %v", id, part.Name, e)
			}
			if full {
				verifyRC11Part(t, r, scratch, stream)
				groups += int64(r.count())
				pages += int64(r.pages(id))
				physical += part.bytes(id)
				if nfiles%25 == 0 {
					t.Logf("checked %s through file %d (%d bytes)", id, nfiles+1, physical)
				}
			} else {
				r.close()
			}
			nfiles++
		}
		var next int64
		for _, q := range h.Pieces {
			if q.Owner != "" {
				continue
			}
			if q.From != next {
				t.Fatalf("gap in %s at %d", id, next)
			}
			points = append(points, q.From, q.To, (q.From+q.To)/2)
			next = q.To + 1
		}
		if next == 0 || (last != -1 && next-1 != last) {
			t.Fatalf("%s has a different checkpoint at %d", id, next-1)
		}
		last = next - 1
		t.Logf("%s revision=%s through=%d pieces=%d runs=%d", id, h.Revision, last, len(h.Pieces), len(h.Runs))
		heads[id] = h
	}
	if full {
		t.Logf("checksummed groups=%d pages=%d file_bytes=%d", groups, pages, physical)
	}
	slices.Sort(points)
	var count, lookups int
	var bytesRead, transactions, outputs, inputs int64
	for _, height := range slices.Compact(points) {
		if height > last {
			break
		}
		target, e := v.at(height)
		if e != nil || !target.LocalHeader {
			t.Fatalf("height %d: %v", height, e)
		}
		receipt, e := rawBodyCatalogReceipt(ctx, root, target)
		if e != nil || receipt == nil {
			t.Fatalf("catalog %d: %v", height, e)
		}
		raw, body, e := readRawSegment(root, target, receipt)
		if e != nil {
			t.Fatalf("block %d: %v", height, e)
		}
		var batches []*locatorBatch
		for _, id := range locatorIDs {
			batches = append(batches, &locatorBatch{ID: id, From: height})
		}
		if e = projectCheckedBlock(ctx, &body, batches); e != nil {
			t.Fatalf("project %d: %v", height, e)
		}
		for _, b := range batches {
			saved, e := heads[b.ID].position(ctx, p, target)
			if e != nil {
				t.Fatalf("read %s at %d: %v", b.ID, height, e)
			}
			want, e := decodeLocatorBlock(b.ID, b.Blocks[0])
			if e != nil || saved.hash != want.hash || saved.digest != want.digest || saved.size != want.size || saved.transactions != want.transactions || saved.rows != want.rows || !bytes.Equal(saved.parents, want.parents) || !bytes.Equal(saved.positions, want.positions) {
				t.Fatalf("recipe disagrees with %s at %d: %v", b.ID, height, e)
			}
			switch b.ID {
			case locatorTransactions:
				transactions += int64(saved.rows)
			case locatorInputs:
				inputs += int64(saved.rows)
			case locatorOutputs:
				outputs += int64(saved.rows)
			case locatorSpenders:
				d := saved.outputs
				if d.mask == 0 {
					break
				} // pre-directory search run
				if d.count != body.OutputCount {
					t.Fatal("output count", height)
				}
				// Check each short hint against its corresponding full
				// transaction key. Also invert one hint per sampled block.
				if d.compact() {
					for i, tx := range body.Transactions {
						if !bytes.Equal(d.keys[i*4:][:4], batches[0].Keys[i][:4]) || tx.Index != i {
							t.Fatal("position hint", height, i)
						}
					}
					i := len(body.Transactions) / 2
					id, e := heads[locatorTransactions].reverseTransaction(ctx, p, target, i, d.keys[i*4:][:4])
					if e != nil || id != body.Transactions[i].TxID {
						t.Fatal("transaction identity", height, i, e)
					}
				} else {
					expected, e := outputDirectoryFor(&body, d.mask)
					if e != nil || !bytes.Equal(expected[outputHeader:outputHeader+len(d.keys)], d.keys) || !bytes.Equal(expected[outputHeader+len(d.keys):], d.counts) {
						t.Fatal("standalone output directory", height, e)
					}
				}
			}
		}
		if count%10 == 0 || height == 170 || height == last {
			j := len(body.Transactions) - 1
			tx := body.Transactions[j]
			hits, e := heads[locatorTransactions].search(ctx, p, v, tx.TxID, nil)
			if e != nil || !slices.ContainsFunc(hits, func(m locatorMatch) bool { return m.Height == height && m.Tx == j }) {
				t.Fatalf("transaction search at %d: %v", height, e)
			}
			lookups++
			if !tx.Coinbase {
				in := tx.Inputs[0]
				hits, e = heads[locatorSpenders].search(ctx, p, v, in.PrevTxID, &in.PrevVout)
				if e != nil || !slices.ContainsFunc(hits, func(m locatorMatch) bool { return m.Height == height && m.Tx == j && m.Input != nil && *m.Input == 0 }) {
					t.Fatalf("spender search at %d: %v", height, e)
				}
				lookups++
			}
		}
		count++
		bytesRead += int64(len(raw))
	}
	t.Logf("directories=%d blocks=%d bytes=%d transactions=%d inputs=%d outputs=%d search_hits=%d", nfiles, count, bytesRead, transactions, inputs, outputs, lookups)
}

// Verify the stored group and page checksums in file order. Use bounded
// read-ahead to avoid a separate small disk read for each search page.
// Positions still get compared to the compiled recipes in the sample pass.
func verifyRC11Part(t *testing.T, r *locatorPart, scratch []byte, stream *bufio.Reader) {
	defer r.close()
	stream.Reset(io.NewSectionReader(r.file, int64(len(locatorMagic)), r.Data+r.keyBytes(r.id)))
	var prev, rows int64
	missing := r.omit(r.id)
	for i := 0; i < r.count(); i++ {
		ent, e := r.groupEntry(i)
		if e != nil {
			t.Fatal(r.id, r.Name, i, e)
		}
		end := int64(binary.LittleEndian.Uint32(ent))
		size := end - prev + int64(missing)
		if end <= prev || end > r.Data || size < locatorBlockHeader || size > int64(len(scratch)) {
			t.Fatal(r.id, r.Name, i, "invalid group size")
		}
		block := scratch[:size]
		if _, e = io.ReadFull(stream, block[missing:]); e != nil {
			t.Fatal(r.id, r.Name, i, e)
		}
		if missing > 0 {
			if e = r.restore(block, r.From+int64(i), nil); e != nil {
				t.Fatal(r.id, r.Name, i, e)
			}
		}
		if sha256.Sum256(block) != [32]byte(ent[4:]) {
			t.Fatal(r.id, r.Name, i, "group checksum")
		}
		decoded, e := decodeLocatorBlock(r.id, block)
		if e != nil {
			t.Fatal(r.id, r.Name, i, e)
		}
		rows += int64(decoded.rows)
		prev = end
	}
	if prev != r.Data || (!r.Search && rows != r.Rows) {
		t.Fatal(r.id, r.Name, "group totals")
	}
	prev = 0
	for i := 0; i < r.pages(r.id); i++ {
		from, end, want, e := r.keySpan(i)
		if e != nil || from != prev || end <= from || end-from > int64(len(scratch)) {
			t.Fatal(r.id, r.Name, i, "invalid key span", e)
		}
		page := scratch[:end-from]
		if _, e = io.ReadFull(stream, page); e != nil {
			t.Fatal(r.id, r.Name, i, e)
		}
		if sha256.Sum256(page) != want {
			t.Fatal(r.id, r.Name, i, "page checksum")
		}
		prev = end
	}
	if prev != r.keyBytes(r.id) {
		t.Fatal(r.id, r.Name, "key totals")
	}
}
