package main

import (
	"bytes"
	"context"
	"fmt"
)

// The same lane order is used by the on-disk encoder and by a read-only
// single-height join. Joining never creates a second persisted row set.
// Cardinalities (the first four lanes) must agree byte-for-byte.
type columnParts [16][]byte
type bitcoinColumnJoin struct {
	header [80]byte
	height int64
	mask   bitcoinFields
	data   columnParts
}

func (f bitcoinFields) wireFields() bitcoinFields {
	// Keep every native column but exclude derived fields and token indexes.
	return f &^ (2 | 1<<17 | 1<<18 | 7<<28)
}
func (f bitcoinFields) reconstructable() bool {
	const fixed bitcoinFields = 1<<11 | 1<<16 | 7<<19 | 7<<23
	return f.columnar() && f&fixed == fixed && (f.has("transactions.marker") || f.has("transactions.flag") || f.has("witnesses.data"))
}

func (j *bitcoinColumnJoin) add(s *bitcoinFieldSet, height int64) error {
	return j.addSelected(s, height, s.meta.Fields.wireFields())
}
func (j *bitcoinColumnJoin) addSelected(s *bitcoinFieldSet, height int64, f bitcoinFields) error {
	s, k := s.at(height)
	if k < 0 || k >= len(s.headers) || !s.meta.Fields.columnar() {
		return errTableMissing
	}
	h := s.headers[k]
	if h.TxCount == 0 || !f.columnar() {
		return errTableMissing
	}
	if j.mask != 0 && (j.header != h.Header || j.height != height) {
		return errTableSegmentDamage
	}
	start := h.Start
	end := s.cursor()
	if k+1 < len(s.headers) {
		end = s.headers[k+1].Start
	}
	for n := range start {
		if end[n] < start[n] || end[n] > s.cursor()[n] {
			return errTableSegmentDamage
		}
	}
	part := bitcoinFieldSet{meta: newBitcoinFieldMeta(height, height, f), headers: []bitcoinHeaderRecord{h}, blobs: s.blobs}
	if f.scope("transactions") {
		part.transactions = s.transactions[start[0]:end[0]]
		if uint32(len(part.transactions)) != h.TxCount {
			return errTableSegmentDamage
		}
	}
	if f.scope("inputs") {
		part.inputs = s.inputs[start[1]:end[1]]
	}
	if f.scope("outputs") {
		if s.pruned != nil {
			for i := start[2]; i < end[2]; i++ {
				if s.prunedAt(int(i)) {
					return errPrunedOutput
				}
			}
		}
		part.outputs = s.outputs[start[2]:end[2]]
		if f.has("outputs.value_sats") {
			part.amounts = s.amounts[start[2]:end[2]]
		}
	}
	if f.scope("witnesses") {
		part.witnesses = s.witnesses[start[3]:end[3]]
	}
	var data columnParts
	if _, err := part.writeColumns(&data); err != nil {
		return err
	}
	for lane, b := range data {
		if b != nil && j.data[lane] != nil && !bytes.Equal(j.data[lane], b) {
			return fmt.Errorf("saved columns disagree at block %d (part %d)", height, lane)
		}
	}
	for lane, b := range data {
		if b != nil {
			j.data[lane] = b
		}
	}
	j.mask |= f
	j.header = h.Header
	j.height = height
	return nil
}
func (j *bitcoinColumnJoin) fields(ctx context.Context) (*bitcoinFieldSet, error) {
	if j.mask == 0 {
		return nil, errTableMissing
	}
	var b []byte
	for _, part := range j.data {
		if len(b)+len(part) > bitcoinFieldMaxBytes {
			return nil, errBitcoinFieldSize
		}
		b = append(b, part...)
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(j.height, j.height, j.mask), headers: []bitcoinHeaderRecord{{Header: j.header}}}
	if err := s.decodeColumns(ctx, b); err != nil {
		return nil, err
	}
	return s, nil
}
func (j *bitcoinColumnJoin) block(ctx context.Context, target blockTarget) (workbenchSourceBlock, error) {
	var none workbenchSourceBlock
	if j.height != target.Height || !j.mask.reconstructable() || !bytes.Equal(j.header[:], target.ExpectedHeader) {
		return none, errTableMissing
	}
	s, err := j.fields(ctx)
	if err != nil {
		return none, err
	}
	raw := append([]byte{}, j.header[:]...)
	raw = append(raw, encodeVarInt(uint64(len(s.transactions)))...)
	var w uint32
	for _, tx := range s.transactions {
		if err := ctx.Err(); err != nil {
			return none, err
		}
		var items uint64
		for i := range tx.InputCount {
			items += uint64(s.inputs[tx.InputStart+i].Items)
		}
		if j.mask.has("transactions.marker") || j.mask.has("transactions.flag") {
			if tx.Length != tx.Stripped && !j.mask.has("witnesses.data") {
				return none, errTableMissing
			}
			if (tx.Length != tx.Stripped) != (items != 0) {
				return none, errTableSegmentDamage
			}
		} else if items > 0 {
			tx.Length = 1
		}
		if uint64(w)+items > uint64(len(s.witnesses)) {
			return none, errTableSegmentDamage
		}
		raw = s.appendBitcoinTransaction(raw, tx, &w)
		if len(raw) > rawSegmentBlockBytes {
			return none, errTableSegmentDamage
		}
	}
	if int(w) != len(s.witnesses) {
		return none, errTableSegmentDamage
	}
	view, err := parseBlockAtTarget(target, raw, "Reconstructed Table fields", true)
	if err != nil {
		return none, err
	}
	if view.Hash != target.HashDisplay || !integrityVerified(view) || view.verifiedRawProof == nil {
		return none, errBitcoinSnapshot
	}
	view.Verification.P2PChecksum = false
	view.Verification.ConsensusValidated = target.ConsensusAuthority
	return workbenchSourceBlock{view: view, storage: "table-segment-fields"}, nil
}

type columnJoinSource struct {
	pin  tableStorePin
	head tableSegmentHead
}

// Inspect only the bounded manifest list until there are enough named
// fields. Never read an archive of amounts on each unrelated Explorer miss.
func (a *app) joinTableBlockLocked(ctx context.Context, sources []columnJoinSource, target blockTarget) (workbenchSourceBlock, error) {
	var all bitcoinFields
	var none workbenchSourceBlock
	for _, src := range sources {
		all |= src.head.Plan.Fields.wireFields()
	}
	if !all.reconstructable() {
		return none, errTableMissing
	}
	var j bitcoinColumnJoin
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return none, err
		}
		if src.head.Plan.Fields.wireFields()&^j.mask == 0 {
			continue
		}
		f, err := a.segmentAtLocked(ctx, src.pin, &src.head, target)
		if err != nil {
			return none, err
		}
		if err = j.add(f, target.Height); err != nil {
			return none, err
		}
	}
	return j.block(ctx, target)
}
