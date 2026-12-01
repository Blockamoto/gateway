package main

import (
	"bytes"
	"crypto/rc4"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"unicode/utf8"

	"./internal/brotli"
)

// Encoding primitives expose syntax and bytes. Protocol schemas, compression
// ratios, duplicate-key rules and accepted CBOR types belong in recipe steps.
func (m *recipeOrderedMachine) encodingWork(size int) error {
	units := (size + 1023) / 1024
	if units > m.workLimit()-m.work {
		return errRecipeStateBudget
	}
	if err := m.chargeHostWork(units); err != nil {
		return err
	}
	m.work += units
	return m.tick(0)
}

// Keep each uncharged decoder read small, then charge produced bytes before
// io.ReadAll can retain them or request the next chunk.
type recipeEncodingWorkReader struct {
	machine *recipeOrderedMachine
	source  io.Reader
}

func (r recipeEncodingWorkReader) Read(p []byte) (int, error) {
	if err := r.machine.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) > 64<<10 {
		p = p[:64<<10]
	}
	n, err := r.source.Read(p)
	if workErr := r.machine.encodingWork(n); workErr != nil {
		return 0, workErr
	}
	return n, err
}

func recipeCBORItemValue() recipeOrderedValue {
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"state": rovText("invalid"), "kind": rovText(""), "uint": rovUint(0),
		"bytes": rovBytes(nil), "text": rovText(""), "bool": rovBool(false),
		"indefinite": rovBool(false), "raw": rovBytes(nil), "rest": rovBytes(nil),
		"items": {Kind: "list", List: []recipeOrderedValue{}},
		"pairs": {Kind: "list", List: []recipeOrderedValue{}}, "tag": rovBytes(nil),
		"float_bits": rovUint(0), "float_width": rovUint(0), "simple": rovUint(0),
	}}
}

func (m *recipeOrderedMachine) encodingCall(name string, args []recipeOrderedValue) (recipeOrderedValue, bool, error) {
	fail := func() (recipeOrderedValue, bool, error) {
		return recipeOrderedValue{}, true, fmt.Errorf("invalid %s arguments", name)
	}
	if len(args) != 2 || args[0].Kind != "bytes" {
		return fail()
	}
	data := args[0].Bytes
	switch name {
	case "bytes_arc4":
		if args[1].Kind != "bytes" {
			return fail()
		}
		value, err := m.decodeARC4(data, args[1].Bytes)
		return value, true, err
	case "json_item":
		if args[1].Kind != "bool" {
			return fail()
		}
		value, err := m.decodeJSONItem(data, args[1].Bool)
		return value, true, err
	case "leb128_u128":
		if args[1].Kind != "uint" {
			return fail()
		}
		value, err := m.decodeLEB128U128(data, args[1].Uint)
		return value, true, err
	}
	if name == "cbor_item" {
		if args[1].Kind != "bool" {
			return fail()
		}
		if len(data) > recipeCBORMaxBytes {
			return recipeOrderedValue{}, true, errRecipeCBORBudget
		}
		if err := m.encodingWork(len(data)); err != nil {
			return recipeOrderedValue{}, true, err
		}
		// Each child is returned as its original encoded bytes. This keeps the
		// descriptor shallow while preserving map order, duplicate keys, tags,
		// float bits, indefinite encodings and the full negative-integer range.
		d := recipeCBORDecoder{data: append([]byte(nil), data...), visit: func() error { return m.tick(0) }}
		value, err := d.item(0)
		if m.ctx.Err() != nil {
			return recipeOrderedValue{}, true, m.ctx.Err()
		}
		if errors.Is(err, errRecipeCBORBudget) || errors.Is(err, errRecipeStateBudget) {
			return recipeOrderedValue{}, true, err
		}
		result := recipeCBORItemValue()
		if err != nil || !args[1].Bool && d.pos != len(d.data) {
			return result, true, m.protocolValueCheck(result)
		}
		o := result.Object
		o["state"] = rovText("value")
		o["kind"] = rovText([]string{"unsigned", "negative", "bytes", "text", "array", "map", "tag", "bool", "null", "undefined", "float", "simple"}[value.Kind])
		o["uint"], o["bytes"], o["text"], o["bool"] = rovUint(value.Uint), rovBytes(value.Bytes), rovText(value.Text), rovBool(value.Bool)
		o["indefinite"], o["raw"], o["rest"] = rovBool(value.Indefinite), rovBytes(value.Raw), rovBytes(d.data[d.pos:])
		o["float_bits"], o["float_width"], o["simple"] = rovUint(value.FloatBits), rovUint(uint64(value.FloatWidth)), rovUint(uint64(value.Simple))
		if value.Tag != nil {
			o["tag"] = rovBytes(value.Tag.Raw)
		}
		items, pairs := o["items"], o["pairs"]
		for _, item := range value.Array {
			if err := m.encodingWork(len(item.Raw)); err != nil {
				return recipeOrderedValue{}, true, err
			}
			items.List = append(items.List, rovBytes(item.Raw))
		}
		for _, pair := range value.Map {
			if err := m.encodingWork(len(pair.Key.Raw) + len(pair.Value.Raw)); err != nil {
				return recipeOrderedValue{}, true, err
			}
			pairs.List = append(pairs.List, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"key": rovBytes(pair.Key.Raw), "value": rovBytes(pair.Value.Raw)}})
		}
		o["items"], o["pairs"] = items, pairs
		return result, true, m.protocolValueCheck(result)
	}
	if name != "bytes_brotli" || args[1].Kind != "uint" {
		return fail()
	}
	limit := args[1].Uint
	if len(data) > recipeMaxDecodedBytes || limit > recipeMaxDecodedBytes {
		return recipeOrderedValue{}, true, errRecipeStateBudget
	}
	if err := m.encodingWork(len(data)); err != nil {
		return recipeOrderedValue{}, true, err
	}
	select {
	case recipeBrotliSlots <- struct{}{}:
	case <-m.ctx.Done():
		return recipeOrderedValue{}, true, m.ctx.Err()
	}
	defer func() { <-recipeBrotliSlots }()
	reader := brotli.NewReaderWithOptions(recipeContextReader{ctx: m.ctx, source: bytes.NewReader(data)}, brotli.ReaderOptions{EagerOutput: true})
	decoded, decodeErr := io.ReadAll(io.LimitReader(recipeEncodingWorkReader{machine: m, source: reader}, int64(limit)+1))
	closeErr := reader.Close()
	if m.ctx.Err() != nil {
		return recipeOrderedValue{}, true, m.ctx.Err()
	}
	if errors.Is(decodeErr, errRecipeStateBudget) {
		return recipeOrderedValue{}, true, decodeErr
	}
	state := "value"
	if uint64(len(decoded)) > limit {
		state = "limit"
	} else if decodeErr != nil || closeErr != nil {
		state = "invalid"
	}
	if state != "value" {
		decoded = nil
	}
	result := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"state": rovText(state), "bytes": rovBytes(decoded)}}
	return result, true, m.protocolValueCheck(result)
}

// Historical ARC4 starts a fresh key stream at offset zero for each call.
// Callers own key derivation and protocol validation; this is not authenticated
// encryption and does not establish that the resulting bytes are meaningful.
func (m *recipeOrderedMachine) decodeARC4(data, key []byte) (recipeOrderedValue, error) {
	if len(data) > recipeMaxDecodedBytes {
		return recipeOrderedValue{}, errRecipeStateBudget
	}
	result := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"state": rovText("invalid"), "bytes": rovBytes(nil)}}
	if len(key) < 1 || len(key) > 256 {
		return result, m.protocolValueCheck(result)
	}
	if err := m.encodingWork(len(key)); err != nil {
		return recipeOrderedValue{}, err
	}
	if m.remainingValueBytes != nil && len(data)+1024 > *m.remainingValueBytes {
		return recipeOrderedValue{}, errRecipeStateBudget
	}
	cipher, err := rc4.NewCipher(key)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	decoded := make([]byte, len(data))
	for at := 0; at < len(data); {
		end := at + 64<<10
		if end > len(data) {
			end = len(data)
		}
		if err := m.encodingWork(end - at); err != nil {
			return recipeOrderedValue{}, err
		}
		cipher.XORKeyStream(decoded[at:end], data[at:end])
		at = end
	}
	result.Object["state"] = rovText("value")
	result.Object["bytes"] = recipeOrderedValue{Kind: "bytes", Bytes: decoded}
	return result, m.protocolValueCheck(result)
}

// One unsigned varint, using ord's u128 decoder boundary: at most 19 bytes,
// only two payload bits in the nineteenth byte, and no minimality requirement.
// Wide values remain two ordinary uint64 limbs and exact decimal text.
func (m *recipeOrderedMachine) decodeLEB128U128(data []byte, offset uint64) (recipeOrderedValue, error) {
	if len(data) > recipeMaxDecodedBytes {
		return recipeOrderedValue{}, errRecipeStateBudget
	}
	result := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"state": rovText("invalid"), "reason": rovText("unterminated"),
		"lo": rovUint(0), "hi": rovUint(0), "decimal": rovText(""),
		"consumed": rovUint(0), "next": rovUint(offset),
	}}
	if offset > uint64(len(data)) {
		result.Object["reason"] = rovText("out_of_range")
		return result, m.protocolValueCheck(result)
	}
	var lo, hi uint64
	for index, value := range data[int(offset):] {
		if err := m.tick(0); err != nil {
			return recipeOrderedValue{}, err
		}
		if index > 18 {
			result.Object["reason"] = rovText("overlong")
			break
		}
		payload := uint64(value & 0x7f)
		if index == 18 && payload&0x7c != 0 {
			result.Object["reason"] = rovText("overflow")
			break
		}
		shift := uint(index * 7)
		if shift < 64 {
			lo |= payload << shift
			if shift > 57 {
				hi |= payload >> (64 - shift)
			}
		} else {
			hi |= payload << (shift - 64)
		}
		if value&0x80 == 0 {
			var bigEndian [16]byte
			binary.BigEndian.PutUint64(bigEndian[:8], hi)
			binary.BigEndian.PutUint64(bigEndian[8:], lo)
			result.Object["state"], result.Object["reason"] = rovText("value"), rovText("")
			result.Object["lo"], result.Object["hi"] = rovUint(lo), rovUint(hi)
			result.Object["decimal"] = rovText(new(big.Int).SetBytes(bigEndian[:]).String())
			result.Object["consumed"], result.Object["next"] = rovUint(uint64(index+1)), rovUint(offset+uint64(index+1))
			break
		}
	}
	return result, m.protocolValueCheck(result)
}

const (
	recipeJSONItemMaxBytes = 4_000_000
	recipeJSONItemMaxNodes = 100_000
	recipeJSONItemMaxDepth = 128
)

func recipeJSONItemValue() recipeOrderedValue {
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"state": rovText("invalid"), "kind": rovText(""), "text": rovText(""),
		"number": rovText(""), "bool": rovBool(false), "raw": rovBytes(nil), "rest": rovBytes(nil),
		"items": {Kind: "list", List: []recipeOrderedValue{}},
		"pairs": {Kind: "list", List: []recipeOrderedValue{}},
	}}
}

// Validate the whole selected value, but retain only its immediate children.
// Duplicate object names and their order survive; number tokens never pass
// through float64. A recipe decides its duplicate-name and numeric policy.
type recipeJSONItemDecoder struct {
	machine        *recipeOrderedMachine
	data           []byte
	pos            int
	nodes          int
	remainingBytes int
	result         recipeOrderedValue
}

func (d *recipeJSONItemDecoder) advance() error {
	d.pos++
	if d.pos%1024 == 0 {
		return d.machine.encodingWork(1024)
	}
	return nil
}

func (d *recipeJSONItemDecoder) space() error {
	for d.pos < len(d.data) {
		switch d.data[d.pos] {
		case ' ', '\t', '\r', '\n':
			if err := d.advance(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

func (d *recipeJSONItemDecoder) consume(want byte) error {
	if d.pos >= len(d.data) || d.data[d.pos] != want {
		return fmt.Errorf("invalid JSON at byte %d", d.pos)
	}
	return d.advance()
}

func (d *recipeJSONItemDecoder) hexRune() (uint16, error) {
	var value uint16
	for count := 0; count < 4; count++ {
		if d.pos >= len(d.data) {
			return 0, fmt.Errorf("truncated JSON Unicode escape")
		}
		c := d.data[d.pos]
		var digit byte
		switch {
		case c >= '0' && c <= '9':
			digit = c - '0'
		case c >= 'a' && c <= 'f':
			digit = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			digit = c - 'A' + 10
		default:
			return 0, fmt.Errorf("invalid JSON Unicode escape")
		}
		value = value<<4 | uint16(digit)
		if err := d.advance(); err != nil {
			return 0, err
		}
	}
	return value, nil
}

func (d *recipeJSONItemDecoder) string(decode bool) (string, error) {
	start := d.pos
	if err := d.consume('"'); err != nil {
		return "", err
	}
	for d.pos < len(d.data) {
		c := d.data[d.pos]
		if err := d.advance(); err != nil {
			return "", err
		}
		if c == '"' {
			raw := d.data[start:d.pos]
			if !utf8.Valid(raw) {
				return "", fmt.Errorf("invalid JSON UTF-8")
			}
			var text string
			if decode {
				if err := recipeResumeSpendBudget(&d.remainingBytes, len(raw)); err != nil {
					return "", err
				}
				if err := json.Unmarshal(raw, &text); err != nil {
					return "", err
				}
			}
			return text, nil
		}
		if c < 0x20 {
			return "", fmt.Errorf("JSON string contains a control byte")
		}
		if c != '\\' {
			continue
		}
		if d.pos >= len(d.data) {
			return "", fmt.Errorf("truncated JSON escape")
		}
		escaped := d.data[d.pos]
		if err := d.advance(); err != nil {
			return "", err
		}
		switch escaped {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		case 'u':
			value, err := d.hexRune()
			if err != nil {
				return "", err
			}
			if value >= 0xd800 && value <= 0xdbff {
				if err = d.consume('\\'); err != nil {
					return "", err
				}
				if err = d.consume('u'); err != nil {
					return "", err
				}
				low, err := d.hexRune()
				if err != nil || low < 0xdc00 || low > 0xdfff {
					if err != nil {
						return "", err
					}
					return "", fmt.Errorf("unpaired JSON surrogate")
				}
			} else if value >= 0xdc00 && value <= 0xdfff {
				return "", fmt.Errorf("unpaired JSON surrogate")
			}
		default:
			return "", fmt.Errorf("invalid JSON escape")
		}
	}
	return "", fmt.Errorf("unterminated JSON string")
}

func (d *recipeJSONItemDecoder) digits() (int, error) {
	start := d.pos
	for d.pos < len(d.data) && d.data[d.pos] >= '0' && d.data[d.pos] <= '9' {
		if err := d.advance(); err != nil {
			return 0, err
		}
	}
	return d.pos - start, nil
}

func (d *recipeJSONItemDecoder) number() error {
	if d.pos < len(d.data) && d.data[d.pos] == '-' {
		if err := d.advance(); err != nil {
			return err
		}
	}
	if d.pos >= len(d.data) {
		return fmt.Errorf("truncated JSON number")
	}
	if d.data[d.pos] == '0' {
		if err := d.advance(); err != nil {
			return err
		}
	} else if d.data[d.pos] >= '1' && d.data[d.pos] <= '9' {
		if _, err := d.digits(); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("invalid JSON number")
	}
	if d.pos < len(d.data) && d.data[d.pos] == '.' {
		if err := d.advance(); err != nil {
			return err
		}
		count, err := d.digits()
		if err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("invalid JSON fraction")
		}
	}
	if d.pos < len(d.data) && (d.data[d.pos] == 'e' || d.data[d.pos] == 'E') {
		if err := d.advance(); err != nil {
			return err
		}
		if d.pos < len(d.data) && (d.data[d.pos] == '+' || d.data[d.pos] == '-') {
			if err := d.advance(); err != nil {
				return err
			}
		}
		count, err := d.digits()
		if err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("invalid JSON exponent")
		}
	}
	return nil
}

func (d *recipeJSONItemDecoder) item(depth int) error {
	if depth > recipeJSONItemMaxDepth || d.nodes >= recipeJSONItemMaxNodes {
		return errRecipeStateBudget
	}
	d.nodes++
	if err := d.machine.tick(0); err != nil {
		return err
	}
	if err := d.space(); err != nil {
		return err
	}
	if d.pos >= len(d.data) {
		return fmt.Errorf("missing JSON item")
	}
	start, c := d.pos, d.data[d.pos]
	kind := "number"
	switch c {
	case '{', '[':
		kind, end := "object", byte('}')
		if c == '[' {
			kind, end = "array", ']'
		}
		if depth == 0 {
			d.result.Object["kind"] = rovText(kind)
		}
		if err := d.advance(); err != nil {
			return err
		}
		if err := d.space(); err != nil {
			return err
		}
		if d.pos < len(d.data) && d.data[d.pos] == end {
			return d.advance()
		}
		for {
			keyStart := d.pos
			var key string
			var keyEnd int
			if c == '{' {
				var err error
				key, err = d.string(depth == 0)
				if err != nil {
					return err
				}
				keyEnd = d.pos
				if err = d.space(); err != nil {
					return err
				}
				if err = d.consume(':'); err != nil {
					return err
				}
			}
			if err := d.space(); err != nil {
				return err
			}
			childStart := d.pos
			if err := d.item(depth + 1); err != nil {
				return err
			}
			if depth == 0 {
				copyBytes := d.pos - childStart
				descriptorBytes := 160
				if c == '{' {
					copyBytes += keyEnd - keyStart + len(key)
					descriptorBytes = 640
				}
				if err := recipeResumeSpendBudget(&d.remainingBytes, copyBytes+descriptorBytes); err != nil {
					return err
				}
				if err := d.machine.encodingWork(copyBytes); err != nil {
					return err
				}
				if c == '[' {
					items := d.result.Object["items"]
					items.List = append(items.List, rovBytes(d.data[childStart:d.pos]))
					d.result.Object["items"] = items
				} else {
					pairs := d.result.Object["pairs"]
					pair := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText(key), "key_raw": rovBytes(d.data[keyStart:keyEnd]), "value": rovBytes(d.data[childStart:d.pos])}}
					pairs.List = append(pairs.List, pair)
					d.result.Object["pairs"] = pairs
				}
			}
			if err := d.space(); err != nil {
				return err
			}
			if d.pos < len(d.data) && d.data[d.pos] == end {
				return d.advance()
			}
			if err := d.consume(','); err != nil {
				return err
			}
			if err := d.space(); err != nil {
				return err
			}
		}
	case '"':
		kind = "string"
		text, err := d.string(depth == 0)
		if err != nil {
			return err
		}
		if depth == 0 {
			d.result.Object["text"] = rovText(text)
		}
	case 't', 'f', 'n':
		literal := "null"
		kind = "null"
		if c == 't' {
			literal, kind = "true", "bool"
		} else if c == 'f' {
			literal, kind = "false", "bool"
		}
		for i := range literal {
			if err := d.consume(literal[i]); err != nil {
				return err
			}
		}
		if depth == 0 {
			d.result.Object["bool"] = rovBool(c == 't')
		}
	default:
		if err := d.number(); err != nil {
			return err
		}
		if depth == 0 {
			if err := recipeResumeSpendBudget(&d.remainingBytes, d.pos-start); err != nil {
				return err
			}
			d.result.Object["number"] = rovText(string(d.data[start:d.pos]))
		}
	}
	if depth == 0 {
		d.result.Object["kind"] = rovText(kind)
	}
	return nil
}

func (m *recipeOrderedMachine) decodeJSONItem(data []byte, allowTrailing bool) (recipeOrderedValue, error) {
	if len(data) > recipeJSONItemMaxBytes {
		return recipeOrderedValue{}, errRecipeStateBudget
	}
	if err := m.encodingWork(len(data)); err != nil {
		return recipeOrderedValue{}, err
	}
	remaining := recipeMaxDecodedBytes
	if m.remainingValueBytes != nil && *m.remainingValueBytes < remaining {
		remaining = *m.remainingValueBytes
	}
	// Conservative descriptor/copy admission happens before allocations. The
	// caller's normal value ledger still charges the admitted result exactly.
	if err := recipeResumeSpendBudget(&remaining, 4096); err != nil {
		return recipeOrderedValue{}, err
	}
	d := recipeJSONItemDecoder{machine: m, data: data, remainingBytes: remaining, result: recipeJSONItemValue()}
	err := d.space()
	start := d.pos
	if err == nil {
		err = d.item(0)
	}
	end := d.pos
	if err == nil && !allowTrailing {
		err = d.space()
		if err == nil && d.pos != len(data) {
			err = fmt.Errorf("trailing JSON data")
		}
	}
	if m.ctx.Err() != nil {
		return recipeOrderedValue{}, m.ctx.Err()
	}
	if errors.Is(err, errRecipeStateBudget) {
		return recipeOrderedValue{}, err
	}
	if err != nil {
		result := recipeJSONItemValue()
		return result, m.protocolValueCheck(result)
	}
	copyBytes := end - start
	if allowTrailing {
		copyBytes += len(data) - end
	}
	if err := recipeResumeSpendBudget(&d.remainingBytes, copyBytes); err != nil {
		return recipeOrderedValue{}, err
	}
	d.result.Object["state"] = rovText("value")
	d.result.Object["raw"] = rovBytes(data[start:end])
	if allowTrailing {
		d.result.Object["rest"] = rovBytes(data[end:])
	}
	return d.result, m.protocolValueCheck(d.result)
}
