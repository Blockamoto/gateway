package main

import (
	"./internal/updateapply"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// One writer owns the directory lock through publication. A batch may contain
// a column and shape, or a Spends directory and its search pages. Each batch
// is independently recoverable. The common coverage advances only after both.
type txRangeWrite struct {
	p         tableStorePin
	book      transactionsBook
	open      map[int64]*txOutput
	proof     *txChangeProof
	pending   txPending
	partLimit int64
}

type txOutput struct {
	v              txRange
	f              *os.File
	base           *txFileDirectory
	added          map[string]txSlot
	start, charged int64
	tickets        []indexTicket
}

func (p tableStorePin) beginRangeWrite() (*txRangeWrite, error) {
	if p.legacyTransactions || p.book != nil || p.txWrite != nil {
		return nil, errTableSegmentDamage
	}
	b, e := p.transactionBook()
	if e != nil {
		return nil, e
	}
	if b.Format != transactionsFormat {
		return nil, fmt.Errorf("the previous Transactions format must be converted before writing range files")
	}
	if e = p.recoverRanges(context.Background(), b); e != nil {
		return nil, e
	}
	return &txRangeWrite{p: p, book: b, open: make(map[int64]*txOutput), partLimit: txPartBytes}, nil
}

func newTxRange(first, last int64) txRange {
	var id [8]byte
	rand.Read(id[:])
	return txRange{First: first, Last: last, Generation: hex.EncodeToString(id[:]), Size: txFileHeader}
}
func (t *txRangeWrite) startVolume(ctx context.Context, first, last int64, rotate bool) (*txOutput, error) {
	return t.startPart(ctx, first, last, rotate, nil)
}

func (t *txRangeWrite) startPart(ctx context.Context, first, last int64, rotate bool, replace *txRange) (*txOutput, error) {
	if first < 0 || last < first || last > 1<<31-1 {
		return nil, errTableSegmentDamage
	}
	if out := t.open[first]; out != nil {
		if out.v.Last != last || replace != nil || rotate {
			return nil, errTableSegmentDamage
		}
		return out, nil
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if t.proof == nil {
		t.proof = t.p.watchTransactionWrite()
		if t.proof != nil {
			t.p.observeTemp = t.proof.record
		}
	}
	p := t.p
	if e := p.writable(); e != nil {
		return nil, e
	}
	b := &t.book
	i := b.rangeIndex(first)
	var v txRange
	var d *txFileDirectory
	var err error
	exists := i < len(b.Ranges) && b.Ranges[i].First <= last
	if exists && (b.Ranges[i].First != first || b.Ranges[i].Last != last) {
		return nil, errTableSegmentDamage
	}
	if replace != nil {
		i = b.partIndex(*replace)
		if i < 0 || !exists || replace.First != first || replace.Last != last || rotate {
			return nil, errTableSegmentDamage
		}
	} else if exists {
		// Expiring and long-lived data use the same section format. Choose
		// a smaller part for expiry so moving a small window never copies
		// gigabytes of unrelated history on each new height.
		next, match := i, -1
		for next < len(b.Ranges) && b.Ranges[next].First == first {
			if b.Ranges[next].Expiring == p.expiring {
				match = next
			}
			next++
		}
		if rotate || match < 0 {
			i, exists = next, false
		} else {
			i = match
		}
	}
	if exists && replace == nil {
		v = b.Ranges[i]
		d, err = p.volumeDirectory(v)
		if err != nil {
			return nil, err
		}
		// A partial append must not change an already pinned view.
		v.Pages = slices.Clone(v.Pages)
		v.Tables = slices.Clone(v.Tables)
		v.Tail = bytes.Clone(v.Tail)
	} else {
		v = newTxRange(first, last)
		v.Expiring = p.expiring
		if replace != nil {
			v.Expiring = replace.Expiring
		}
		a := v.header()
		if _, err = os.Lstat(p.rangePath(v)); !os.IsNotExist(err) {
			return nil, errTableSegmentDamage
		}
		note := []txRange{v}
		if exists {
			note = append(note, b.Ranges[i])
		}
		if err = t.noteRanges(ctx, note...); err != nil {
			return nil, err
		}
		if err = p.save(ctx, p.rangePath(v), a[:]); err != nil {
			return nil, err
		}
		if exists {
			b.Ranges[i] = v
		} else {
			b.Ranges = slices.Insert(b.Ranges, i, v)
		}
	}
	path := p.rangePath(v)
	if t.proof != nil {
		t.proof.names[filepath.Join("ranges", v.filename())] = true
	}
	if err = updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(p.path, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, errTableSegmentDamage
	}
	root, err := os.OpenRoot(p.path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, e := root.Stat(".")
	if e != nil || !os.SameFile(info, p.info) {
		return nil, errTableSegmentDamage
	}
	f, e := root.OpenFile(rel, os.O_RDWR, 0)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	st, e := f.Stat()
	var head [txFileHeader]byte
	if e != nil || !windowRegularFile(st) || st.Size() < v.Size {
		return nil, errTableSegmentDamage
	}
	if _, e = f.ReadAt(head[:], 0); e != nil || head != v.header() {
		return nil, errTableSegmentDamage
	}
	// Only the suffix beyond the published boundary can be an unfinished
	// append. Never truncate an unknown file or a missing committed prefix.
	if st.Size() > v.Size {
		if e = f.Truncate(v.Size); e != nil {
			return nil, e
		}
		p.app.accountReleased(st.Size() - v.Size)
	}
	out := &txOutput{v: v, f: f, start: v.Size, base: d, added: make(map[string]txSlot)}
	t.open[first] = out
	ok = true
	return out, nil
}
func (o *txOutput) find(key string) (txSlot, bool) {
	if s, ok := o.added[key]; ok {
		return s, true
	}
	if o.base == nil {
		return txSlot{}, false
	}
	s, ok := o.base.entries[key]
	return s, ok
}
func (t *txRangeWrite) append(ctx context.Context, s txSlot, upper int64, measure func() int64, write func(io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	first, last := t.book.rangeAt(s.from)
	if s.from < first || s.to > last || s.to < s.from || upper < 1 || upper > locatorMaxPiece {
		return errTableSegmentDamage
	}
	// Look for a shared object before allocating an empty part. For
	// example, the exact same block can be retained indefinitely by a
	// second track after it was first added to a rolling window.
	var old txSlot
	var source *os.File
	var ok bool
	var skip string
	if o := t.open[first]; o != nil {
		old, ok = o.find(s.name)
		skip, source = o.v.Generation, o.f
	}
	if !ok {
		v, other, found, e := t.book.findSection(t.p, s.from, s.name, skip, nil)
		if e != nil {
			return e
		}
		if found {
			source, e = t.p.openVolume(v)
			if e != nil {
				return e
			}
			defer source.Close()
			old, ok = other, true
		}
	}
	if ok {
		if s.kind != old.kind || s.kind != txShape && (s.from != old.from || s.to != old.to) || old.size != upper || s.kind >= txBoundaries {
			return errTableSegmentDamage
		}
		if e := old.check(source); e != nil {
			return e
		}
		raw := make([]byte, old.size)
		if _, e := source.ReadAt(raw, old.offset+txFrameBytes); e != nil || recipeStoreHash(raw) != s.name {
			return errTableSegmentDamage
		}
		return nil
	}
	o, err := t.startVolume(ctx, first, last, false)
	if err != nil {
		return err
	}
	// A frame never straddles a part. Reserve enough room for the directory
	// leaf as well. Rotation publishes together with the incoming section.
	n := upper + txFrameBytes
	if len(o.v.Tail)+txSlotBytes == txPageBytes {
		n += txFrameBytes + txPageBytes
	}
	limit := t.partLimit
	if o.v.Expiring {
		limit = min(limit, max(int64(1<<20), txFileHeader+upper+txFrameBytes))
	}
	if o.v.Size+n > limit {
		if t.partLimit < txFileHeader+upper+txFrameBytes || o.v.Size == txFileHeader {
			return errTableSegmentDamage
		}
		if err = t.flush(ctx); err != nil {
			return err
		}
		o, err = t.startVolume(ctx, first, last, true)
		if err != nil {
			return err
		}
		n = upper + txFrameBytes
	}
	if err = t.p.checkSpace(t.p.rangesRoot(), n); err != nil {
		return err
	}
	ticket, err := t.p.app.reserveIndex(ctx, t.p.path, n, 0)
	if err != nil {
		return err
	}
	o.tickets = append(o.tickets, ticket)
	s.offset = o.v.Size
	dst := io.NewOffsetWriter(o.f, s.offset+txFrameBytes)
	if err = write(dst); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	s.size = measure()
	written, e := dst.Seek(0, io.SeekCurrent)
	if e != nil || written != s.size || s.size > upper || s.size < 1 {
		return io.ErrShortWrite
	}
	v := &o.v
	v.Size += txFrameBytes + s.size
	if !s.valid(*v) || s.kind == txDirectoryPage {
		return errTableSegmentDamage
	}
	hdr := s.header()
	if _, err = o.f.WriteAt(hdr[:], s.offset); err != nil {
		return err
	}
	o.added[s.name] = s
	// Expose the individual unpublished frames to the fault-injection observer.
	if t.proof == nil && t.p.observeTemp != nil {
		t.p.observeTemp(o.f.Name(), s.name)
	}
	if s.kind == txTablePage {
		v.Tables = append(v.Tables, s.name)
	}
	v.Tail = s.appendTo(v.Tail)
	if len(v.Tail) == txPageBytes {
		// Seal a bounded directory leaf inside the same range. The small
		// remaining tail travels in the atomic catalog, never a sidecar.
		page := txSlot{kind: txDirectoryPage, from: first, to: last, offset: v.Size, size: txPageBytes, name: recipeStoreHash(v.Tail)}
		h := page.header()
		if _, err = o.f.WriteAt(h[:], v.Size); err != nil {
			return err
		}
		if _, err = o.f.WriteAt(v.Tail, v.Size+txFrameBytes); err != nil {
			return err
		}
		v.Pages = append(v.Pages, txRangePage{Offset: v.Size, Hash: page.name})
		v.Size += txFrameBytes + txPageBytes
		v.Tail = nil
	}
	return nil
}

func (t *txRangeWrite) blob(ctx context.Context, kind, fields byte, from, to int64, b []byte) (string, error) {
	key := recipeStoreHash(b)
	n := int64(len(b))
	err := t.append(ctx, txSlot{kind: kind, fields: fields, from: from, to: to, name: key}, n, func() int64 { return n }, func(w io.Writer) error { _, e := w.Write(b); return e })
	return key, err
}

func (o *txOutput) close() error {
	if o.f == nil {
		return nil
	}
	f := o.f
	o.f = nil
	err := f.Sync()
	st, e := f.Stat()
	if e == nil {
		o.charged = st.Size() - o.start
		if st.Size() != o.v.Size {
			e = io.ErrShortWrite
		}
	}
	for i, ticket := range o.tickets {
		delta := int64(0)
		if i == 0 {
			delta = o.charged
		}
		ticket.finish(delta)
	}
	o.tickets = nil
	if c := f.Close(); err == nil {
		err = c
	}
	if err == nil {
		err = e
	}
	return err
}
func (t *txRangeWrite) close() {
	if t.proof != nil {
		t.proof.watch.close()
		t.proof = nil
	}
	for _, out := range t.open {
		_ = out.close()
	}
}
func (t *txRangeWrite) flush(ctx context.Context) error {
	for first, out := range t.open {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := out.close(); err != nil {
			return err
		}
		if err := updateapply.CheckPath(t.p.rangePath(out.v)); err != nil {
			return err
		}
		st, err := os.Lstat(t.p.rangePath(out.v))
		if err != nil || !windowRegularFile(st) || st.Size() != out.v.Size {
			return errTableSegmentDamage
		}
		i := t.book.partIndex(out.v)
		if i < 0 {
			return errTableSegmentDamage
		}
		t.book.Ranges[i] = out.v
		delete(t.open, first)
	}
	return nil
}
func (t *txRangeWrite) commit(ctx context.Context) error {
	if err := t.flush(ctx); err != nil {
		return err
	}
	b, err := t.p.transactionBook()
	if err != nil {
		return err
	}
	if b.Revision != t.book.Revision {
		return errStateChanged
	}
	if err = t.p.publishTransactions(ctx, &t.book); err == nil && t.proof != nil {
		t.proof.finish()
	}
	if err == nil && len(t.pending.Files) > 0 {
		return t.p.recoverRanges(ctx, t.book)
	}
	return err
}
