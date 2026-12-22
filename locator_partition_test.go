package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Interrupt the writer after at least two bands were written. Reopening must
// see the old IDs only. Retry must reclaim unpublished pieces and locate the
// same real transactions without a second copy of any key.
func TestLocatorBandPublicationRecovery(t *testing.T) {
	const id = locatorTransactions
	ctx := t.Context()
	a, _, blocks := readyFixture(t, 170)
	p := windowPin(t, a)
	p.live = false
	tr := fieldRunTrack{ID: id, From: 0, To: 170}
	h, e := readLocatorHead(p, id)
	if e != nil {
		t.Fatal(e)
	}
	first := locatorBatchForTest(t, blocks, id, 0, 0)
	if e = h.append(ctx, p, tr, first); e != nil {
		t.Fatal(e)
	}
	h, e = readLocatorHead(p, id)
	if e != nil {
		t.Fatal(e)
	}
	q := locatorBatchForTest(t, blocks, id, 1, 170)
	part := q.part(tr)
	save := func(c context.Context, pin tableStorePin) error {
		keep, op := locatorCombine(h.Pieces, part)
		return h.replaceAt(c, pin, keep, []locatorWrite{op}, 1)
	}
	fault := p
	partial, cancel := context.WithCancel(ctx)
	defer cancel()
	files := 0
	fault.observeTemp = func(path, name string) {
		if filepath.Ext(path) == ".loc" {
			files++
			if files == 4 {
				cancel()
			}
		}
	}
	if e = save(partial, fault); !errors.Is(e, context.Canceled) {
		t.Fatal("split did not cancel", files, e)
	}
	old, e := readLocatorHead(p, id)
	if e != nil || old.Revision != h.Revision {
		t.Fatal("previous manifest lost", e)
	}
	if hits, _, e := a.locatorSearch(ctx, id, hex.EncodeToString(first.Keys[0][:32]), nil); e != nil || len(hits) != 1 || hits[0].Height != 0 {
		t.Fatal("old ID", hits, e)
	}
	if hits, _, e := a.locatorSearch(ctx, id, hex.EncodeToString(q.Keys[0][:32]), nil); e != nil || len(hits) != 0 {
		t.Fatal("partial publication", hits, e)
	}
	if e = save(ctx, p); e != nil {
		t.Fatal(e)
	}
	next, e := readLocatorHead(p, id)
	if e != nil || len(next.Runs) != locatorBands+1 {
		t.Fatal("wrong replacement", len(next.Runs), e)
	}
	names, e := filepath.Glob(locatorPath(p, id, "*.loc"))
	if e != nil || len(names) != len(next.Runs)+len(next.Pieces) {
		t.Fatal("unpublished pieces not reclaimed", len(names), e)
	}
	for _, key := range q.Keys {
		hits, _, e := a.locatorSearch(ctx, id, hex.EncodeToString(key[:32]), nil)
		if e != nil || len(hits) != 1 || hits[0].Height != int64(binary.BigEndian.Uint32(key[32:])) || hits[0].Tx != int(binary.BigEndian.Uint16(key[36:])) {
			t.Fatal("missing real transaction", hits, e)
		}
	}
}

// Generate already sorted synthetic keys to stress file routing and merges.
// This is a storage test. It does not use the generated keys as chain data.
func locatorBandBatch(id string, from int64, heights, perBand int, vout uint32) *locatorBatch {
	rows := locatorBands * perBand
	q := &locatorBatch{ID: id, From: from, Keys: make([]locatorKey, rows*heights)}
	width := locatorKeyWidth(id)
	for h := 0; h < heights; h++ {
		b := make([]byte, locatorBlockHeader)
		binary.LittleEndian.PutUint32(b[72:], uint32(rows))
		if id == locatorTransactions {
			binary.LittleEndian.PutUint32(b[64:], uint32(85+60*rows))
			binary.LittleEndian.PutUint32(b[68:], uint32(rows))
			for i := 0; i < rows; i++ {
				b = addLocator(b, 81+i*60)
			}
		}
		q.Blocks = append(q.Blocks, b)
	}
	for i := range q.Keys {
		key := &q.Keys[i]
		ordinal := i / heights
		prefix := uint32(ordinal/perBand) << locatorBandShift
		low := ordinal % perBand
		// Include both sides of the exact cut. Keys repeat across heights.
		if low == perBand-1 {
			prefix |= 1<<locatorBandShift - 1
		} else {
			prefix += uint32(low)
		}
		binary.BigEndian.PutUint32(key[:], prefix)
		if id == locatorSpenders {
			binary.BigEndian.PutUint32(key[32:], vout)
		}
		binary.BigEndian.PutUint32(key[width:], uint32(from+int64(i%heights)))
		binary.BigEndian.PutUint16(key[width+4:], uint16(ordinal))
	}
	return q
}

func TestLocatorBandCutsAndMergedSearch(t *testing.T) {
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		t.Run(id, func(t *testing.T) {
			a, _, _ := readyFixture(t, 1)
			p := windowPin(t, a)
			p.live = false
			ctx := t.Context()
			tr := fieldRunTrack{ID: id}
			const n = 197
			var h locatorHead
			for i := 0; i < locatorBandFanIn+locatorBands; i++ {
				var e error
				h, e = readLocatorHead(p, id)
				if e != nil {
					t.Fatal(e)
				}
				split := int64(1)
				per := n
				if i >= locatorBandFanIn {
					split = locatorSplitBytes
					per = 2
				}
				q := locatorBandBatch(id, int64(i), 1, per, 0)
				part := q.part(tr)
				op := locatorWrite{replace: part.locatorPiece, batch: part}
				op.replace.VoutZeros = 0
				if e = h.replaceAt(ctx, p, h.Pieces, []locatorWrite{op}, split); e != nil {
					t.Fatal(i, e)
				}
			}
			h, e := readLocatorHead(p, id)
			if e != nil {
				t.Fatal(e)
			}
			var sealed int
			for _, r := range h.Runs {
				if r.band() >= 0 {
					sealed++
					if r.Rows != n*locatorBandFanIn || r.Low != uint32(r.band())<<locatorBandShift || r.High != r.Low+(1<<locatorBandShift-1) {
						t.Fatal("bounds", r)
					}
				}
			}
			if sealed != locatorBands {
				t.Fatal("expected all groups to consolidate", sealed)
			}
			rowKeys := locatorBandBatch(id, 0, 1, n, 0).Keys
			for i, key := range rowKeys {
				if i%n != 0 && i%n != 1 && i%n != n-1 {
					continue
				}
				w := locatorKeyWidth(id)
				matches := 0
				if e := h.visitSearch(ctx, p, key[:w], func(row []byte) error {
					if !bytes.Equal(key[:w], row[:w]) {
						t.Fatal("wrong key")
					}
					matches++
					return nil
				}); e != nil {
					t.Fatal(e)
				}
				want := locatorBandFanIn
				if i%n != 1 {
					want += locatorBands
				}
				if matches != want {
					t.Fatal("lost repeated ID", i, matches, want)
				}
			}
		})
	}
}

func TestLocatorProductionSplitSize(t *testing.T) {
	if os.Getenv("GATEWAY_RC10_LARGE_SPLIT") != "1" {
		t.Skip("opt in to a 12-million-row file merge")
	}
	const id = locatorTransactions
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	ctx := t.Context()
	tr := fieldRunTrack{ID: id}
	const heights = 384
	const per = 1024
	for i := 0; i < 4; i++ {
		h, e := readLocatorHead(p, id)
		if e != nil {
			t.Fatal(e)
		}
		q := locatorBandBatch(id, int64(i*heights), heights, per, 0)
		if e = h.append(ctx, p, tr, q); e != nil {
			t.Fatal(i, e)
		}
	}
	h, e := readLocatorHead(p, id)
	if e != nil || len(h.Runs) != locatorBands {
		t.Fatal("production partition failed", len(h.Runs), e)
	}
	for i, r := range h.Runs {
		if r.band() != i || r.Rows != 4*heights*per {
			t.Fatal("bad row count", i, r.Rows)
		}
		var id [32]byte
		binary.BigEndian.PutUint32(id[:], r.Low)
		seen := 0
		if e = h.visitSearch(ctx, p, id[:], func(row []byte) error {
			if int(binary.BigEndian.Uint32(row[32:])) != seen {
				t.Fatal("unordered hit", seen)
			}
			seen++
			return nil
		}); e != nil || seen != 4*heights {
			t.Fatal("duplicate mismatch", i, seen, e)
		}
	}
	t.Logf("verified %d synthetic rows in %d groups, %d search bytes", 4*heights*per*locatorBands, len(h.Runs), h.searchSize())
}
