package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

// Exercise the transitions between widths without requiring an unusually
// large mainnet block in the public test fixtures.
func TestLocatorCompactChildBoundaries(t *testing.T) {
	for _, tc := range []struct{ extra, width int }{
		{0, 0}, {1, 1}, {255, 1}, {256, 2}, {65535, 2}, {65536, 3}, {110000, 3},
	} {
		const txs = 4
		rows := tc.extra + txs
		if got := locatorBoundaryWidth(rows, txs); got != tc.width {
			t.Fatalf("extra=%d width=%d", tc.extra, got)
		}
		for _, id := range []string{locatorInputs, locatorOutputs} {
			size := 9
			if id == locatorInputs {
				size = 41
			}
			if size*rows+100 > coreBlockMessageBytes {
				continue
			}
			for _, heavy := range []int{0, 2, 3} {
				data := make([]byte, locatorBlockHeader)
				binary.LittleEndian.PutUint32(data[64:], uint32(size*rows+100))
				binary.LittleEndian.PutUint32(data[68:], txs)
				binary.LittleEndian.PutUint32(data[72:], uint32(rows))
				before := 0
				for tx := 1; tx < txs; tx++ {
					if tx > heavy {
						before = tc.extra
					}
					data = appendLocatorBoundary(data, tc.width, before)
				}
				if len(data) != locatorBlockHeader+(txs-1)*tc.width {
					t.Fatal("wrong boundary width")
				}
				for i := 0; i < rows; i++ {
					data = addLocator(data, 90+i*size)
				}
				b, err := decodeLocatorBlock(id, data)
				if err != nil || b.checkOrder(id) != nil {
					t.Fatalf("decode %s %+v %v", id, tc, err)
				}
				pos := 0
				for tx := 0; tx < txs; tx++ {
					count := 1
					if tx == heavy {
						count += tc.extra
					}
					for _, child := range []int{0, count - 1} {
						start, _, n, e := b.at(tx, child)
						if e != nil || start != 90+(pos+child)*size || n != count {
							t.Fatal(tc, id, tx, child, start, n, e)
						}
					}
					if _, _, _, e := b.at(tx, count); !errors.Is(e, errLocatorOrdinal) {
						t.Fatal("out-of-range child accepted", e)
					}
					pos += count
				}
				if _, e := decodeLocatorBlock(id, data[:len(data)-1]); !errors.Is(e, errLocatorDamage) {
					t.Fatal("short vector accepted")
				}
			}
		}
	}
	data := make([]byte, locatorBlockHeader+3+5*locatorStride)
	binary.LittleEndian.PutUint32(data[64:], 1000)
	binary.LittleEndian.PutUint32(data[68:], 4)
	binary.LittleEndian.PutUint32(data[72:], 5)
	data[locatorBlockHeader] = 1 // two children in tx 0
	// The next zero would give tx 1 no children.
	b, e := decodeLocatorBlock(locatorOutputs, data)
	if e != nil || !errors.Is(b.checkOrder(locatorOutputs), errLocatorDamage) {
		t.Fatal("bad interior boundary", e)
	}
	if _, _, _, e = b.at(1, 0); !errors.Is(e, errLocatorDamage) {
		t.Fatal("empty transaction accepted", e)
	}
	binary.LittleEndian.PutUint32(data[72:], 3)
	if _, e = decodeLocatorBlock(locatorInputs, data); !errors.Is(e, errLocatorDamage) {
		t.Fatal("fewer children than transactions")
	}
}

func TestLocatorExactSpentOutputWidths(t *testing.T) {
	const id = locatorSpenders
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	hash := strings.Repeat("03", 32)
	var parts []*locatorPart
	var expected []locatorKey
	for i, tc := range []struct {
		out   uint32
		zeros uint8
	}{
		{0, 4}, {1, 3}, {255, 3}, {256, 2}, {65535, 2}, {65536, 1}, {16777215, 1}, {16777216, 0}, {0xffffffff, 0},
	} {
		height := int64(i + 7)
		key, e := newLocatorKey(hash, tc.out, height, 5, 4096, true)
		if e != nil {
			t.Fatal(e)
		}
		expected = append(expected, key)
		data := make([]byte, locatorBlockHeader)
		binary.LittleEndian.PutUint32(data[72:], 1)
		batch := &locatorBatch{ID: id, From: height, Blocks: [][]byte{data}, Keys: []locatorKey{key}}
		fresh := batch.part(fieldRunTrack{ID: id})
		_, write := planLocatorRun(nil, fresh)
		r := write.replace
		r.Name = indexDigest(i)
		if r.VoutZeros != tc.zeros || r.width(id) != 40-int(tc.zeros) {
			t.Fatal(tc, r)
		}
		if e := publishTestPiece(t.Context(), &r, p, id, []*locatorPart{fresh}); e != nil {
			t.Fatal(e)
		}
		part, e := r.open(p, id)
		if e != nil {
			t.Fatal(e)
		}
		defer part.close()
		parts = append(parts, part)
		hits := 0
		if e := part.eachMatch(t.Context(), key[:36], func(row []byte) error {
			if !bytes.Equal(key[:], row) {
				t.Fatal("unequal decoded key", tc)
			}
			hits++
			return nil
		}); e != nil || hits != 1 {
			t.Fatal(tc, hits, e)
		}
		if tc.zeros > 0 {
			alias := key
			alias[32] = 0x80
			if r.fitsKey(alias[:36]) || r.appendKey(nil, id, alias[:]) != nil {
				t.Fatal("lossy encoding", tc)
			}
			if e := part.eachMatch(t.Context(), alias[:36], func([]byte) error { t.Fatal("aliased distinct outpoint", tc); return nil }); e != nil {
				t.Fatal(tc, e)
			}
		}
	}
	// Mixed-width cursors must yield exact full keys in numeric output order.
	r := locatorPiece{Search: true, Name: indexDigest("wider merge"), From: 7, To: 15, Rows: int64(len(parts))}
	if e := publishTestPiece(t.Context(), &r, p, id, parts); e != nil {
		t.Fatal(e)
	}
	part, e := r.open(p, id)
	if e != nil {
		t.Fatal(e)
	}
	defer part.close()
	cursor := locatorCursor{part: part}
	for _, want := range expected {
		if e := cursor.advance(); e != nil || !bytes.Equal(cursor.next, want[:]) {
			t.Fatal("merged key mismatch", e)
		}
	}
	if e := cursor.advance(); e != nil || cursor.next != nil {
		t.Fatal("unexpected extra rows", e)
	}
	// A width derived from an earlier run may no longer fit after a merge.
	r.Name = indexDigest("bad compact merge")
	r.VoutZeros = 1
	if e := publishTestPiece(t.Context(), &r, p, id, parts); !errors.Is(e, errLocatorDamage) {
		t.Fatal("narrow merge accepted", e)
	}
}
