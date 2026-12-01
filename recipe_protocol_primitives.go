package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"unicode/utf8"
)

const recipeProtocolPrimitivesProfile = "gateway-script-bytes-list-primitives-v1"

var recipeProtocolArities = map[string]int{"script_token_at": 2, "script_tokens": 1, "bytes_utf8": 1, "bytes_hex": 1, "bytes_u64_le": 1, "list_append": 2, "list_concat": 2, "object_find": 2,
	"and": 2, "or": 2, "bit_and": 2, "uint_bytes_le": 2, "bytes_sha256": 1, "bytes_reverse": 1, "bytes_trim_end": 2, "object_set": 3,
	"cbor_item": 2, "bytes_brotli": 2, "bytes_arc4": 2, "json_item": 2, "leb128_u128": 2, "mul_uint": 2, "grouped_find": 2}

// Decode syntax only. Small integer opcodes remain opcodes; consumers choose
// their interpretation. Unknown/disabled opcodes are retained, never executed.
func recipeScriptToken(script []byte, offset uint64) recipeOrderedValue {
	value, _ := recipeScriptTokenWithWork(script, offset, nil)
	return value
}

func recipeScriptTokenWithWork(script []byte, offset uint64, copyWork func(int) error) (recipeOrderedValue, error) {
	value := map[string]recipeOrderedValue{"state": rovText("malformed"), "offset": rovUint(offset), "end": rovUint(offset), "opcode": rovUint(0), "push": rovBool(false), "data": rovBytes(nil)}
	result := recipeOrderedValue{Kind: "object", Object: value}
	if offset > uint64(len(script)) {
		value["state"] = rovText("out_of_range")
		return result, nil
	}
	if offset == uint64(len(script)) {
		value["state"] = rovText("end")
		return result, nil
	}
	opcode := script[offset]
	at := offset + 1
	size := uint64(0)
	value["opcode"] = rovUint(uint64(opcode))
	value["push"] = rovBool(opcode <= 78)
	if opcode <= 78 {
		if opcode < 76 {
			size = uint64(opcode)
		} else {
			width := uint64(1) << uint(opcode-76)
			if width > uint64(len(script))-at {
				return result, nil
			}
			for i := uint64(0); i < width; i++ {
				size |= uint64(script[at+i]) << (8 * i)
			}
			at += width
		}
		if size > uint64(len(script))-at {
			return result, nil
		}
		if copyWork != nil {
			if err := copyWork(int(size)); err != nil {
				return recipeOrderedValue{}, err
			}
		}
		value["data"] = rovBytes(script[at : at+size])
		at += size
	}
	value["state"] = rovText("token")
	value["end"] = rovUint(at)
	return result, nil
}

func (m *recipeOrderedMachine) protocolValueCheck(v recipeOrderedValue) error {
	if m.streamingV2() {
		return m.valueCheck(v, 0)
	}
	remaining := recipeOrderedMaxWork
	return recipeOrderedCheckVisit(v, 0, &remaining, func(value recipeOrderedValue) error {
		return m.encodingWork(len(value.Text) + len(value.Bytes))
	})
}

func (m *recipeOrderedMachine) protocolCall(name string, args []recipeOrderedValue) (recipeOrderedValue, bool, error) {
	n, known := recipeProtocolArities[name]
	if !known {
		return recipeOrderedValue{}, false, nil
	}
	fail := func() (recipeOrderedValue, bool, error) {
		return recipeOrderedValue{}, true, fmt.Errorf("invalid %s arguments", name)
	}
	if len(args) != n {
		return fail()
	}
	if err := m.tick(0); err != nil {
		return recipeOrderedValue{}, true, err
	}
	missing := recipeOrderedValue{Kind: "missing"}
	if name == "grouped_find" {
		value, err := m.groupedFind(args[0], args[1])
		return value, true, err
	}
	if name == "cbor_item" || name == "bytes_brotli" || name == "bytes_arc4" || name == "json_item" || name == "leb128_u128" {
		return m.encodingCall(name, args)
	}
	if name == "mul_uint" {
		if args[0].Kind != "uint" || args[1].Kind != "uint" {
			return fail()
		}
		if args[1].Uint != 0 && args[0].Uint > ^uint64(0)/args[1].Uint {
			return recipeOrderedValue{}, true, fmt.Errorf("uint multiplication overflow")
		}
		return rovUint(args[0].Uint * args[1].Uint), true, nil
	}
	if name == "and" || name == "or" {
		if args[0].Kind != "bool" || args[1].Kind != "bool" {
			return fail()
		}
		if name == "and" {
			return rovBool(args[0].Bool && args[1].Bool), true, nil
		}
		return rovBool(args[0].Bool || args[1].Bool), true, nil
	}
	if name == "bit_and" || name == "uint_bytes_le" {
		if args[0].Kind != "uint" || args[1].Kind != "uint" {
			return fail()
		}
		if name == "bit_and" {
			return rovUint(args[0].Uint & args[1].Uint), true, nil
		}
		width := args[1].Uint
		if width > 8 {
			return missing, true, nil
		}
		value := args[0].Uint
		b := make([]byte, int(width))
		for i := range b {
			b[i] = byte(value)
			value >>= 8
		}
		if value != 0 {
			return missing, true, nil
		}
		return rovBytes(b), true, nil
	}
	if name == "object_set" {
		if args[0].Kind != "object" || args[1].Kind != "text" {
			return fail()
		}
		members := make(map[string]recipeOrderedValue, len(args[0].Object)+1)
		for k, v := range args[0].Object {
			members[k] = v
		}
		members[args[1].Text] = args[2]
		v := recipeOrderedValue{Kind: "object", Object: members}
		if err := m.protocolValueCheck(v); err != nil {
			return recipeOrderedValue{}, true, err
		}
		return v, true, nil
	}
	if name == "object_find" {
		if args[0].Kind != "object" || args[1].Kind != "text" {
			return fail()
		}
		if value, ok := args[0].Object[args[1].Text]; ok {
			return value, true, nil
		}
		return missing, true, nil
	}
	if name == "list_append" || name == "list_concat" {
		if args[0].Kind != "list" || args[0].List == nil {
			return fail()
		}
		tail := []recipeOrderedValue{args[1]}
		if name == "list_concat" {
			if args[1].Kind != "list" || args[1].List == nil {
				return fail()
			}
			tail = args[1].List
		}
		count := len(args[0].List) + len(tail)
		if count > recipeOrderedMaxWork || count > m.workLimit()-m.work {
			return recipeOrderedValue{}, true, errRecipeStateBudget
		}
		if err := m.chargeHostWork(count); err != nil {
			return recipeOrderedValue{}, true, err
		}
		m.work += count
		items := make([]recipeOrderedValue, 0, count)
		items = append(items, args[0].List...)
		items = append(items, tail...)
		v := recipeOrderedValue{Kind: "list", List: items}
		// Nested elements have their own bound; appending never aliases a mutable
		// backing array and cannot mutate a previous state value.
		if err := m.protocolValueCheck(v); err != nil {
			return recipeOrderedValue{}, true, err
		}
		return v, true, nil
	}
	if args[0].Kind != "bytes" || len(args[0].Bytes) > recipeMaxDecodedBytes {
		return fail()
	}
	b := args[0].Bytes
	switch name {
	case "bytes_sha256", "bytes_reverse", "bytes_trim_end", "bytes_utf8", "bytes_hex":
		if err := m.encodingWork(len(b)); err != nil {
			return recipeOrderedValue{}, true, err
		}
	}
	const chunk = 64 << 10
	switch name {
	case "bytes_sha256":
		hash := sha256.New()
		for at := 0; at < len(b); at += chunk {
			if err := m.ctx.Err(); err != nil {
				return recipeOrderedValue{}, true, err
			}
			end := at + chunk
			if end > len(b) {
				end = len(b)
			}
			hash.Write(b[at:end])
		}
		return rovBytes(hash.Sum(nil)), true, nil
	case "bytes_reverse":
		result := make([]byte, len(b))
		for i := range b {
			if i%chunk == 0 {
				if err := m.ctx.Err(); err != nil {
					return recipeOrderedValue{}, true, err
				}
			}
			result[len(b)-i-1] = b[i]
		}
		return rovBytes(result), true, nil
	case "bytes_trim_end":
		if args[1].Kind != "uint" || args[1].Uint > 255 {
			return fail()
		}
		end := len(b)
		for end > 0 && b[end-1] == byte(args[1].Uint) {
			end--
			if end%4096 == 0 {
				if err := m.tick(0); err != nil {
					return recipeOrderedValue{}, true, err
				}
			}
		}
		return rovBytes(b[:end]), true, nil
	case "bytes_utf8":
		for at := 0; at < len(b); {
			if err := m.ctx.Err(); err != nil {
				return recipeOrderedValue{}, true, err
			}
			end := at + chunk
			if end >= len(b) {
				end = len(b)
			} else {
				for end > at && !utf8.RuneStart(b[end]) {
					end--
				}
			}
			if end == at || !utf8.Valid(b[at:end]) {
				return missing, true, nil
			}
			at = end
		}
		return rovText(string(b)), true, nil
	case "bytes_hex":
		result := make([]byte, hex.EncodedLen(len(b)))
		for at := 0; at < len(b); at += chunk {
			if err := m.ctx.Err(); err != nil {
				return recipeOrderedValue{}, true, err
			}
			end := at + chunk
			if end > len(b) {
				end = len(b)
			}
			hex.Encode(result[at*2:end*2], b[at:end])
		}
		return rovText(string(result)), true, nil
	case "bytes_u64_le":
		if len(b) > 8 {
			return missing, true, nil
		}
		var value uint64
		for i, c := range b {
			value |= uint64(c) << (8 * uint(i))
		}
		return rovUint(value), true, nil
	case "script_token_at":
		if args[1].Kind != "uint" {
			return fail()
		}
		value, err := recipeScriptTokenWithWork(b, args[1].Uint, m.encodingWork)
		return value, true, err
	case "script_tokens":
		tokens := []recipeOrderedValue{}
		at := uint64(0)
		complete := true
		for at < uint64(len(b)) {
			// A higher cumulative v2 work allowance must not turn the old
			// materializing helper into an unbounded token-map allocation.
			// The result object/list consumes four nodes, each token seven.
			// Larger scripts use the v2 token iterator instead.
			if m.streamingV2() && len(tokens) >= (recipeOrderedMaxWork-4)/7 {
				return recipeOrderedValue{}, true, errRecipeStateBudget
			}
			// Account for every token and its fixed object members before copying.
			for i := 0; i < 9; i++ {
				if err := m.tick(0); err != nil {
					return recipeOrderedValue{}, true, err
				}
			}
			token, err := recipeScriptTokenWithWork(b, at, m.encodingWork)
			if err != nil {
				return recipeOrderedValue{}, true, err
			}
			if token.Object["state"].Text != "token" {
				complete = false
				break
			}
			tokens = append(tokens, token)
			at = token.Object["end"].Uint
		}
		return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"complete": rovBool(complete), "error_offset": rovUint(at), "tokens": {Kind: "list", List: tokens}}}, true, nil
	}
	return fail()
}

// New primitives carry an additional profile only when used. Adding them does
// not invalidate the semantic identities of existing native/saved programs.
func (p *recipeProgram) semanticHash() string {
	base := p.semanticHashBase()
	if p.ordered == nil {
		return base
	}
	var expr func(recipeOrderedExpr) bool
	expr = func(e recipeOrderedExpr) bool {
		if _, ok := recipeProtocolArities[e.Call]; ok {
			return true
		}
		for _, a := range e.Args {
			if expr(a) {
				return true
			}
		}
		for _, a := range e.Object {
			if expr(a) {
				return true
			}
		}
		return false
	}
	var steps func([]recipeOrderedInstruction) bool
	steps = func(list []recipeOrderedInstruction) bool {
		for _, s := range list {
			if s.Op == "for_each" || expr(s.Expr) || expr(s.Key) || steps(s.Body) || steps(s.Else) {
				return true
			}
		}
		return false
	}
	if !steps(p.ordered.Steps) {
		return base
	}
	return indexDigest(struct{ Program, Primitives string }{base, recipeProtocolPrimitivesProfile})
}
