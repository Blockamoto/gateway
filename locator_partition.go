package main

import (
	"context"
	"encoding/binary"
	"sort"
)

// Permanent lookup data grows much faster than the position directory.
// Once a merge is large, split its single sorted stream on the first three
// bits of the full TXID. Later merges can combine files in a single band
// independently. Searches already check the exact first and last prefix of
// each file. There is no auxiliary filter, extra key copy or probabilistic hit.
const (
	locatorBands      = 8
	locatorBandShift  = 29
	locatorSplitBytes = 384 << 20
	locatorBandFanIn  = 8
)

func (r locatorPiece) band() int {
	// Avoid sequestering tiny batches just because they happen to contain
	// only one prefix. The band is implicit in the checked bounds.
	if r.Search && r.Rows >= locatorPageRows && r.Low>>locatorBandShift == r.High>>locatorBandShift {
		return int(r.Low >> locatorBandShift)
	}
	return -1
}

func (r *locatorPiece) include(other locatorPiece) {
	r.Packed = 0 // plan against the uncompressed upper bound
	r.From = min(r.From, other.From)
	r.To = max(r.To, other.To)
	r.Rows += other.Rows
	r.VoutZeros = min(r.VoutZeros, other.VoutZeros)
}

// One foreground merge plus at most one consolidation of older disjoint
// bands. The sum of both replacement sizes stays bounded. A lookup still
// visits all eligible bands for repeated historical IDs. No separate worker
// runs when the user pauses indexing.
func planLocatorSearch(runs []locatorPiece, fresh *locatorPart, splitAt int64) ([]locatorPiece, []locatorWrite) {
	var byBand [locatorBands][]locatorPiece
	var small []locatorPiece
	for _, r := range runs {
		if i := r.band(); i >= 0 {
			byBand[i] = append(byBand[i], r)
		} else {
			small = append(small, r)
		}
	}
	keep, primary := planLocatorRun(small, fresh)
	size := primary.replace.bytes(fresh.id)
	work := []locatorWrite{primary}
	which := -1
	if size >= splitAt {
		work[0].bands = make([]locatorPiece, locatorBands)
	} else {
		for i, group := range byBand {
			if len(group) < locatorBandFanIn || (which >= 0 && len(group) <= len(byBand[which])) {
				continue
			}
			sort.Slice(group, func(a, b int) bool { return group[a].Rows < group[b].Rows })
			group = group[:locatorBandFanIn]
			r := group[0]
			for _, x := range group[1:] {
				r.include(x)
			}
			// Don't repeatedly rewrite a dominant large file for a few rows.
			if r.bytes(fresh.id)+size > locatorMaxPiece || group[len(group)-1].Rows*2 > r.Rows {
				continue
			}
			which = i
		}
	}
	for i, group := range byBand {
		if i == which {
			src := group[:locatorBandFanIn]
			r := locatorPiece{From: src[0].From, To: src[0].To, VoutZeros: src[0].VoutZeros, Search: true}
			for _, x := range src {
				r.include(x)
			}
			work = append(work, locatorWrite{inputs: src, replace: r})
			group = group[locatorBandFanIn:]
		}
		keep = append(keep, group...)
	}
	return keep, work
}

// Find the ordinal of the first key with a prefix >= prefix. Count the
// bands before writing so the existing storage budget can reserve each file
// safely. This reads at most one data page per cut per sorted source.
func (r *locatorPart) lowerBound(prefix uint32) (int64, error) {
	if r.batch != nil {
		if int64(len(r.batch.Keys)) != r.Rows {
			return 0, errLocatorDamage
		}
		return int64(sort.Search(len(r.batch.Keys), func(i int) bool {
			return binary.BigEndian.Uint32(r.batch.Keys[i][:]) >= prefix
		})), nil
	}
	var k [4]byte
	binary.BigEndian.PutUint32(k[:], prefix)
	i, e := r.firstPage(k[:])
	if e != nil {
		return 0, e
	}
	if i == r.pages(r.id) {
		return r.Rows, nil
	}
	page, e := r.page(i)
	if e != nil {
		return 0, e
	}
	width := r.width(r.id)
	j := sort.Search(len(page)/width, func(j int) bool { return binary.BigEndian.Uint32(page[j*width:]) >= prefix })
	return int64(i*locatorPageRows + j), nil
}

// All bands belong to the same pending change. A failed split leaves the
// prior manifest live. Only a complete stream can publish the replacement.
func (w *locatorWrite) publishBands(ctx context.Context, p tableStorePin, id string, inputs []*locatorPart) error {
	if !w.replace.Search || len(w.bands) != locatorBands || len(inputs) == 0 {
		return errLocatorDamage
	}
	for _, part := range inputs {
		var start int64
		for i := range w.bands {
			if err := ctx.Err(); err != nil {
				return err
			}
			end := part.Rows
			if i+1 < locatorBands {
				v, err := part.lowerBound(uint32(i+1) << locatorBandShift)
				if err != nil {
					return err
				}
				end = v
			}
			if end < start || end > part.Rows {
				return errLocatorDamage
			}
			w.bands[i].Rows += end - start
			start = end
		}
	}
	stream, err := newLocatorMerge(inputs, w.replace.From)
	if err != nil {
		return err
	}
	var written int64
	for i := range w.bands {
		r := &w.bands[i]
		if r.Rows == 0 {
			continue
		}
		r.Search, r.From, r.To, r.VoutZeros = true, w.replace.From, w.replace.To, w.replace.VoutZeros
		if err := r.publishStream(ctx, p, id, nil, &stream); err != nil {
			return err
		}
		if int(r.Low>>locatorBandShift) != i || int(r.High>>locatorBandShift) != i {
			return errLocatorDamage
		}
		written += r.Rows
	}
	if written != w.replace.Rows || len(stream) != 0 {
		return errLocatorDamage
	}
	return nil
}
