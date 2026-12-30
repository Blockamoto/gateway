package main

import (
	"context"
	"io"
	"slices"
)

// A shape and its data keep the same content hashes as a loose RC11 chunk.
// The only physical lookup key is the checked range plus the content hash.
// A digest can therefore be shared by independently selected columns.
func (p tableStorePin) putTxBlob(ctx context.Context, kind byte, s *bitcoinFieldSet, b []byte) (string, error) {
	if p.txWrite == nil {
		return p.writeSegmentObject(ctx, b)
	}
	return p.txWrite.blob(ctx, kind, outputColumnRoles(s.meta.Fields), s.meta.From, s.meta.To, b)
}
func (p tableStorePin) putTxPage(ctx context.Context, to int64, b []byte) (string, error) {
	if p.txWrite == nil {
		return p.writeSegmentObject(ctx, b)
	}
	return p.txWrite.blob(ctx, txTablePage, 0, to, to, b)
}
func (p tableStorePin) savedPage(h *tableSegmentHead, hash string) ([]byte, error) {
	if !p.legacyTransactions && h.transactionColumns() {
		if e := p.pinTransactions(); e != nil {
			return nil, e
		}
		if p.book.Format == transactionsFormat {
			for _, v := range p.book.Ranges {
				if slices.Contains(v.Tables, hash) {
					return p.txReadBytes(hash, v.First, txTablePage, tableSegmentPageSize*256)
				}
			}
			return nil, errTableSegmentDamage
		}
	}
	return recipeStoreReadBounded(p.segmentBlobPath(hash), tableSegmentPageSize*256)
}

func (p tableStorePin) rangeColumn(ctx context.Context, ref tableSegmentRef, fields bitcoinFields) (*bitcoinFieldSet, error) {
	return p.rangeColumnWithHeaders(ctx, ref, fields, nil)
}
func (p tableStorePin) rangeColumnWithHeaders(ctx context.Context, ref tableSegmentRef, fields bitcoinFields, headers []byte) (*bitcoinFieldSet, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	file, e := p.section(ref.Hash, ref.From, txColumns)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	if file.slot.from != ref.From || file.slot.to != ref.To || file.slot.fields != outputColumnRoles(fields) || file.Size() > ref.Bytes {
		return nil, errTableSegmentDamage
	}
	if headers == nil {
		return p.openColumnsLocked(ctx, file, ref, fields, int(file.Size()))
	}
	raw, err := p.readColumnChunk(file, ref, int(file.Size()))
	if err != nil {
		return nil, err
	}
	return p.decodeColumnImage(ctx, ref, fields, int(file.Size()), raw, headers)
}
func (p tableStorePin) checkRangeColumn(r tableSegmentRef) error {
	b, e := p.txReadBytes(r.Hash, r.From, txColumns, r.Bytes)
	if e != nil {
		return e
	}
	n := r.Bytes - int64(len(b))
	if r.Shape == "" {
		if n != 0 {
			return errTableSegmentDamage
		}
		return nil
	}
	if n < minSharedShape {
		return errTableSegmentDamage
	}
	raw, e := p.txReadBytes(r.Shape, r.From, txShape, n)
	if e != nil || int64(len(raw)) != n {
		return errTableSegmentDamage
	}
	return nil
}
func (p tableStorePin) amountSpan(ctx context.Context, ref tableSegmentRef, key string, off uint32, b []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if p.book == nil || p.book.Format != transactionsFormat {
		return readTransactionSpan(ctx, p.segmentBlobPath(key), off, b)
	}
	kind := txColumns
	if key == ref.Shape {
		kind = txShape
	}
	s, err := p.section(key, ref.From, kind)
	if err != nil {
		return err
	}
	defer s.Close()
	if int64(off)+int64(len(b)) > s.Size() || s.Size() > ref.Bytes {
		return errTableSegmentDamage
	}
	if _, e := s.ReadAt(b, int64(off)); e != nil {
		return errTableSegmentDamage
	}
	return nil
}

func (t *txRangeWrite) locator(ctx context.Context, r *locatorPiece, write func(io.Writer) error) error {
	kind := txBoundaries
	if r.Search {
		kind = txSearch
	}
	s := txSlot{kind: kind, fields: outputSpend, name: r.Name, from: r.From, to: r.To}
	return t.append(ctx, s, r.bytes(locatorSpenders), func() int64 { return r.bytes(locatorSpenders) }, write)
}

func hasNativeSpends(ctx context.Context) bool {
	w, _ := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary)
	if w.group != nil {
		for _, b := range w.group.batches {
			if b.outputs != 0 {
				return true
			}
		}
	}
	return false
}
func (a *app) transactionRangeEnd(from int64) (int64, error) {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return 0, e
	}
	if p.legacyTransactions {
		return 1<<31 - 1, nil
	}
	b, e := p.transactionBook()
	if e != nil {
		return 0, e
	}
	_, last := b.rangeAt(from)
	return last, nil
}

func (p tableStorePin) saveLocatorPiece(ctx context.Context, id string, r *locatorPiece, write func(io.Writer) error) error {
	if p.txWrite != nil {
		if !p.sharedSpends(id) {
			return errLocatorDamage
		}
		return p.txWrite.locator(ctx, r, write)
	}
	if p.sharedSpends(id) {
		return errLocatorDamage
	}
	return p.publishMeasured(ctx, locatorPath(p, id, r.Name+".loc"), r.bytes(id), func() int64 { return r.bytes(id) }, write)
}

func (p tableStorePin) checkSpendsRanges(ctx context.Context, h locatorHead) error {
	volumes := make(map[int]*txFileDirectory)
	for _, group := range [][]locatorPiece{h.Pieces, h.Runs} {
		for _, r := range group {
			if err := ctx.Err(); err != nil {
				return err
			}
			i := p.book.rangeIndex(r.From)
			if i == len(p.book.Ranges) {
				return errLocatorDamage
			}
			d := volumes[i]
			if d == nil {
				v := p.book.Ranges[i]
				f, e := p.openVolume(v)
				if e != nil {
					return e
				}
				f.Close()
				d, e = p.volumeDirectory(v)
				if e != nil {
					return e
				}
				volumes[i] = d
			}
			s, ok := d.entries[r.Name]
			if !ok || !r.matchesFrame(s) {
				return errLocatorDamage
			}
		}
	}
	return nil
}

func (r locatorPiece) sectionKind() byte {
	if r.Search {
		return txSearch
	}
	return txBoundaries
}
func (r locatorPiece) matchesFrame(s txSlot) bool {
	return s.name == r.Name && s.kind == r.sectionKind() && s.from == r.From && s.to == r.To && s.size == r.bytes(locatorSpenders)
}

func (p tableStorePin) openSpendsSection(r locatorPiece) (*txSection, error) {
	s, e := p.section(r.Name, r.From, r.sectionKind())
	if e != nil {
		return nil, e
	}
	if !r.matchesFrame(s.slot) {
		s.Close()
		return nil, errLocatorDamage
	}
	return s, nil
}
