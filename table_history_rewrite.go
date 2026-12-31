package main

import (
	"context"
	"encoding/json"
	"slices"
)

// Produce replacement objects in uncommitted suffixes, verify those through
// the normal reader, then reuse range reclamation's atomic catalog switch.
// A failure before that switch cannot hide or remove a published row.
func (s *tableSegments) compactHistory(ctx context.Context, p tableStorePin, view historyReview, plan *historyPlan) error {
	if e := plan.verifyIdentities(ctx, p); e != nil {
		return e
	}
	before := p.book
	writer := p
	writer.book = nil
	w, e := writer.beginRangeWrite()
	if e != nil {
		return e
	}
	defer w.close()
	if w.book.Revision != before.Revision {
		return errStateChanged
	}
	writer.txWrite = w
	dirty := make(map[int64]bool)
	replaced := make(map[string]bool)
	for _, script := range []bool{true, false} {
		for i, h := range before.Columns {
			if !h.transactionColumns() || h.Plan.Fields.has("outputs.script_pubkey") != script {
				continue
			}
			if e := ctx.Err(); e != nil {
				return e
			}
			next := h
			next.Pages = slices.Clone(h.Pages)
			next.Bytes = 0
			from := h.Plan.From
			oldLive, newLive := h.id(), h.id()
			for j := 0; j <= len(h.Pages); j++ {
				refs, err := h.refs(p, j)
				if err != nil {
					return err
				}
				refs = slices.Clone(refs)
				pageChanged := false
				for k, ref := range refs {
					if ref.From != from {
						return errTableSegmentDamage
					}
					from = ref.To + 1
					if h.Live != "" {
						oldLive = tableLiveNext(oldLive, ref)
					}
					if ref.From <= view.Through {
						set, _, err := h.openChunkRef(ctx, p, ref)
						if err != nil {
							return err
						}
						if _, err = set.verifyLocked(ctx, p.app); err != nil {
							return err
						}
						change, err := plan.selectGaps(ctx, set)
						if err != nil {
							return err
						}
						if change {
							buf, err := set.encodeColumns()
							if err != nil {
								return err
							}
							refs[k], err = writer.writeColumnChunk(ctx, set, buf, false)
							if err != nil {
								return err
							}
							replaced[refs[k].Hash] = true
							first, _ := before.rangeAt(ref.From)
							dirty[first] = true
							pageChanged = true
						}
					}
					if h.Live != "" {
						newLive = tableLiveNext(newLive, refs[k])
					}
					next.Bytes += refs[k].Bytes
				}
				if j == len(h.Pages) {
					next.Tail = refs
				} else if pageChanged {
					last := refs[len(refs)-1].To
					raw, _ := json.Marshal(refs)
					next.Pages[j], err = writer.putTxPage(ctx, last, raw)
					if err != nil {
						return err
					}
					first, _ := before.rangeAt(last)
					dirty[first] = true
				}
			}
			if from != h.Through+1 || h.Live != "" && oldLive != h.Live {
				return errTableSegmentDamage
			}
			if h.Live != "" {
				next.Live = newLive
			}
			next.Checksum = next.digest()
			w.book.Columns[i] = next
		}
	}
	if e = plan.check(view.Eligible+view.Removed, view.Removed); e != nil {
		return e
	}
	if e = w.flush(ctx); e != nil {
		return e
	}
	w.book.History = &outputHistory{Prune: true, Removed: plan.spent, Through: view.Through, Anchor: plan.base.Hash}
	candidate := p
	candidate.book = &w.book
	keep := map[string]bool{}
	for _, h := range w.book.Columns {
		// Only an explicit window resume can release an interrupted
		// append's outgoing reference. History pruning may run first.
		if h.Window != nil && h.Window.Pending != nil {
			keep[h.Window.Pending.Ref.Hash] = true
			if page := h.Window.Pending.Page; page != "" {
				keep[page] = true
			}
		}
		if !h.valid(h.id()) {
			return errTableSegmentDamage
		}
		for j := 0; j <= len(h.Pages); j++ {
			refs, e := h.refs(candidate, j)
			if e != nil {
				return e
			}
			if j < len(h.Pages) {
				keep[h.Pages[j]] = true
			}
			for _, ref := range refs {
				keep[ref.Hash] = true
				if ref.Shape != "" {
					keep[ref.Shape] = true
				}
				if replaced[ref.Hash] {
					set, _, e := h.openChunkRef(ctx, candidate, ref)
					if e != nil {
						return e
					}
					if set.pruned == nil {
						return errTableSegmentDamage
					}
					delete(replaced, ref.Hash)
				}
			}
		}
	}
	if len(replaced) > 0 {
		return errTableSegmentDamage
	}
	for _, h := range w.book.Columns {
		delete(s.checks, h.id())
	}
	return w.rewrite(ctx, dirty, func(slot txSlot) bool { return slot.kind >= txBoundaries || keep[slot.name] }, true)
}
