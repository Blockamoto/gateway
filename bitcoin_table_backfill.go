package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
)

// Preserve the original snapshot format. A backfill keeps that snapshot and
// replaces only the affected heights with verified supersets. Segments are
// never nested, so repeated backfills of one height cannot grow a log.
const bitcoinBackfillMagic = "GWBTCBF1"

func (s *bitcoinFieldSet) selected() bitcoinFields { return s.meta.Fields | s.additional }

func (s *bitcoinFieldSet) at(height int64) (*bitcoinFieldSet, int) {
	if part := s.segments[height]; part != nil {
		return part, 0
	}
	return s, int(height - s.meta.From)
}

func (s *bitcoinFieldSet) available(i int) bitcoinFields {
	if s.headers[i].Length == 0 && !(s.meta.Fields.columnar() && s.headers[i].TxCount > 0) {
		return 1
	} // header alone
	return s.meta.Fields
}

func (s *bitcoinFieldSet) encode() ([]byte, error) {
	base, err := s.encodeSegment()
	if err != nil || s.additional == 0 && len(s.segments) == 0 {
		return base, err
	}
	size := 20 + len(base) + sha256.Size
	for _, segment := range s.segments {
		size += 4 + segment.size()
		if size > bitcoinFieldMaxBytes {
			return nil, errBitcoinFieldSize
		}
	}
	if size > bitcoinFieldMaxBytes {
		return nil, errBitcoinFieldSize
	}
	buf := make([]byte, 0, size)
	buf = append(buf, bitcoinBackfillMagic...)
	put := func(number int) { buf = binary.LittleEndian.AppendUint32(buf, uint32(number)) }
	put(int(s.selected()))
	put(1 + len(s.segments))
	put(len(base))
	buf = append(buf, base...)
	for height := s.meta.From; height <= s.meta.To; height++ {
		if segment := s.segments[height]; segment != nil {
			data, err := segment.encodeSegment()
			if err != nil {
				return nil, err
			}
			put(len(data))
			buf = append(buf, data...)
		}
	}
	if len(buf)+sha256.Size != size {
		return nil, errBitcoinSnapshot
	}
	digest := sha256.Sum256(buf)
	return append(buf, digest[:]...), nil
}

func decodeBitcoinFields(ctx context.Context, raw []byte) (*bitcoinFieldSet, error) {
	if !bytes.HasPrefix(raw, []byte(bitcoinBackfillMagic)) {
		return decodeBitcoinSegment(ctx, raw)
	}
	if len(raw) < 20+sha256.Size || len(raw) > bitcoinFieldMaxBytes {
		return nil, errBitcoinSnapshot
	}
	body := raw[:len(raw)-sha256.Size]
	digest := sha256.Sum256(body)
	if !bytes.Equal(digest[:], raw[len(body):]) {
		return nil, errBitcoinSnapshot
	}
	fields := bitcoinFields(binary.LittleEndian.Uint32(body[8:]))
	if mask, err := parseBitcoinFields(fields.names()); err != nil || mask != fields {
		return nil, errBitcoinSnapshot
	}
	count := int(binary.LittleEndian.Uint32(body[12:]))
	if count < 1 || count > bitcoinFieldMaxBlocks+1 {
		return nil, errBitcoinSnapshot
	}
	body = body[16:]
	var base *bitcoinFieldSet
	last := int64(-1)
	for i := 0; i < count; i++ {
		if len(body) < 4 {
			return nil, errBitcoinSnapshot
		}
		n := int(binary.LittleEndian.Uint32(body))
		body = body[4:]
		if n <= 0 || n > len(body) {
			return nil, errBitcoinSnapshot
		}
		part, err := decodeBitcoinSegment(ctx, body[:n])
		if err != nil {
			return nil, err
		}
		body = body[n:]
		if part.meta.Fields&fields != part.meta.Fields {
			return nil, errBitcoinSnapshot
		}
		if i == 0 {
			base = part
			base.additional = fields &^ base.meta.Fields
			base.segments = make(map[int64]*bitcoinFieldSet, count-1)
			continue
		}
		h := part.meta.From
		if h <= last || h < base.meta.From || h > base.meta.To || h != part.meta.To || !base.compatible(int(h-base.meta.From), part) {
			return nil, fmt.Errorf("%w: conflicting backfill at height %d", errBitcoinSnapshot, h)
		}
		base.segments[h] = part
		last = h
	}
	if len(body) > 0 {
		return nil, errBitcoinSnapshot
	}
	return base, nil
}

// Check every field previously stored at this height. An identical block
// hash alone is insufficient if a prior field or locator has been damaged.
// Script and witness data are compared once per source, before tokenization.
func (s *bitcoinFieldSet) compatible(i int, newer *bitcoinFieldSet) bool {
	a, b := s.headers[i], newer.headers[0]
	old := s.available(i)
	if a.Header != b.Header || b.Length == 0 || old&newer.meta.Fields != old {
		return false
	}
	if a.Length == 0 {
		return true
	}
	if a.Length != b.Length || a.TxCount != b.TxCount {
		return false
	}
	if old.has("block") {
		if !bytes.Equal(s.blobs[a.BodyStart:a.BodyStart+a.Length], newer.blobs[b.BodyStart:b.BodyStart+b.Length]) {
			return false
		}
	}
	if !old.has("transactions") {
		return true
	}
	for j := uint32(0); j < a.TxCount; j++ {
		x, y := s.transactions[a.Start[0]+j], newer.transactions[j]
		x.Block, x.InputStart, x.OutputStart = 0, y.InputStart, y.OutputStart
		if x != y {
			return false
		}
	}
	end := s.cursor()
	if i+1 < len(s.headers) {
		end = s.headers[i+1].Start
	}
	for j := a.Start[1]; j < end[1]; j++ {
		x, y := s.inputs[j], newer.inputs[j-a.Start[1]]
		if old.has("script_sig") && !bytes.Equal(s.scriptBytes(x.Script), newer.scriptBytes(y.Script)) {
			return false
		}
		x.Tx -= a.Start[0]
		x.Script.Blob = y.Script.Blob
		if x != y {
			return false
		}
	}
	for j := a.Start[2]; j < end[2]; j++ {
		relative := j - a.Start[2]
		x, y := s.outputs[j], newer.outputs[relative]
		if old.has("value_sats") && s.amounts[j] != newer.amounts[relative] {
			return false
		}
		if old.has("script_pubkey") && !bytes.Equal(s.scriptBytes(x.Script), newer.scriptBytes(y.Script)) {
			return false
		}
		x.Tx -= a.Start[0]
		x.Script.Blob = y.Script.Blob
		if x != y {
			return false
		}
	}
	for j := a.Start[3]; j < end[3]; j++ {
		x, y := s.witnesses[j], newer.witnesses[j-a.Start[3]]
		if !bytes.Equal(s.scriptBytes(x.Item), newer.scriptBytes(y.Item)) {
			return false
		}
		x.Input -= a.Start[1]
		x.Item.Blob = y.Item.Blob
		if x != y {
			return false
		}
	}
	return true
}

func (a *app) backfillBitcoinFields(ctx context.Context, m bitcoinFieldMeta, path, previous string) (*bitcoinFieldSet, error) {
	if previous == "" {
		return nil, fmt.Errorf("save a range before adding fields")
	}
	old, err := a.previousBitcoinFields(ctx, path, previous)
	if err != nil {
		return nil, err
	}
	if old == nil {
		return nil, fmt.Errorf("the existing index cannot be verified. A full rebuild is required")
	}
	if m.From < old.meta.From || m.To > old.meta.To {
		return nil, fmt.Errorf("backfill must be within the existing saved range %d–%d", old.meta.From, old.meta.To)
	}
	// Copy only the height directory. Cached segment data stays immutable as
	// other tabs inspect or page the old revision until publication.
	result := *old
	result.additional |= m.Fields &^ old.meta.Fields
	result.segments = make(map[int64]*bitcoinFieldSet, len(old.segments))
	used := old.size() + 20 + sha256.Size
	for h, part := range old.segments {
		result.segments[h] = part
		used += part.size() + 4
	}
	for h := m.From; h <= m.To; h++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		prior, i := old.at(h)
		available := prior.available(i)
		if available&m.Fields == m.Fields {
			continue
		}
		fields := available | m.Fields
		part, err := a.collectBitcoinFields(ctx, newBitcoinFieldMeta(h, h, fields), old)
		if err != nil {
			return nil, err
		}
		if part.headers[0].Length == 0 {
			continue
		}
		if !prior.compatible(i, part) {
			return nil, fmt.Errorf("saved fields differ from verified Bitcoin data at height %d. The previous range was kept", h)
		}
		if replaced := result.segments[h]; replaced != nil {
			used -= replaced.size() + 4
		}
		used += part.size() + 4
		if used > bitcoinFieldMaxBytes {
			return nil, errBitcoinFieldSize
		}
		result.segments[h] = part
	}
	return &result, nil
}

// Search each immutable directory independently. Discard superseded rows
// before merging hits so a backfilled transaction never appears twice.
type bitcoinHit struct {
	set    *bitcoinFieldSet
	row    uint32
	height int64
}

func (s *bitcoinFieldSet) hits(id [32]byte, vout *uint32) []bitcoinHit {
	var hits []bitcoinHit
	add := func(p *bitcoinFieldSet) {
		var ordinals []uint32
		if vout == nil {
			ordinals = p.matchingTransactions(id)
		} else {
			ordinals = p.matchingInputs(id, *vout)
		}
		for _, idx := range ordinals {
			tx := idx
			if vout != nil {
				tx = p.inputs[idx].Tx
			}
			t := p.transactions[tx]
			if vout != nil && t.Index == 0 {
				continue
			}
			h := p.meta.From + int64(t.Block)
			if p == s && s.segments[h] != nil {
				continue
			}
			hits = append(hits, bitcoinHit{p, idx, h})
		}
	}
	add(s)
	for _, segment := range s.segments {
		add(segment)
	}
	slices.SortStableFunc(hits, func(a, b bitcoinHit) int { return int(a.height - b.height) })
	return hits
}
