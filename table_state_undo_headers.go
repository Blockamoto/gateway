package main

import (
	"context"
	"errors"
	"fmt"

	"./internal/leveldb"
)

// A column receipt covers *all* headers of its chunk. A rewind can end
// inside it. The state checkpoint alone proves the selected tip, but cannot
// supply the missing 80-byte headers for checking that original receipt.
// Heights are at most 2^31-1. The high half of the frame keyspace holds
// verification bytes only. They are outside the checkpoint iterator and
// never supply a selected header, a coin, or an additional rollback step.
func undoHeaderKey(height int64) []byte { return frameKey(height | (1 << 31)) }

// Older builds wrote the same checkpoint and journal without the optional
// headers. Only an approved Transactions run can fill these. Verify every
// height against its original frame, without changing the state revision.
func (f *fieldRunner) prepareUndoHeaders(ctx context.Context) error {
	h, p := f.coinHead, f.source.pin
	if len(h.Frames) < 2 || !h.Policy.positionsOnly() || p.book == nil || p.book.Format != transactionsFormat {
		return nil
	}
	p.app.headerChainMu.RLock()
	defer p.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	missing := false
	if e := p.readCoins(ctx, func(d *tableStateDB, head stateHead) error {
		if d == nil || head.Revision != h.Revision {
			return errStateChanged
		}
		for _, frame := range h.Frames[1:] {
			if e := ctx.Err(); e != nil {
				return e
			}
			raw, e := d.db.Get(undoHeaderKey(frame.Height), stateIngestRead)
			if e != nil && !errors.Is(e, leveldb.ErrNotFound) {
				return e
			}
			if len(raw) != 80 || displayUndoHash(raw) != frame.Hash {
				missing = true
				break
			}
		}
		return nil
	}); e != nil || !missing {
		return e
	}
	if e := checkFieldPin(ctx, p); e != nil {
		return e
	}
	b, e := f.openCoins(ctx)
	if e != nil {
		return e
	}
	return f.publishSecondary(ctx, b)
}

// Called under the same header and folder locks as the state publication.
// Preserve the detached suffix on rewind. A later publication replaces
// it or expires its base. A base never moves backwards, bounding the
// stored interval to maxStateUndo headers across repeated rewinds.
func (b *stateBatch) saveUndoHeaders(ctx context.Context, p tableStorePin, batch leveldb.BatchReplay) error {
	h := b.head
	if !h.Policy.positionsOnly() || len(h.Frames) == 0 {
		return nil
	}
	base, end := h.Frames[0].Height, h.tip().Height
	// Never consult a replacement branch for a detached suffix.
	if len(b.prior) > 0 && b.prior[len(b.prior)-1].Height > end {
		return nil
	}
	if len(b.prior) != 0 {
		// A short limit can expire several heights from a detached
		// range in a single replay batch. Avoid a tombstone per block
		// when the user has Undo off and there is no such range.
		first := b.prior[0].Height
		for at := first + 1; at <= min(base, first+maxStateUndo); at++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			if at > b.prior[len(b.prior)-1].Height {
				_, err := b.base.Get(undoHeaderKey(at), stateIngestRead)
				if errors.Is(err, leveldb.ErrNotFound) {
					continue
				}
				if err != nil {
					return err
				}
			}
			batch.Delete(undoHeaderKey(at))
		}
	}
	if end == base {
		return nil
	}
	start := base + 1
	if len(b.prior) > 1 && b.start != h.Revision {
		last := b.prior[len(b.prior)-1]
		if last.Height >= start {
			// An older RC11 profile has only frames. Fill its still-checked
			// window once on the next commit, never from a status read.
			raw, e := b.base.Get(undoHeaderKey(last.Height), stateIngestRead)
			if e != nil && !errors.Is(e, leveldb.ErrNotFound) {
				return e
			}
			if len(raw) == 80 && displayUndoHash(raw) == last.Hash {
				start = last.Height + 1
			}
		}
	}
	if start > end {
		return nil
	}
	data, e := p.app.tableHeaderBatchLocked(start, end)
	if e != nil {
		return e
	}
	for at := start; at <= end; at++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		hdr := data[:80]
		if displayUndoHash(hdr) != h.Frames[at-base].Hash {
			return errStateChanged
		}
		batch.Put(undoHeaderKey(at), hdr)
		data = data[80:]
	}
	return nil
}
func displayUndoHash(raw []byte) string {
	h := hash256(raw)
	return reverseHex(h[:])
}

// The original suffix authenticates an immutable chunk only. The returned
// set is clipped to the common, selected prefix before anyone can read a
// row. A missing or altered suffix must never bypass the receipt check.
type undoColumnView struct {
	db      stateReader
	through int64
}

func (u undoColumnView) open(ctx context.Context, p tableStorePin, h *tableSegmentHead, ref tableSegmentRef) (*bitcoinFieldSet, error) {
	if u.db == nil || ref.To <= u.through || p.book == nil || p.book.Format != transactionsFormat || !h.transactionColumns() {
		set, _, e := h.openChunkRef(ctx, p, ref)
		return set, e
	}
	if ref.From > u.through || ref.To-u.through > maxStateUndo || !ref.validShape(h) || !bitcoinFieldBounds(ref.From, ref.To) || ref.Bytes < int64(columnReceiptSize) || ref.Bytes > bitcoinFieldMaxBytes {
		return nil, errTableSegmentDamage
	}
	// If an earlier checked output is being read on a lagging secondary,
	// its whole chunk may still be on the selected branch.
	if s, _, err := h.openChunkRef(ctx, p, ref); err == nil {
		return s, nil
	}
	headers, e := p.app.tableHeaderBatchLocked(ref.From, u.through)
	if e != nil {
		return nil, e
	}
	prefix := u.through - ref.From + 1
	for at := u.through + 1; at <= ref.To; at++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		raw, err := u.db.Get(undoHeaderKey(at), stateIngestRead)
		if err != nil && !errors.Is(err, leveldb.ErrNotFound) {
			return nil, err
		}
		if len(raw) != 80 {
			return nil, fmt.Errorf("cannot check saved output chunk %d–%d without its original headers", ref.From, ref.To)
		}
		headers = append(headers, raw...)
	}
	s, e := p.rangeColumnWithHeaders(ctx, ref, h.Plan.Fields, headers)
	if e != nil {
		return nil, e
	}
	if int64(len(s.headers)) <= prefix || prefix < 1 {
		return nil, errTableSegmentDamage
	}
	stop := s.headers[prefix].Start
	if int(stop[0]) > len(s.transactions) || int(stop[2]) > len(s.outputs) || len(s.amounts) > 0 && int(stop[2]) > len(s.amounts) {
		return nil, errTableSegmentDamage
	}
	s.headers = s.headers[:prefix:prefix]
	s.meta.To = u.through
	s.transactions = s.transactions[:stop[0]:stop[0]]
	s.outputs = s.outputs[:stop[2]:stop[2]]
	if len(s.amounts) > 0 {
		s.amounts = s.amounts[:stop[2]:stop[2]]
	}
	return s, nil
}

// Check that the retained suffix really extended the selected tip and
// reaches each immutable Spends piece's original anchor. Never return the
// detached data as selected coverage. This path is unavailable on a changed
// branch, a gap or a missing proof. After rewind the checked tip may
// advance again before the secondary has replayed that prefix.
func (p tableStorePin) withUndoPrefix(ctx context.Context, v blockHashLookup, read func(undoColumnView) error) error {
	tip := v.headerCount - 1
	if tip < 0 || p.book == nil || p.book.Format != transactionsFormat || !p.sharedSpends(locatorSpenders) || p.book.commonThrough() <= tip {
		return errLocatorStale
	}
	return p.readCoins(ctx, func(d *tableStateDB, h stateHead) error {
		if d == nil || !h.Policy.positionsOnly() || h.tip().Height < 0 || h.tip().Height > tip {
			return errLocatorStale
		}
		if e := p.checkSecondary(ctx, h, v); e != nil {
			return e
		}
		u := undoColumnView{db: d.db, through: tip}
		end := tip
		for _, part := range p.book.Spends.Pieces {
			end = max(end, part.To)
		}
		if end <= tip || end-tip > maxStateUndo {
			return errLocatorStale
		}
		suffix := make([][32]byte, 1, end-tip+1)
		selected, e := v.at(tip)
		if e != nil || !selected.LocalHeader {
			return errLocatorStale
		}
		suffix[0] = selected.HashRaw
		for n := tip + 1; n <= end; n++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			b, e := d.db.Get(undoHeaderKey(n), stateIngestRead)
			if e != nil || len(b) != 80 || [32]byte(b[4:36]) != suffix[len(suffix)-1] {
				return errLocatorStale
			}
			suffix = append(suffix, hash256(b))
		}
		for _, part := range p.book.Spends.Pieces {
			if e := ctx.Err(); e != nil {
				return e
			}
			if part.To > tip {
				if reverseHex(suffix[part.To-tip][:]) != part.Tip {
					return errLocatorStale
				}
			} else {
				at, e := v.at(part.To)
				if e != nil || !at.LocalHeader || at.HashDisplay != part.Tip {
					return errLocatorStale
				}
			}
		}
		if e := p.book.Spends.checkFiles(ctx, p); e != nil {
			return e
		}
		return read(u)
	})
}

// A shorter selection can reuse only the past part of a range. Verify
// the boundary chunk of each covered column, including its original
// receipt. The table's normal full-range checks remain independent.
func (u undoColumnView) checkBoundary(ctx context.Context, p tableStorePin) error {
	var seen byte
	var cache transactionCache
	for i := range p.book.Columns {
		h := &p.book.Columns[i]
		if !h.transactionColumns() || h.Plan.From > u.through || h.Through < u.through {
			continue
		}
		p.live = h.Live != ""
		ref, e := cache.at(ctx, h, p, u.through)
		if e != nil {
			return e
		}
		set, e := u.open(ctx, p, h, ref)
		if e != nil {
			return e
		}
		if _, e = set.verifyLocked(ctx, p.app); e != nil {
			return e
		}
		seen |= outputColumnRoles(h.Plan.Fields)
	}
	if seen != outputScript|outputValue {
		return errIncompleteTransactions
	}
	return nil
}
