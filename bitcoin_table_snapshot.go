package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

// Fixed-width records followed by variable bytes and lookup directories.
// The versioned schema fixes the order and width of all vectors. Prefixes
// count bytes, so a bad count cannot amplify a file into a larger allocation.
func (s *bitcoinFieldSet) encodeSegment() ([]byte, error) {
	if s.meta.Fields.columnar() {
		return s.encodeColumns()
	}
	size := s.size()
	if size > bitcoinFieldMaxBytes {
		return nil, errBitcoinFieldSize
	}
	buf, err := binary.Append(make([]byte, 0, size), binary.LittleEndian, s.meta)
	if err != nil {
		return nil, err
	}
	for _, v := range s.vectors() {
		data := reflect.ValueOf(v).Elem().Interface()
		buf = binary.LittleEndian.AppendUint32(buf, uint32(binary.Size(data)))
		buf, err = binary.Append(buf, binary.LittleEndian, data)
		if err != nil {
			return nil, err
		}
	}
	if len(buf)+sha256.Size != size {
		return nil, fmt.Errorf("incorrect Bitcoin field directory extent")
	}
	sum := sha256.Sum256(buf)
	return append(buf, sum[:]...), nil
}

var (
	errBitcoinSnapshot = errors.New("damaged or incomplete Bitcoin field index")
	errBitcoinVersion  = errors.New("saved Bitcoin fields use a different schema, verifier or network")
)

func decodeBitcoinSegment(ctx context.Context, raw []byte) (*bitcoinFieldSet, error) {
	s := new(bitcoinFieldSet)
	if len(raw) > bitcoinFieldMaxBytes || len(raw) < binary.Size(s.meta)+sha256.Size {
		return nil, errBitcoinSnapshot
	}
	body := raw[:len(raw)-sha256.Size]
	digest := sha256.Sum256(body)
	if !bytes.Equal(digest[:], raw[len(body):]) {
		return nil, fmt.Errorf("%w: checksum mismatch", errBitcoinSnapshot)
	}
	n, err := binary.Decode(body, binary.LittleEndian, &s.meta)
	if err != nil {
		return nil, errBitcoinSnapshot
	}
	m := s.meta
	if m != newBitcoinFieldMeta(m.From, m.To, m.Fields) {
		return nil, errBitcoinVersion
	}
	fields, err := parseBitcoinFields(m.Fields.names())
	if err != nil || fields != m.Fields || fields.columnar() || !bitcoinFieldBounds(m.From, m.To) {
		return nil, errBitcoinSnapshot
	}
	body = body[n:]
	for _, v := range s.vectors() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(body) < 4 {
			return nil, errBitcoinSnapshot
		}
		length := int(binary.LittleEndian.Uint32(body))
		body = body[4:]
		dest := reflect.ValueOf(v).Elem()
		width := binary.Size(reflect.Zero(dest.Type().Elem()).Interface())
		if length < 0 || length > len(body) || width <= 0 || length%width != 0 {
			return nil, errBitcoinSnapshot
		}
		if length > 0 {
			dest.Set(reflect.MakeSlice(dest.Type(), length/width, length/width))
			if _, err := binary.Decode(body[:length], binary.LittleEndian, dest.Interface()); err != nil {
				return nil, errBitcoinSnapshot
			}
		}
		body = body[length:]
	}
	if len(body) != 0 || len(s.headers) != int(m.To-m.From+1) || s.size() != len(raw) {
		return nil, errBitcoinSnapshot
	}
	if err := s.checkRecords(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func bitcoinFieldBounds(from, to int64) bool {
	return from >= 0 && to >= from && to <= 2147483647 && to-from < bitcoinFieldMaxBlocks
}

func validBitcoinOrder(order []uint32, total int, less func(uint32, uint32) bool) bool {
	if len(order) != total {
		return false
	}
	for i, v := range order {
		if int(v) >= total || i > 0 && !less(order[i-1], v) {
			return false
		}
	}
	return true
}

// Re-open with no access to either the original body store or peers. For a
// retained body run the original Bitcoin parser and compare extracted values.
// For a projection verify coordinates and the ordered TXID commitment. Local
// checksums protect omitted source fields from accidental corruption, not
// against a party deliberately forging the user's own snapshot.
func (s *bitcoinFieldSet) checkRecords(ctx context.Context) error {
	f := s.meta.Fields
	if !validBitcoinOrder(s.txOrder, len(s.transactions), s.txLess) || !validBitcoinOrder(s.inputOrder, len(s.inputs), s.inputLess) {
		return fmt.Errorf("%w: inconsistent reverse lookup directory", errBitcoinSnapshot)
	}
	if f.has("value_sats") && len(s.amounts) != len(s.outputs) || !f.has("value_sats") && len(s.amounts) != 0 {
		return errBitcoinSnapshot
	}
	if f.has("block") {
		// Reconstruct the projection once on a cold read, including witness and
		// script positions. Never publish reconstructed rows in place of saved ones.
		check := bitcoinFieldSet{meta: s.meta}
		for i, h := range s.headers {
			if err := ctx.Err(); err != nil {
				return err
			}
			check.headers = append(check.headers, bitcoinHeaderRecord{Header: h.Header, Start: check.cursor()})
			if h.Length == 0 {
				continue
			}
			if h.Length > maxMessageSize || uint64(h.BodyStart)+uint64(h.Length) > uint64(len(s.blobs)) {
				return errBitcoinSnapshot
			}
			body := s.blobs[h.BodyStart : h.BodyStart+h.Length]
			digest := hash256(h.Header[:])
			b, err := parseBlockDetailed(s.meta.From+int64(i), reverseHex(digest[:]), h.Header[:], body, "Table raw block", false)
			if err != nil || check.addBody(ctx, &b) != nil {
				return fmt.Errorf("%w: invalid saved raw block at height %d", errBitcoinSnapshot, s.meta.From+int64(i))
			}
		}
		if !slices.Equal(check.headers, s.headers) || !slices.Equal(check.transactions, s.transactions) || !slices.Equal(check.inputs, s.inputs) ||
			!slices.Equal(check.outputs, s.outputs) || !slices.Equal(check.amounts, s.amounts) || !slices.Equal(check.witnesses, s.witnesses) ||
			!slices.Equal(check.operations, s.operations) || !bytes.Equal(check.blobs, s.blobs) {
			return fmt.Errorf("%w: saved fields differ from raw blocks", errBitcoinSnapshot)
		}
		return nil
	}
	return s.checkProjection(ctx)
}

func (s *bitcoinFieldSet) checkProjection(ctx context.Context) error {
	f := s.meta.Fields
	var pos [5]uint32
	var blob uint32
	script := func(scr bitcoinScriptRecord, source, ordinal, offset, length uint32, keep bool) bool {
		if scr.Offset < offset || scr.Size > length || uint64(scr.Offset)+uint64(scr.Size) > uint64(offset)+uint64(length) {
			return false
		}
		if !keep {
			return scr.Blob == 0
		}
		if scr.Blob != blob || uint64(blob)+uint64(scr.Size) > uint64(len(s.blobs)) {
			return false
		}
		raw := s.blobs[blob : blob+scr.Size]
		blob += scr.Size
		if f.has("operations") {
			for at, k := 0, uint32(0); at < len(raw); k++ {
				n := pos[4] * 3
				if int(n)+3 > len(s.operations) || s.operations[n] != (ordinal<<2|source) || s.operations[n+1] != k || s.operations[n+2] != uint32(at) {
					return false
				}
				pos[4]++
				t := recipeStreamScriptHeader(raw, at)
				if !t.valid {
					break
				}
				at = t.end
			}
		}
		return true
	}
	for i, h := range s.headers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if h.Start != pos || h.BodyStart != 0 {
			return errBitcoinSnapshot
		}
		if h.Length == 0 {
			if h.TxCount != 0 {
				return errBitcoinSnapshot
			}
			continue
		}
		if !f.has("transactions") || h.Length < 81 || h.Length > maxMessageSize || h.TxCount == 0 || uint64(pos[0])+uint64(h.TxCount) > uint64(len(s.transactions)) {
			return errBitcoinSnapshot
		}
		hashes := make([][32]byte, h.TxCount)
		next := 80 + bitcoinPrefixLength(h.TxCount)
		for j := range hashes {
			t := s.transactions[pos[0]]
			if int(t.Block) != i || int(t.Index) != j || t.InputStart != pos[1] || t.OutputStart != pos[2] || t.Offset != next || next > h.Length || t.Length > h.Length-next ||
				t.Stripped > t.Length || t.Stripped < 10 || t.InputCount == 0 || t.OutputCount == 0 || t.InputCount > 100000 || t.OutputCount > 100000 {
				return errBitcoinSnapshot
			}
			hashes[j] = t.TxID
			next += t.Length
			wire := t.Offset + 4 + bitcoinPrefixLength(t.InputCount)
			if t.Stripped < t.Length {
				wire += 2
			}
			if f.has("inputs") {
				// Even if witness bytes were not selected, the counts must fit
				// in this transaction. Exclude marker and flag, then charge each
				// count prefix and at least one length byte per item across inputs.
				witnessBudget := int64(t.Length) - int64(t.Stripped) - 2
				for k := uint32(0); k < t.InputCount; k++ {
					if int(pos[1]) >= len(s.inputs) {
						return errBitcoinSnapshot
					}
					in := s.inputs[pos[1]]
					if in.Tx != pos[0] || in.Index != k || in.Offset != wire || uint64(in.Offset)+uint64(in.Length) > uint64(next) ||
						in.Script.Offset != in.Offset+36+bitcoinPrefixLength(in.Script.Size) || in.Length != 40+bitcoinPrefixLength(in.Script.Size)+in.Script.Size ||
						(in.Prev == [32]byte{} && in.Vout == 0xffffffff) != (j == 0) || t.Stripped == t.Length && in.Items != 0 ||
						!script(in.Script, bitcoinOpInput, pos[1], in.Offset, in.Length, f.has("script_sig")) {
						return errBitcoinSnapshot
					}
					if t.Stripped < t.Length {
						witnessBudget -= int64(bitcoinPrefixLength(in.Items)) + int64(in.Items)
						if witnessBudget < 0 {
							return errBitcoinSnapshot
						}
					}
					wire += in.Length
					pos[1]++
				}
			}
			wire += bitcoinPrefixLength(t.OutputCount)
			var total uint64
			if f.has("outputs") {
				for k := uint32(0); k < t.OutputCount; k++ {
					if int(pos[2]) >= len(s.outputs) {
						return errBitcoinSnapshot
					}
					out := s.outputs[pos[2]]
					if out.Tx != pos[0] || out.Index != k || out.Eligible > 1 || out.Offset < t.Offset || uint64(out.Offset)+uint64(out.Length) > uint64(next) ||
						(f.has("inputs") || k > 0) && out.Offset != wire || out.Script.Offset != out.Offset+8+bitcoinPrefixLength(out.Script.Size) || out.Length != 8+bitcoinPrefixLength(out.Script.Size)+out.Script.Size ||
						!script(out.Script, bitcoinOpOutput, pos[2], out.Offset, out.Length, f.has("script_pubkey")) {
						return errBitcoinSnapshot
					}
					if f.has("script_pubkey") && (out.Eligible == 1) != bitcoinOutputEligible(s.meta.From+int64(i), s.scriptBytes(out.Script)) {
						return errBitcoinSnapshot
					}
					if f.has("value_sats") {
						value := s.amounts[pos[2]]
						if value > 2100000000000000-total {
							return errBitcoinSnapshot
						}
						total += value
					}
					wire = out.Offset + out.Length
					pos[2]++
				}
				end := wire + 4
				if t.Stripped < t.Length {
					end -= 2
				}
				if end != t.Offset+t.Stripped {
					return errBitcoinSnapshot
				}
			}
			if f.has("script_pubkey") && f.has("value_sats") && f.has("script_sig") && !s.matchesTransactionID(t) {
				return fmt.Errorf("%w: transaction bytes do not produce the saved TXID", errBitcoinSnapshot)
			}
			if f.has("witnesses") {
				wire = t.Offset + t.Stripped - 4
				if t.Stripped < t.Length {
					wire += 2
				}
				for k := t.InputStart; k < pos[1]; k++ {
					if t.Stripped < t.Length {
						wire += bitcoinPrefixLength(s.inputs[k].Items)
					}
					for w := uint32(0); w < s.inputs[k].Items; w++ {
						if int(pos[3]) >= len(s.witnesses) {
							return errBitcoinSnapshot
						}
						item := s.witnesses[pos[3]]
						if item.Input != k || item.Index != w || item.Candidate > 1 || item.Offset != wire || item.Offset >= next || item.Item.Offset != item.Offset+bitcoinPrefixLength(item.Item.Size) ||
							!script(item.Item, bitcoinOpWitness, pos[3], item.Offset, next-item.Offset, true) {
							return errBitcoinSnapshot
						}
						wire = item.Item.Offset + item.Item.Size
						pos[3]++
					}
				}
				if wire+4 != next {
					return errBitcoinSnapshot
				}
			}
			pos[0]++
		}
		root := merkleRoot(hashes)
		if next != h.Length || !bytes.Equal(root[:], h.Header[36:68]) || merkleMutated(hashes) {
			return fmt.Errorf("%w: transaction commitment at height %d", errBitcoinSnapshot, s.meta.From+int64(i))
		}
	}
	if pos != s.cursor() || int(blob) != len(s.blobs) || len(s.operations)%3 != 0 {
		return errBitcoinSnapshot
	}
	return nil
}

func bitcoinPrefixLength(n uint32) uint32 {
	if n < 253 {
		return 1
	}
	if n < 65536 {
		return 3
	}
	return 5
}

// When a projection has all the non-witness fields, independently reconstruct
// the base transaction. Its TXID binds every prevout, script and amount to the
// Merkle root, even without retaining the full body.
func (s *bitcoinFieldSet) matchesTransactionID(t bitcoinTxRecord) bool {
	b := s.appendBitcoinTransaction(make([]byte, 0, t.Stripped), t, nil)
	return uint32(len(b)) == t.Stripped && hash256(b) == t.TxID
}

// A nil witness position emits the base transaction for TXID verification.
// Native Table reconstruction passes a position only with a complete vector.
func (s *bitcoinFieldSet) appendBitcoinTransaction(b []byte, t bitcoinTxRecord, witness *uint32) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(t.Version))
	segwit := witness != nil && t.Length != t.Stripped
	if segwit {
		b = append(b, 0, 1)
	}
	b = append(b, encodeVarInt(uint64(t.InputCount))...)
	for i := t.InputStart; i < t.InputStart+t.InputCount; i++ {
		in := &s.inputs[i]
		b = append(b, in.Prev[:]...)
		b = binary.LittleEndian.AppendUint32(b, in.Vout)
		b = append(b, encodeVarInt(uint64(in.Script.Size))...)
		b = append(b, s.scriptBytes(in.Script)...)
		b = binary.LittleEndian.AppendUint32(b, in.Sequence)
	}
	b = append(b, encodeVarInt(uint64(t.OutputCount))...)
	for i := t.OutputStart; i < t.OutputStart+t.OutputCount; i++ {
		out := &s.outputs[i]
		b = binary.LittleEndian.AppendUint64(b, s.amounts[i])
		b = append(b, encodeVarInt(uint64(out.Script.Size))...)
		b = append(b, s.scriptBytes(out.Script)...)
	}
	if segwit {
		for i := t.InputStart; i < t.InputStart+t.InputCount; i++ {
			in := &s.inputs[i]
			b = append(b, encodeVarInt(uint64(in.Items))...)
			for j := uint32(0); j < in.Items; j++ {
				item := s.witnesses[*witness].Item
				b = append(b, encodeVarInt(uint64(item.Size))...)
				b = append(b, s.scriptBytes(item)...)
				*witness++
			}
		}
	}
	return binary.LittleEndian.AppendUint32(b, t.Locktime)
}
