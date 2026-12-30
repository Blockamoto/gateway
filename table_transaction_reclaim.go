package main

// Spends searches remain sorted by full output key. Bound all merges to the
// file owning the *input*. A new spend never edits its funding range.
// A clear operation copies the surviving sections before retiring a file.
import (
	"./internal/updateapply"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"slices"
	"sort"
)

func (t *txRangeWrite) planSpends(runs []locatorPiece, fresh *locatorPart, split int64) ([]locatorPiece, []locatorWrite) {
	first, last := t.book.rangeAt(fresh.From)
	var keep, local []locatorPiece
	for _, r := range runs {
		if r.From >= first && r.To <= last {
			local = append(local, r)
		} else {
			keep = append(keep, r)
		}
	}
	local, work := planLocatorSearch(local, fresh, split)
	return append(keep, local...), work
}

func (t *txRangeWrite) publishSpends(ctx context.Context, prior locatorHead) error {
	if err := t.flush(ctx); err != nil {
		return err
	}
	live := make(map[string]bool)
	h := &t.book.Spends
	for _, group := range [][]locatorPiece{h.Pieces, h.Runs} {
		for _, r := range group {
			live[r.Name] = true
		}
	}
	dirty := make(map[int64]bool)
	for _, group := range [][]locatorPiece{prior.Pieces, prior.Runs} {
		for _, r := range group {
			if !live[r.Name] {
				first, _ := t.book.rangeAt(r.From)
				dirty[first] = true
			}
		}
	}
	if len(dirty) == 0 {
		return t.commit(ctx)
	}
	return t.rewrite(ctx, dirty, func(s txSlot) bool { return s.kind != txBoundaries && s.kind != txSearch || live[s.name] }, len(live) == 0 || len(h.Pieces) > 0 && h.Pieces[len(h.Pieces)-1].Keep != 0)
}

// Active runs sometimes replace a small number of sorted pages. Batch the
// physical reclamation so that a few KB never force a rewrite of the entire
// range. A deliberate field clear always releases its unreferenced sections.
func (t *txRangeWrite) rewrite(ctx context.Context, dirty map[int64]bool, keep func(txSlot) bool, force bool) error {
	snap := slices.Clone(t.book.Ranges)
	for _, v := range snap {
		if !dirty[v.First] {
			continue
		}
		d, e := t.p.volumeDirectory(v)
		if e != nil {
			return e
		}
		var changes int64
		var slots []txSlot
		for _, s := range d.entries {
			if keep(s) {
				slots = append(slots, s)
			} else {
				changes += s.size + txFrameBytes
			}
		}
		if changes == 0 || len(slots) > 0 && !force && changes < max(int64(1<<20), v.Size/6) {
			continue
		}
		if len(slots) == 0 {
			if err := t.noteRanges(ctx, v); err != nil {
				return err
			}
			i := t.book.rangeIndex(v.First)
			t.book.Ranges = slices.Delete(t.book.Ranges, i, i+1)
		} else {
			if e = t.retain(ctx, v, slots); e != nil {
				return e
			}
		}
	}
	return t.commit(ctx)
}

func (t *txRangeWrite) retain(ctx context.Context, v txRange, slots []txSlot) error {
	if e := t.p.checkSpace(t.p.rangesRoot(), v.Size); e != nil {
		return e
	}
	source, e := t.p.openVolume(v)
	if e != nil {
		return e
	}
	defer source.Close()
	sort.Slice(slots, func(i, j int) bool { return slots[i].offset < slots[j].offset })
	if _, e = t.startVolume(ctx, v.First, v.Last, true); e != nil {
		return e
	}
	sums := make(map[string]string, len(slots))
	for _, s := range slots {
		if e = s.check(source); e != nil {
			return e
		}
		sum := sha256.New()
		if e = t.append(ctx, s, s.size, func() int64 { return s.size }, func(w io.Writer) error {
			return copyTxSection(ctx, io.MultiWriter(w, sum), io.NewSectionReader(source, s.offset+txFrameBytes, s.size), s.size)
		}); e != nil {
			return e
		}
		digest := hex.EncodeToString(sum.Sum(nil))
		if s.kind < txBoundaries && digest != s.name {
			return errTableSegmentDamage
		}
		sums[s.name] = digest
	}
	if err := t.flush(ctx); err != nil {
		return err
	}
	current := t.book.Ranges[t.book.rangeIndex(v.First)]
	f, err := t.p.openVolume(current)
	if err != nil {
		return err
	}
	defer f.Close()
	dir, err := t.p.volumeDirectory(current)
	if err != nil {
		return err
	}
	if len(sums) != len(dir.entries) {
		return errTableSegmentDamage
	}
	for _, old := range slots {
		s, ok := dir.entries[old.name]
		if !ok || s.header() != old.header() || s.check(f) != nil {
			return errTableSegmentDamage
		}
		sum := sha256.New()
		if err = copyTxSection(ctx, sum, io.NewSectionReader(f, s.offset+txFrameBytes, s.size), s.size); err != nil {
			return err
		}
		if hex.EncodeToString(sum.Sum(nil)) != sums[s.name] {
			return errTableSegmentDamage
		}
	}
	return nil
}
func copyTxSection(ctx context.Context, w io.Writer, r io.Reader, n int64) error {
	buf := make([]byte, min(n, 1<<20))
	for n > 0 {
		if e := ctx.Err(); e != nil {
			return e
		}
		b := buf[:min(n, int64(len(buf)))]
		if _, e := io.ReadFull(r, b); e != nil {
			return e
		}
		if m, e := w.Write(b); e != nil {
			return e
		} else if m != len(b) {
			return io.ErrShortWrite
		}
		n -= int64(len(b))
	}
	return nil
}

func (p tableStorePin) retireRange(v txRange) error {
	if e := p.writable(); e != nil {
		return e
	}
	if e := updateapply.CheckPath(p.rangePath(v)); e != nil {
		return e
	}
	b, e := p.transactionBook()
	if e != nil {
		return e
	}
	for _, active := range b.Ranges {
		if active.filename() == v.filename() {
			return errStateChanged
		}
	}
	root, e := os.OpenRoot(p.rangesRoot())
	if e != nil {
		return e
	}
	defer root.Close()
	f, e := p.openVolume(v)
	if e != nil {
		return e
	}
	st, e := f.Stat()
	f.Close()
	if e != nil {
		return e
	}
	other, e := root.Lstat(v.filename())
	if e != nil || !windowRegularFile(other) || !os.SameFile(st, other) || st.Size() != v.Size {
		return errTableSegmentDamage
	}
	if e = root.Remove(v.filename()); e != nil {
		return e
	}
	p.app.accountReleased(st.Size())
	return syncDirectory(p.rangesRoot())
}
