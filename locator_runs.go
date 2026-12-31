package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"
	"sort"
)

// Search and position order are independent. The lookup owns the exact key
// once. A local height fits in zero to four bytes for a whole run, so even
// the compressed records have a fixed width and a binary-searchable key.
// The byte starts themselves are always three bytes relative to a block.
func (r locatorPiece) heightBytes() int {
	span := r.To - r.From
	switch {
	case span == 0:
		return 0
	case span <= 0xff:
		return 1
	case span <= 0xffff:
		return 2
	case span <= 0xffffff:
		return 3
	default:
		return 4
	}
}

func (r locatorPiece) width(id string) int {
	if !r.Search && r.Owner == "" {
		return 0
	}
	width := locatorRecordWidth(id)
	if width == 0 {
		return 0
	}
	return width - 4 + r.heightBytes() - int(r.VoutZeros)
}

// Every previous output number in a run uses the same whole-byte width.
// Reject a key whose high bytes would be lost, including on a search. A
// large outpoint must never alias a smaller one with the same low bytes.
func (r locatorPiece) fitsKey(key []byte) bool {
	return r.VoutZeros == 0 || len(key) == 36 && bits.LeadingZeros32(binary.BigEndian.Uint32(key[32:])) >= 8*int(r.VoutZeros)
}

func (r locatorPiece) packKey(dst, key []byte) []byte {
	if r.VoutZeros == 0 {
		return append(dst, key...)
	}
	if !r.fitsKey(key) {
		return nil
	}
	dst = append(dst, key[:32]...)
	return append(dst, key[32+int(r.VoutZeros):]...)
}

// Called only on validated input from a checked cursor.
func (r locatorPiece) appendKey(dst []byte, id string, data []byte) []byte {
	k := locatorKeyWidth(id)
	delta := binary.BigEndian.Uint32(data[k:]) - uint32(r.From)
	dst = r.packKey(dst, data[:k])
	if dst == nil {
		return nil
	}
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], delta)
	dst = append(dst, n[4-r.heightBytes():]...)
	return append(dst, data[k+4:]...)
}

func (r locatorPiece) decodeKey(id string, data []byte) (locatorKey, error) {
	var result locatorKey
	k := locatorKeyWidth(id)
	if k == 0 || len(data) == 0 || len(data) != r.width(id) {
		return result, errLocatorDamage
	}
	m := k - int(r.VoutZeros)
	if m < 32 || len(data) < m {
		return result, errLocatorDamage
	}
	copy(result[:32], data[:32])
	copy(result[32+int(r.VoutZeros):k], data[32:m])
	h := r.heightBytes()
	var n [4]byte
	copy(n[4-h:], data[m:m+h])
	height := r.From + int64(binary.BigEndian.Uint32(n[:]))
	if height < r.From || height > r.To {
		return result, errLocatorDamage
	}
	binary.BigEndian.PutUint32(result[k:], uint32(height))
	copy(result[k+4:], data[m+h:])
	return result, nil
}

// Merge by population, not by height adjacency. Isolated, out-of-order ranges
// thus share a search even if they never share a position file. Fan-in is
// bounded. A temporary write uses no more than one piece of working storage.
// Merges stream pages. No range-sized map or file-sized buffer is required.
func planLocatorRun(runs []locatorPiece, fresh *locatorPart) ([]locatorPiece, locatorWrite) {
	id := fresh.id
	record := locatorPiece{Search: true, From: fresh.From, To: fresh.To, Rows: fresh.Rows, VoutZeros: fresh.VoutZeros}
	work := locatorWrite{batch: fresh}
	keep := slices.Clone(runs)
	// Admit smaller runs first. Avoid rewriting a large run on each append.
	sort.Slice(keep, func(i, j int) bool { return keep[i].Rows < keep[j].Rows })
	for len(keep) >= 3 && len(work.inputs) < 30 {
		test := record
		for _, part := range keep[:3] {
			test.include(part)
		}
		if keep[2].Rows > record.Rows*2 || test.bytes(id) > locatorMaxPiece {
			break
		}
		work.inputs = append(work.inputs, keep[:3]...)
		record = test
		keep = keep[3:]
		if record.bytes(id) >= locatorSplitBytes {
			break
		}
	}
	work.replace = record
	return keep, work
}

func (h locatorHead) searchSize() int64 {
	var total int64
	for _, run := range h.Runs {
		total += run.bytes(h.ID)
	}
	return total
}

// An aggregate check for the permanent ranges, independent of order.
// A selected Bitcoin header commits to every preceding header. Appending a
// new piece checks all earlier anchors in the same chain before publication.
// A hit additionally checks the specific height against its stored hash.
func (h locatorHead) checkSearchTip(view blockHashLookup) error {
	var tip *locatorPiece
	for i := range h.Pieces {
		p := &h.Pieces[i]
		if tip == nil || p.To > tip.To {
			tip = p
		}
	}
	if tip == nil {
		return nil
	}
	t, e := view.at(tip.To)
	if e != nil || !t.LocalHeader || t.HashDisplay != tip.Tip {
		return errLocatorStale
	}
	return nil
}

// The bounds belong to the checked manifest. A key outside a run never
// requires opening that file. Ranges for different rolling owners can
// overlap and historical duplicate transaction IDs must be returned.
func (h locatorHead) visitSearch(ctx context.Context, p tableStorePin, key []byte, visit func([]byte) error) error {
	if len(key) < 4 || len(key) != locatorKeyWidth(h.ID) {
		return errLocatorDamage
	}
	if p.packedLocator(h.ID) {
		if e := p.pinTransactions(); e != nil {
			return e
		}
	}
	prefix := binary.BigEndian.Uint32(key)
	check := func(r locatorPiece) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Rows == 0 || r.Search && (prefix < r.Low || prefix > r.High) || !r.fitsKey(key) {
			return nil
		}
		reader, e := r.open(p, h.ID)
		if e != nil {
			return e
		}
		defer reader.close()
		return reader.eachMatch(ctx, key, visit)
	}
	for _, r := range h.Runs {
		if e := check(r); e != nil {
			return e
		}
	}
	for _, r := range h.Pieces {
		if r.Owner != "" {
			if e := check(r); e != nil {
				return e
			}
		}
	}
	return nil
}

func (h locatorHead) searchPiece(height int64) (locatorPiece, error) {
	i := sort.Search(len(h.Pieces), func(i int) bool {
		return h.Pieces[i].Owner != "" || h.Pieces[i].To >= height
	})
	if i < len(h.Pieces) && h.Pieces[i].Owner == "" && h.Pieces[i].From <= height {
		return h.Pieces[i], nil
	}
	for ; i < len(h.Pieces); i++ {
		r := h.Pieces[i]
		if r.Owner != "" && r.From <= height && r.To >= height {
			return r, nil
		}
	}
	return locatorPiece{}, fmt.Errorf("%w: missing position group", errLocatorDamage)
}
