package main

// The secondary only stores locations. A spend needs the amount at the
// earlier location, which may be years old. Reading the whole multi-block
// chunk for every input would turn each new block into gigabytes of I/O.
// Build bounded, volatile range checks while verifying the ordinary columns.
// A miss uses the complete authenticated object. There is no second amount
// file, no sidecar to migrate, and no amount encoded in the secondary.
import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"sort"
	"sync"

	"./internal/updateapply"
)

const positionPolicy = "transactions.unspent.v1"

func (p statePolicy) positionsOnly() bool { return p.ID == positionPolicy }
func transactionsPolicy(depth int) statePolicy {
	return statePolicy{ID: positionPolicy, KeyBytes: 36, Depth: depth, Amounts: true, Scripts: true}
}

type valueSlice struct {
	counts, size, values, length uint32
	digest                       [32]byte
}

type valueDirectory struct {
	starts []int
	pages  []valueSlice
	// For sparse chunks, ordinal starts and the on-disk presence lane
	// suffice. Do not retain a second bitmap or a copy of any amounts.
	spans            []uint32
	maskAt, maskSize uint32
	dense            bool
}

const transactionReadStride = 1024

type transactionCache struct {
	mu    sync.Mutex
	bytes int
	byRef map[tableSegmentRef]*valueDirectory
	lists map[string][]tableSegmentRef
}

func (c *transactionCache) dir(r tableSegmentRef) *valueDirectory {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byRef[r]
}

func (c *transactionCache) remember(ref tableSegmentRef, s *bitcoinFieldSet) {
	if s == nil || !s.meta.Fields.has("outputs.value_sats") ||
		s.meta.Fields & ^(columnMask("outputs.value_sats")|columnMask("outputs.script_pubkey")) != 0 ||
		c.dir(ref) != nil || len(s.transactions) == 0 || len(s.amounts) == 0 || len(s.headers) == 0 ||
		s.meta.From != ref.From || s.meta.To != ref.To {
		return
	}
	// Canonical lane order for these two native fields is the shape, the
	// little-endian amounts, and then script lengths and bytes.
	d := &valueDirectory{starts: make([]int, 0, len(s.headers)+1)}
	shapeAt := 0
	if ref.Shape == "" {
		shapeAt = columnReceiptSize
	}
	cursor := shapeAt + len(s.headers)*4
	var buf []byte
	var mask []byte
	if s.pruned != nil {
		if ref.Shape != "" || !s.validHoles() {
			return
		}
		mask = appendHoles(nil, s.pruned)
		d.maskSize = uint32(len(mask))
		d.dense = mask[0] == 0
	}
	var packed uint32
	for _, head := range s.headers {
		d.starts = append(d.starts, len(d.pages))
		first := int(head.Start[0])
		end := first + int(head.TxCount)
		if end > len(s.transactions) {
			return
		}
		for start := first; start < end; start += transactionReadStride {
			limit := min(end, start+transactionReadStride)
			buf = buf[:0]
			for _, tx := range s.transactions[start:limit] {
				buf = binary.AppendUvarint(buf, uint64(tx.OutputCount))
			}
			left := int(s.transactions[start].OutputStart)
			last := s.transactions[limit-1]
			right := int(last.OutputStart) + int(last.OutputCount)
			if right <= left || right > len(s.amounts) {
				return
			}
			page := valueSlice{counts: uint32(cursor), size: uint32(len(buf)), values: packed}
			cursor += len(buf)
			for j, value := range s.amounts[left:right] {
				if s.prunedAt(left + j) {
					continue
				}
				buf = binary.LittleEndian.AppendUint64(buf, value)
			}
			page.length = uint32(len(buf)) - page.size
			packed += page.length
			if mask != nil {
				d.spans = append(d.spans, uint32(left))
				if d.dense {
					buf = append(buf, mask[1+left/8:1+(right+7)/8]...)
				} else {
					buf = append(buf, mask...)
				}
			}
			page.digest = sha256.Sum256(buf)
			d.pages = append(d.pages, page)
		}
	}
	d.starts = append(d.starts, len(d.pages))
	at := cursor
	if mask != nil {
		d.spans = append(d.spans, uint32(len(s.amounts)))
		d.maskAt = uint32(cursor)
		at += len(mask)
	}
	if ref.Shape != "" {
		at = columnReceiptSize
	}
	for i := range d.pages {
		d.pages[i].values += uint32(at)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byRef[ref] != nil {
		return
	}
	// This is purely an accelerator. Bound growth across clear/rebuild with
	// different chunk boundaries, without changing the validity of a row.
	if c.byRef == nil || c.bytes > 192<<20 {
		c.byRef = make(map[tableSegmentRef]*valueDirectory)
		c.bytes = 0
	}
	c.byRef[ref] = d
	c.bytes += cap(d.starts)*8 + cap(d.pages)*48 + cap(d.spans)*4 + 320
}

func readTransactionSpan(ctx context.Context, path string, off uint32, dst []byte) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := updateapply.CheckPath(path); e != nil {
		return e
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !windowRegularFile(info) || info.Size() > bitcoinFieldMaxBytes || info.Size() < int64(off)+int64(len(dst)) {
		return errTableSegmentDamage
	}
	if _, e = f.ReadAt(dst, int64(off)); e != nil {
		return errTableSegmentDamage
	}
	return nil
}

func (d *valueDirectory) amount(ctx context.Context, p tableStorePin, ref tableSegmentRef, at currentCoin, vout uint32, files *amountFiles) (uint64, error) {
	i := int(at.Height - ref.From)
	if i < 0 || i+1 >= len(d.starts) || at.Tx < 0 {
		return 0, errTableSegmentDamage
	}
	pageIndex := d.starts[i] + at.Tx/transactionReadStride
	if pageIndex >= d.starts[i+1] {
		return 0, errTableSegmentDamage
	}
	page := d.pages[pageIndex]
	shape := ref.Shape
	if shape == "" {
		shape = ref.Hash
	}
	var first, width, maskAt, maskSize uint32
	if d.maskSize > 0 {
		first = d.spans[pageIndex]
		end := d.spans[pageIndex+1]
		width = end - first
		maskAt, maskSize = d.maskAt, d.maskSize
		if d.dense {
			maskAt += 1 + first/8
			maskSize = (end+7)/8 - first/8
		}
	} else {
		width = page.length / 8
	}
	b := files.buffer(int(page.size + page.length + maskSize))
	if err := files.span(ctx, p, ref, shape, page.counts, b[:page.size]); err != nil {
		return 0, err
	}
	if page.length != 0 {
		if err := files.span(ctx, p, ref, ref.Hash, page.values, b[page.size:page.size+page.length]); err != nil {
			return 0, err
		}
	}
	mask := b[page.size+page.length:]
	if maskSize > 0 {
		if err := files.span(ctx, p, ref, ref.Hash, maskAt, mask); err != nil {
			return 0, err
		}
	}
	if sha256.Sum256(b) != page.digest {
		return 0, errTableSegmentDamage
	}
	shapeBytes := b[:page.size]
	var index uint64
	for j := 0; j <= at.Tx%transactionReadStride; j++ {
		count, n := binary.Uvarint(shapeBytes)
		if n < 1 || count == 0 || count > uint64(width) {
			return 0, errTableSegmentDamage
		}
		shapeBytes = shapeBytes[n:]
		if j == at.Tx%transactionReadStride {
			if uint64(vout) >= count {
				return 0, errTableSegmentDamage
			}
			index += uint64(vout)
			break
		}
		index += count
	}
	if index >= uint64(width) {
		return 0, errTableSegmentDamage
	}
	if maskSize != 0 {
		var skipped uint64
		if d.dense {
			// Count gaps only from the start of this page.
			off := uint64(first & 7)
			if mask[(off+index)/8]&(1<<((off+index)&7)) != 0 {
				return 0, errPrunedOutput
			}
			for j := off; j < off+index; j++ {
				skipped += uint64((mask[j/8] >> (j & 7)) & 1)
			}
		} else {
			c := columnReader{b: mask[1:]}
			at := int64(-1)
			for {
				gap := c.count()
				if c.bad {
					return 0, errTableSegmentDamage
				}
				if gap == 0 {
					break
				}
				at += int64(gap)
				if at == int64(first)+int64(index) {
					return 0, errPrunedOutput
				}
				if at > int64(first)+int64(index) {
					break
				}
				if at >= int64(first) {
					skipped++
				}
			}
		}
		index -= skipped
	}
	if index >= uint64(page.length/8) {
		return 0, errTableSegmentDamage
	}
	return binary.LittleEndian.Uint64(b[uint64(page.size)+8*index:]), nil
}

// Directory pages are immutable and already bound to the published head by
// their content hash. Cache their decoded references, never unverified bytes.
func (c *transactionCache) at(ctx context.Context, h *tableSegmentHead, p tableStorePin, height int64) (tableSegmentRef, error) {
	var zero tableSegmentRef
	if height < h.Plan.From || height > h.Through || h.Window != nil {
		return zero, errTableSegmentDamage
	}
	lo, hi := 0, len(h.Pages)
	if len(h.Tail) > 0 && height >= h.Tail[0].From {
		lo = hi
	}
	for lo <= hi {
		if e := ctx.Err(); e != nil {
			return zero, e
		}
		m := lo + (hi-lo)/2
		refs := h.Tail
		if m < len(h.Pages) {
			key := h.Pages[m]
			c.mu.Lock()
			refs = c.lists[key]
			c.mu.Unlock()
			if refs == nil {
				var e error
				refs, e = h.refs(p, m)
				if e != nil {
					return zero, e
				}
				c.mu.Lock()
				if c.lists == nil || len(c.lists) >= 1024 {
					c.lists = make(map[string][]tableSegmentRef)
				}
				c.lists[key] = refs
				c.mu.Unlock()
			}
		}
		if len(refs) == 0 || height < refs[0].From {
			hi = m - 1
			continue
		}
		if height > refs[len(refs)-1].To {
			lo = m + 1
			continue
		}
		n := sort.Search(len(refs), func(i int) bool { return refs[i].To >= height })
		if n >= len(refs) || refs[n].From > height || refs[n].To > h.Through || refs[n].From < h.Plan.From || !refs[n].validShape(h) {
			return zero, errTableSegmentDamage
		}
		return refs[n], nil
	}
	return zero, errTableSegmentDamage
}

type transactionReader struct {
	files             *amountFiles
	txKeys, spendKeys *replayKeys
	cache             *transactionCache
	pin               tableStorePin
	undo              undoColumnView
}

func (r *transactionReader) amount(ctx context.Context, at currentCoin, vout uint32) (uint64, error) {
	p := r.pin
	if p.book == nil {
		return 0, errStateData
	}
	for i := range p.book.Columns {
		h := &p.book.Columns[i]
		if !h.transactionColumns() || at.Height < h.Plan.From || at.Height > h.Through || !h.Plan.Fields.has("outputs.value_sats") {
			continue
		}
		p.live = h.Live != ""
		ref, e := r.cache.at(ctx, h, p, at.Height)
		if e != nil {
			return 0, e
		}
		if d := r.cache.dir(ref); d != nil {
			return d.amount(ctx, p, ref, at, vout, r.files)
		}
		// A first use or a less common multi-field plan. The full column
		// decoder needs the checked header chain while loading the chunk.
		p.app.headerChainMu.RLock()
		defer p.app.headerChainMu.RUnlock()
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
		set, e := r.undo.open(ctx, p, h, ref)
		if e != nil {
			return 0, e
		}
		if _, e = set.verifyLocked(ctx, p.app); e != nil {
			return 0, e
		}
		if set.meta.To == ref.To {
			r.cache.remember(ref, set)
		}
		row := outputRow{Height: at.Height, Tx: at.Tx, Vout: int(vout)}
		if e = row.column(set); e != nil {
			return 0, e
		}
		if row.Value == nil {
			return 0, errStateData
		}
		return *row.Value, nil
	}
	return 0, errors.New("Chain State needs Value coverage at the previous output")
}
