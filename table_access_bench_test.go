package main

import (
	"bytes"
	"encoding/binary"
	"slices"
	"sort"
	"testing"
)

// A benchmark-only sequential access baseline. Inputs are already verified,
// and every computed boundary is checked against the main parser in setup.
func sequentialTXStart(raw []byte, ordinal int) int {
	p := byteParser{b: raw, off: 80}
	n, _, err := p.varIntRaw()
	if err != nil || ordinal < 0 || uint64(ordinal) >= n {
		return -1
	}
	count := func() int {
		n, _, err := p.varIntRaw()
		if err != nil || n > rawSegmentBlockBytes {
			panic("invalid fixture length")
		}
		return int(n)
	}
	skip := func(n int) {
		if _, err := p.read(n); err != nil {
			panic("truncated fixture")
		}
	}
	for range ordinal {
		skip(4)
		inputs := count()
		witness := inputs == 0
		if witness {
			if count() != 1 {
				return -1
			}
			inputs = count()
		}
		for range inputs {
			skip(36)
			skip(count())
			skip(4)
		}
		for range count() {
			skip(8)
			skip(count())
		}
		if witness {
			for range inputs {
				for range count() {
					skip(count())
				}
			}
		}
		skip(4)
	}
	return p.off
}

var rc9AccessSink uint32

func BenchmarkRC9Placement(b *testing.B) {
	// Use actual public blocks from a local read-only archive only when set.
	v := rc9ArchiveSample(b, 908657)
	s := rc9Projection(b, v, "transactions.offset", "transactions.txid", "outputs.value_sats")
	n := len(s.transactions)
	if n < 2 {
		b.Fatal("sample too small")
	}
	raw := v.verifiedRaw
	offsets := make([]byte, 4*n)
	type record struct {
		key [32]byte
		ref uint32
	}
	ids := make([][32]byte, n)
	refs := make([]uint32, n)
	for i, t := range s.transactions {
		binary.LittleEndian.PutUint32(offsets[4*i:], t.Offset)
		ids[i] = t.TxID
		refs[i] = uint32(i)
	}
	slices.SortFunc(refs, func(a, c uint32) int { return bytes.Compare(ids[a][:], ids[c][:]) })
	searchable := make([]record, n)
	for j, r := range refs {
		searchable[j] = record{ids[r], r}
	}
	for i := 0; i < n; i += max(n/100, 1) {
		if got := sequentialTXStart(raw, i); got != int(s.transactions[i].Offset) {
			b.Fatal("offset", got, s.transactions[i].Offset)
		}
	}
	expanded, err := expandedWire(raw, columnMask("outputs.value_sats"), false)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("height %d, %d transactions, %d wire bytes, %d expanded bytes, %d offset bytes", v.Height, n, len(raw), len(expanded), len(offsets))
	b.Run("scan_to_ordinal", func(b *testing.B) {
		var total uint32
		i := 0
		for b.Loop() {
			i = (i + 991) % n
			total += uint32(sequentialTXStart(raw, i))
		}
		rc9AccessSink = total
	})
	b.Run("ordered_offsets", func(b *testing.B) {
		var total uint32
		i := 0
		for b.Loop() {
			i = (i + 991) % n
			total += binary.LittleEndian.Uint32(offsets[4*i:])
		}
		rc9AccessSink = total
	})
	b.Run("restore_full_block", func(b *testing.B) {
		b.SetBytes(int64(len(raw)))
		for b.Loop() {
			decoded, err := expandedWire(expanded, columnMask("outputs.value_sats"), true)
			if err != nil || len(decoded) != len(raw) {
				b.Fatal(err)
			}
			rc9AccessSink += uint32(decoded[80])
		}
	})
	b.Run("key_and_reference", func(b *testing.B) {
		var total uint32
		i := 0
		for b.Loop() {
			i = (i + 991) % n
			j := sort.Search(n, func(j int) bool { return bytes.Compare(searchable[j].key[:], ids[i][:]) >= 0 })
			total += searchable[j].ref
		}
		rc9AccessSink = total
	})
	b.Run("indirect_references", func(b *testing.B) {
		var total uint32
		i := 0
		for b.Loop() {
			i = (i + 991) % n
			j := sort.Search(n, func(j int) bool { return bytes.Compare(ids[refs[j]][:], ids[i][:]) >= 0 })
			total += refs[j]
		}
		rc9AccessSink = total
	})
}
