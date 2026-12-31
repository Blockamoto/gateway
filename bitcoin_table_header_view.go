package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

// The normal content-addressed chunk reference commits to this receipt.
// Keep the only persistent payload in the verified 80-byte header file.
var errTableReceiptChain = errors.New("selected headers no longer match the stored range receipt")

const headerViewMagic = "GWHVIEW1"
const headerViewSize = len(headerViewMagic) + sha256.Size

func (s *bitcoinFieldSet) encodeLiveSegment() ([]byte, error) {
	if !s.meta.Fields.has("header") || len(s.meta.Fields.names()) != 1 {
		return s.encodeSegment()
	}
	digest := sha256.New()
	if err := binary.Write(digest, binary.LittleEndian, s.meta); err != nil {
		return nil, err
	}
	for i := range s.headers {
		digest.Write(s.headers[i].Header[:])
	}
	return digest.Sum([]byte(headerViewMagic)), nil
}

// Called with the selected chain pinned. Never cache a view across chain
// changes. Older materialized chunks still use the original decoder.
func (p tableStorePin) openHeaderViewLocked(ctx context.Context, f io.ReaderAt, r tableSegmentRef, fields bitcoinFields) (*bitcoinFieldSet, error) {
	if !bitcoinFieldBounds(r.From, r.To) || !fields.has("header") || len(fields.names()) != 1 || p.app == nil {
		return nil, errTableSegmentDamage
	}
	var receipt [headerViewSize]byte
	if _, err := f.ReadAt(receipt[:], 0); err != nil {
		return nil, err
	}
	if recipeStoreHash(receipt[:]) != r.Hash {
		return nil, errTableSegmentDamage
	}
	b, err := p.app.tableHeaderBatchLocked(r.From, r.To)
	if err != nil {
		return nil, err
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(r.From, r.To, fields)}
	for i := r.From; i <= r.To; i++ {
		if err := p.app.appendBitcoinHeight(ctx, s, i, b, nil, nil, nil); err != nil {
			return nil, err
		}
	}
	s.finishBitcoinFields()
	want, err := s.encodeLiveSegment()
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(want, receipt[:]) {
		return nil, errTableReceiptChain
	}
	return s, s.checkRecords(ctx)
}
