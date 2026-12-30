package main

import (
	"bytes"
	"container/heap"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Only opt in with a known mainnet sample archive. The source is opened for
// reads only. Write individual positions in memory and compare each with a
// normal full parse, including outputs following variable scripts and witness.
func TestLocatorArchivedWirePositions(t *testing.T) {
	if os.Getenv("GATEWAY_RC9_SAMPLE_ROOT") == "" {
		t.Skip("set GATEWAY_RC9_SAMPLE_ROOT to a read-only sample directory")
	}
	heights := []int64{0, 1, 9, 168, 169, 170, 3309, 72046, 91842, 91880, 481824, 612000, 767430, 908657, 981101}
	if os.Getenv("GATEWAY_RC10_WIDE_SAMPLE") == "1" {
		for j := int64(0); j < 2048; j++ {
			heights = append(heights, (2*j+1)*981102/4096)
		}
	}
	var total, txs, ins, outs, segwit int64
	for _, h := range heights {
		v := rc9ArchiveSample(t, h)
		raw := v.verifiedRaw
		before := sha256.Sum256(raw)
		batches := make([]*locatorBatch, 4)
		for i, id := range locatorIDs {
			batches[i] = &locatorBatch{ID: id, From: h}
		}
		batches[3].outputs = outputRoles
		mask, e := parseBitcoinFields([]string{"header", savedValueID, savedScriptID})
		if e != nil {
			t.Fatal(e)
		}
		fields := &bitcoinFieldSet{meta: newBitcoinFieldMeta(h, h, mask), headers: []bitcoinHeaderRecord{{Header: [80]byte(raw[:80])}}}
		group := &fieldProjectionGroup{from: h, end: h, batches: batches}
		if e := fields.addProjectedBody(t.Context(), &v, group); e != nil {
			t.Fatal(h, e)
		}
		var blocks [4]locatorBlock
		for i, q := range batches {
			block, e := decodeLocatorBlock(q.ID, q.Blocks[0])
			if e != nil || block.digest != before {
				t.Fatal(h, q.ID, e)
			}
			blocks[i] = block
		}
		if len(fields.outputs) != v.OutputCount || len(fields.amounts) != v.OutputCount || blocks[3].outputs.count != v.OutputCount {
			t.Fatal("shared columns", h)
		}
		vin := 0
		for i, x := range v.Transactions {
			at, end, _, err := blocks[0].at(i, 0)
			if err != nil || end-at != x.Size || at != x.wireOffset || int32(binary.LittleEndian.Uint32(raw[at:])) != x.Version || binary.LittleEndian.Uint32(raw[end-4:]) != x.LockTime {
				t.Fatal("tx", h, i, err)
			}
			key := batches[0].Keys[i]
			if hex.EncodeToString(key[:32]) != x.TxID || int64(binary.BigEndian.Uint32(key[32:])) != h || int(binary.BigEndian.Uint16(key[36:])) != i {
				t.Fatal("TXID", h, i)
			}
			for j, in := range x.Inputs {
				off, _, count, e := blocks[1].at(i, j)
				if e != nil || off != in.wireOffset || count != len(x.Inputs) || in.Coinbase && (!isZero(raw[off:off+32]) || binary.LittleEndian.Uint32(raw[off+32:]) != 0xffffffff) || !in.Coinbase && (reverseHex(raw[off:off+32]) != in.PrevTxID || binary.LittleEndian.Uint32(raw[off+32:]) != in.PrevVout) {
					t.Fatal("input", h, i, j, e)
				}
				if !x.Coinbase {
					sk := batches[3].Keys[vin]
					vin++
					if hex.EncodeToString(sk[:32]) != in.PrevTxID || binary.BigEndian.Uint32(sk[32:]) != in.PrevVout || int64(binary.BigEndian.Uint32(sk[36:])) != h || int(binary.BigEndian.Uint16(sk[40:])) != i || int(binary.BigEndian.Uint16(sk[42:])) != j {
						t.Fatal("spend", h, i, j)
					}
				}
			}
			if i == len(v.Transactions)/2 {
				row, n, id, e := blocks[3].outputs.at(i, 0)
				if e != nil || row != blocks[2].boundary(i) || n != len(x.Outputs) || id != x.TxID {
					t.Fatal("output directory", h, i, e)
				}
			}
			for j, out := range x.Outputs {
				row := blocks[2].boundary(i) + j
				script := fields.scriptBytes(fields.outputs[row].Script)
				if fields.amounts[row] != out.ValueSats || !bytes.Equal(script, raw[out.scriptOffset:out.scriptOffset+len(out.ScriptPubKey)/2]) {
					t.Fatal("saved output mismatch", h, i, j)
				}
				off, _, count, e := blocks[2].at(i, j)
				if e != nil || off != out.wireOffset || count != len(x.Outputs) || binary.LittleEndian.Uint64(raw[off:]) != out.ValueSats {
					t.Fatal("amount", h, i, j, e)
				}
				if h == 3309 && i == 2 && j == 1 && (off != 841 || out.ValueSats != 4800000000) {
					t.Fatal("prior observed sample changed", off, out.ValueSats)
				}
			}
			if x.Segwit {
				segwit++
			}
		}
		if vin != blocks[3].rows || vin != v.InputCount-1 || !bytes.Equal(raw[:80], v.verifiedRawProof.Header[:]) || before != sha256.Sum256(raw) {
			t.Fatal("source changed", h)
		}
		total += int64(len(raw))
		txs += int64(len(v.Transactions))
		ins += int64(v.InputCount)
		outs += int64(v.OutputCount)
	}
	t.Logf("heights=%d bytes=%d tx=%d inputs=%d outputs=%d spends=%d segwit_tx=%d", len(heights), total, txs, ins, outs, ins-int64(len(heights)), segwit)
}

// Real disjoint runs exercise consolidation, expiry-independent lookup and
// duplicate historical TXIDs after the block bytes are gone. Only public
// headers enter the scratch profile. Never open an archive directory for write.
func TestLocatorSavedMainnetRuns(t *testing.T) {
	root := os.Getenv("GATEWAY_RC9_SAMPLE_ROOT")
	if root == "" || os.Getenv("GATEWAY_RC10_WIDE_SAMPLE") != "1" {
		t.Skip("requires optional read-only archive and wide sample")
	}
	ctx := t.Context()
	a, _, _ := readyFixture(t, 1)
	data, e := os.ReadFile(filepath.Join(root, "headers", "headers.bin"))
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(a.headersPath, data, 0600); e != nil {
		t.Fatal(e)
	}
	a.primeHeaderStatus()
	p := windowPin(t, a)
	p.live = false
	type probe struct {
		key    string
		h      int64
		tx     int
		offset int
		prev   string
		vout   uint32
		index  int
		amount uint64
		out    int
	}
	var probes []probe
	var txCount, spendCount, outCount int64
	var repeat string
	const count = 32
	starts := []int64{91722, 91800, 91880, 91842, 170, 570000, 880000, 240000, 870000, 781000, 500000, 940000, 910000, 861000, 660000, 981070}
	consecutive := os.Getenv("GATEWAY_RC10_CONSECUTIVE_SAMPLE") == "1"
	if consecutive {
		for i := range starts {
			starts[i] = 980000 + int64(i*count)
		}
	}
	for _, first := range starts {
		var batches []*locatorBatch
		for _, id := range locatorIDs {
			batches = append(batches, &locatorBatch{ID: id, From: first})
		}
		batches[3].outputs = outputSpend
		for height := first; height < first+count; height++ {
			body := rc9ArchiveSample(t, height)
			if height == 91842 {
				repeat = body.Transactions[0].TxID
			}
			if e = appendLocatorBlock(&body, batches...); e != nil {
				t.Fatal(e)
			}
			txCount += int64(len(body.Transactions))
			spendCount += int64(body.InputCount - 1)
			outCount += int64(body.OutputCount)
			i := len(body.Transactions) - 1
			tx := body.Transactions[i]
			v := probe{key: tx.TxID, h: height, tx: i, offset: tx.wireOffset, out: len(tx.Outputs) - 1}
			v.amount = tx.Outputs[v.out].ValueSats
			if !tx.Coinbase {
				v.index = len(tx.Inputs) - 1
				in := tx.Inputs[v.index]
				v.prev, v.vout = in.PrevTxID, in.PrevVout
			}
			probes = append(probes, v)
		}
		for _, batch := range batches {
			h, e := readLocatorHead(p, batch.ID)
			if e != nil {
				t.Fatal(e)
			}
			if batch.outputs != 0 {
				if e = batch.shareOutputKeys(ctx, p); e != nil {
					t.Fatal(e)
				}
			}
			if e = h.append(ctx, p, fieldRunTrack{ID: h.ID, From: first, To: first + count - 1}, batch); e != nil {
				t.Fatal(h.ID, first, e)
			}
		}
	}
	fieldRestart(t, a)
	if !consecutive {
		dup, _, e := a.locatorSearch(ctx, locatorTransactions, repeat, nil)
		if e != nil || len(dup) != 2 || dup[0].Height != 91812 || dup[1].Height != 91842 {
			t.Fatal("BIP30", dup, e)
		}
	}
	for i, v := range probes {
		hits, _, e := a.locatorSearch(ctx, locatorTransactions, v.key, nil)
		if e != nil || !slices.ContainsFunc(hits, func(m locatorMatch) bool {
			return m.Height == v.h && m.Tx == v.tx && m.Offset != nil && *m.Offset == v.offset
		}) {
			t.Fatal(i, v.h, v.tx, hits, e)
		}
		if v.prev != "" {
			hits, _, e = a.locatorSearch(ctx, locatorSpenders, v.prev, &v.vout)
			if e != nil || !slices.ContainsFunc(hits, func(m locatorMatch) bool {
				return m.Height == v.h && m.Tx == v.tx && m.Input != nil && *m.Input == v.index
			}) {
				t.Fatal(i, v.h, v.index, hits, e)
			}
		}
		if i%count == 0 {
			q := locatorQuery{ID: locatorOutputs, Height: &v.h, Tx: &v.tx, Child: &v.out, AmountOnly: true}
			result, e := a.readLocator(ctx, q)
			if e != nil || result.Verification != "location_only" || result.Value != nil {
				t.Fatal(i, "offline", result, e)
			}
			body := rc9ArchiveSample(t, v.h)
			if _, e = retainVerifiedRawBlock(ctx, a.dataDir, body, nil); e != nil {
				t.Fatal(e)
			}
			result, e = a.readLocator(ctx, q)
			if e != nil || result.Value == nil || *result.Value != v.amount || result.Length != 8 || result.Verification != "position_checked" {
				t.Fatal(i, "restored", result, e)
			}
		}
	}
	inv, e := a.locatorInventory(ctx)
	if e != nil || len(inv) != 4 || inv[0].Rows != txCount || inv[2].Rows != outCount || inv[3].Rows != spendCount {
		t.Fatal(inv, e)
	}
	for _, track := range inv {
		if track.State != "ready" {
			t.Fatal(track.ID, track.Message)
		}
		h, e := readLocatorHead(p, track.ID)
		if e != nil {
			t.Fatal(e)
		}
		if consecutive && len(h.Runs) > 0 {
			checkLocatorConsecutiveRecords(t, p, h)
		}
		var oldSize, oldSearch int64
		for _, s := range h.Pieces {
			if track.ID == locatorTransactions || track.ID == locatorSpenders {
				pages := (s.Rows + 1023) / 1024
				oldSearch += pages * 40
				if pages > 128 || s.count() > 128 {
					oldSearch += (pages + 127) / 128 * 40
					if s.count() <= locatorDirectoryFanout {
						// The prior shared directory needed a parent for the positions too.
						oldSize += int64(locatorLeaves(s.count()) * sha256.Size)
					}
				}
				if track.ID == locatorTransactions {
					oldSearch += s.Rows * 39
				} else {
					oldSearch += s.Rows * 46
				}
			}
			oldSize += s.bytes(track.ID)
		}
		if track.ID == locatorInputs || track.ID == locatorOutputs {
			// The initial layout saved a full three-byte start for each parent
			// and one sentinel per block. This comparison excludes manifests.
			oldSize = track.OffsetBytes + int64(len(probes))*locatorBlockHeader + (txCount+int64(len(probes)))*3
			for _, s := range h.Pieces {
				oldSize += int64(len(locatorMagic) + s.directorySize(track.ID))
			}
			if track.Bytes >= oldSize {
				t.Fatal("no saving for child boundaries", track.ID, track.Bytes, oldSize)
			}
		}
		if oldSearch > 0 && track.SearchBytes >= oldSearch {
			t.Fatalf("larger lookup structure %d >= %d", track.SearchBytes, oldSearch)
		}
		t.Logf("id=%s heights=%d rows=%d positions=%d bytes=%d search=%d old_search=%d old_total=%d runs=%d ranges=%d", track.ID, len(probes), track.Rows, track.OffsetBytes, track.Bytes, track.SearchBytes, oldSearch, oldSize+oldSearch, len(h.Runs), len(h.Pieces))
	}
}

// Golden digests from the unmodified RC10 reader on heights 980000..980511.
// Each hashes every decoded complete key and its location in sorted order.
// Only the physical storage representation may change.
func checkLocatorConsecutiveRecords(t *testing.T, p tableStorePin, h locatorHead) {
	t.Helper()
	want, count := "d45821c0d23aad25657de98ececc4d0b67c6e156a1caf34e6663fe3640d08ece", int64(2268274)
	if h.ID == locatorSpenders {
		want, count = "8666160669fcee0117a79ccee5c45aa3d23254a300bc59ee73a44517a1f4fa78", 4219675
	}
	digest := sha256.New()
	var before, after, rows int64
	var parts []*locatorPart
	for _, r := range h.Runs {
		before += r.Rows * int64(r.width(h.ID))
		after += r.keyBytes(h.ID)
		rows += r.Rows
		part, e := r.open(p, h.ID)
		if e != nil {
			t.Fatal(e)
		}
		defer part.close()
		parts = append(parts, part)
	}
	stream, e := newLocatorMerge(parts, 0)
	if e != nil {
		t.Fatal(e)
	}
	for len(stream) > 0 {
		cur := stream[0]
		digest.Write(cur.next)
		if e = cur.advance(); e != nil {
			t.Fatal(e)
		}
		if cur.next == nil {
			heap.Pop(&stream)
		} else if len(stream) > 1 {
			heap.Fix(&stream, 0)
		}
	}
	if got := hex.EncodeToString(digest.Sum(nil)); got != want || rows != count {
		t.Fatal(h.ID, rows, got)
	}
	if h.ID == locatorSpenders && after >= before || h.ID == locatorTransactions && after != before {
		t.Fatal("key storage", before, after)
	}
	t.Logf("%s verified %d records. Key bytes %d to %d", h.ID, rows, before, after)
}
