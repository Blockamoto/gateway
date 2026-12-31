package main

import "context"

// Apply an existing explicit field removal to all affected range files with
// one catalog replacement. Live and finite owners can share the same shape.
// Recheck retained fields before retiring any referenced source bytes.
func (p *retentionPlan) prepareRangeEdits() (*txRangeWrite, error) {
	for _, e := range p.edits {
		if e.pin.legacyTransactions {
			continue
		}
		next := e.before
		next.Plan.Fields = e.keep
		if e.before.rangeColumns() || next.rangeColumns() {
			return e.pin.beginRangeWrite()
		}
	}
	for _, r := range p.runs {
		if r.section != "" {
			return r.pin.beginRangeWrite()
		}
	}
	return nil, nil
}

func (p *retentionPlan) commitRangeEdits(ctx context.Context, s *tableSegments, w *txRangeWrite) error {
	if err := w.flush(ctx); err != nil {
		return err
	}
	pin := w.p
	pin.book = &w.book
	affected := map[string]bool{}
	for _, e := range p.edits {
		if e.pin.legacyTransactions || !e.before.rangeColumns() {
			continue
		}
		id := e.before.id()
		found := false
		for i, h := range w.book.Columns {
			if h.id() != id {
				continue
			}
			if h.Checksum != e.before.Checksum {
				return errStateChanged
			}
			if err := h.eachObject(ctx, pin, func(k string) { affected[k] = true }); err != nil {
				return err
			}
			w.book.Columns = append(w.book.Columns[:i], w.book.Columns[i+1:]...)
			delete(s.checks, id)
			found = true
			break
		}
		if !found {
			return errStateChanged
		}
	}
	for _, e := range p.edits {
		h := e.after
		if e.pin.legacyTransactions || h == nil || !h.rangeColumns() {
			continue
		}
		for j := 0; j <= len(h.Pages); j++ {
			refs, err := h.refs(pin, j)
			if err != nil {
				return err
			}
			for _, ref := range refs {
				if _, _, err = h.openChunkRef(ctx, pin, ref); err != nil {
					return err
				}
			}
		}
		w.book.put(*h)
		delete(s.checks, h.id())
	}
	if !w.book.hasOutputColumns() && w.book.History != nil {
		if w.book.History.Prune {
			w.book.History = &outputHistory{Prune: true}
		} else {
			w.book.History = nil
		}
	}
	for _, h := range w.book.Columns {
		if err := h.eachObject(ctx, pin, func(k string) { delete(affected, k) }); err != nil {
			return err
		}
	}
	dirty := make(map[int64]bool)
	for _, r := range p.runs {
		if r.section == "" {
			continue
		}
		i, ok := w.book.resultAt(r.section)
		if !ok || w.book.Results[i].Hash != r.digest {
			return errStateChanged
		}
		old := w.book.Results[i]
		sc, err := pin.openResult(old)
		if err != nil {
			return err
		}
		if err = verifyResult(ctx, sc, old); err != nil {
			return err
		}
		first, _ := w.book.rangeAt(old.Height)
		dirty[first] = true
		w.book.Results = append(w.book.Results[:i], w.book.Results[i+1:]...)
	}
	liveResults := w.book.resultSections()
	for _, v := range w.book.Ranges {
		d, e := pin.volumeDirectory(v)
		if e != nil {
			return e
		}
		for k, slot := range d.entries {
			if slot.kind < txBoundaries && affected[k] {
				dirty[v.First] = true
				break
			}
		}
	}
	return w.rewrite(ctx, dirty, func(v txSlot) bool {
		if v.kind == txAttachment {
			return liveResults[v.name]
		}
		return v.kind >= txBoundaries || !affected[v.name]
	}, true)
}
