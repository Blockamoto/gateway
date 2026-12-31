package main

import "context"

// A sliding source and its secondary lookups use the same catalogue as
// permanent entries, with small parts to bound work on a window advance.
func (p tableStorePin) expiringSource(src secondarySource) bool {
	if src.Kind != "live" && src.Kind != "live-calculation" {
		return false
	}
	p.live = true
	id := src.ID
	if src.Kind == "live-calculation" {
		row, err := p.openRun(p.liveRunsDir(), src.ID, false)
		if err != nil || !tableLiveDefinition(row) {
			return false
		}
		id = row.SourceID
	}
	h, err := p.readHead(id)
	return err == nil && h.Window != nil
}

// Finish a checked pending release in one publication. An interruption
// leaves the pending head and all of its receipts available to resume.
// A finite selection can point at the same section as a live window.
func (p tableStorePin) finishRangeWindow(ctx context.Context, h *tableSegmentHead, remove []tableWindowFile) error {
	p.expiring = true
	return p.editResults(ctx, h.Through, true, func(q tableStorePin) error {
		current, err := q.readHead(h.id())
		if err != nil || current.Checksum != h.Checksum || h.Window == nil || h.Window.Pending == nil || h.digest() != h.Checksum {
			return errTableSegmentDamage
		}
		if err = q.releaseWindowSecondaries(ctx, h, remove, true); err != nil {
			return err
		}
		drop := h.Window.Pending
		claims := make(map[string]bool)
		receipts := make(map[string]bool)
		for _, f := range remove {
			if f.receipt {
				key := "l/" + f.id
				i, ok := q.book.resultAt(key)
				if !ok || q.book.Results[i].Hash != f.digest || q.book.Results[i].Height != drop.Ref.To {
					return errTableSegmentDamage
				}
				receipts[key] = true
				continue
			}
			if f.id == "" || f.id != f.digest || f.id != drop.Ref.Hash && f.id != drop.Page {
				return errTableSegmentDamage
			}
			claims[f.id] = true
		}
		if len(receipts) > 0 {
			if err = q.removeResults(ctx, true, func(key string) bool { return receipts[key] }); err != nil {
				return err
			}
		}
		next := *h
		win := *h.Window
		win.Pending = nil
		next.Window = &win
		next.Checksum = next.digest()
		q.book.put(next)
		for i := range q.book.Columns {
			owner := &q.book.Columns[i]
			if len(claims) == 0 {
				break
			}
			if owner.Through < drop.Ref.From {
				continue
			}
			if err = owner.eachObject(ctx, q, func(k string) { delete(claims, k) }); err != nil {
				return err
			}
		}
		if len(claims) != 0 {
			first, _ := q.book.rangeAt(drop.Ref.From)
			q.resultEdit.dirty[first] = true
			q.resultEdit.dropped = claims
		}
		*h = next
		return nil
	})
}
