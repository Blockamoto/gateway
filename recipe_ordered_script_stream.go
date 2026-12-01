package main

import "fmt"

// Structural script decoding only: no opcode execution, Ord recognition,
// witness selection, tag policy, or envelope interpretation.
type recipeStreamScriptToken struct {
	start, end, dataStart, dataSize int
	opcode                          byte
	push, valid                     bool
}

func recipeStreamScriptHeader(script []byte, offset int) recipeStreamScriptToken {
	t := recipeStreamScriptToken{start: offset, end: offset}
	if offset < 0 || offset >= len(script) {
		return t
	}
	t.opcode = script[offset]
	t.push = t.opcode <= 78
	at := offset + 1
	if t.push {
		size := uint64(t.opcode)
		if t.opcode >= 76 {
			width := 1 << uint(t.opcode-76)
			if width > len(script)-at {
				return t
			}
			size = 0
			for i := 0; i < width; i++ {
				size |= uint64(script[at+i]) << uint(i*8)
			}
			at += width
		}
		if size > uint64(len(script)-at) {
			return t
		}
		t.dataStart, t.dataSize = at, int(size)
		at += int(size)
	}
	t.end, t.valid = at, true
	return t
}
func (m *recipeOrderedMachine) streamTokenValue(script []byte, t recipeStreamScriptToken) (recipeOrderedValue, error) {
	if err := m.streamReserve(recipeStreamMapBytes(6)+recipeStreamMapBytes(2)+uint64(t.dataSize), false); err != nil {
		return recipeOrderedValue{}, err
	}
	if err := m.streamWork(12); err != nil {
		return recipeOrderedValue{}, err
	}
	var data []byte
	if t.valid && t.dataSize > 0 {
		if err := m.encodingWork(t.dataSize); err != nil {
			return recipeOrderedValue{}, err
		}
		data = make([]byte, t.dataSize)
		if err := m.streamCopyBytes(data, script[t.dataStart:t.dataStart+t.dataSize]); err != nil {
			return recipeOrderedValue{}, err
		}
	}
	state := "token"
	if !t.valid {
		state = "malformed"
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"state": rovText(state), "offset": rovUint(uint64(t.start)), "end": rovUint(uint64(t.end)),
		"opcode": rovUint(uint64(t.opcode)), "push": rovBool(t.push), "data": {Kind: "bytes", Bytes: data},
	}}, nil
}
func (m *recipeOrderedMachine) execScriptTokens(s *recipeOrderedInstruction, depth int) error {
	if _, err := m.streamingState(); err != nil {
		return err
	}
	if s.Name == "" {
		return fmt.Errorf("script token iteration variable required")
	}
	value, err := m.eval(s.Expr, depth+1)
	if err != nil {
		return err
	}
	if value.Kind != "bytes" {
		return fmt.Errorf("script token iteration requires bytes")
	}
	if len(value.Bytes) > recipeStreamingMaxByteValue {
		return errRecipeStateBudget
	}
	if err = m.encodingWork(len(value.Bytes)); err != nil {
		return err
	}
	script := value.Bytes
	prior, existed := m.vars[s.Name]
	defer func() {
		if existed {
			m.vars[s.Name] = prior
		} else {
			delete(m.vars, s.Name)
		}
	}()
	// A malformed suffix invalidates the entire input's scan: complete this
	// no-output pass before any body instruction (including any emit) executes.
	count := 0
	for at := 0; at < len(script); {
		if err = m.tick(depth + 1); err != nil {
			return err
		}
		token := recipeStreamScriptHeader(script, at)
		if !token.valid {
			v, e := m.streamTokenValue(script, token)
			if e != nil {
				return e
			}
			m.vars[s.Name] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"index": rovUint(uint64(count)), "value": v}}
			return m.exec(s.Else, depth+1)
		}
		count++
		at = token.end
	}
	index := 0
	for at := 0; at < len(script); {
		if err = m.tick(depth + 1); err != nil {
			return err
		}
		token := recipeStreamScriptHeader(script, at)
		if !token.valid {
			return fmt.Errorf("immutable script changed during token iteration")
		}
		v, e := m.streamTokenValue(script, token)
		if e != nil {
			return e
		}
		m.vars[s.Name] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"index": rovUint(uint64(index)), "value": v}}
		if err = m.exec(s.Body, depth+1); err != nil {
			return err
		}
		index++
		at = token.end
	}
	return m.ctx.Err()
}
