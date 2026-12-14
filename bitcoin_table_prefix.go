package main

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
)

// Scripts in a parsed block have canonical CompactSize lengths. The byte
// count includes the prefix, independently of the parser's recorded offsets.
func tableScriptBytes(scriptHex string) int {
	n := len(scriptHex) / 2
	switch {
	case n < 253:
		return n + 1
	case n <= math.MaxUint16:
		return n + 3
	default:
		return n + 5 // the entire block fits in uint32
	}
}

func tableInputBytes(in *inputView) int {
	return 36 + tableScriptBytes(in.ScriptSig) + 4 // outpoint, script, sequence
}

// Each page carries the original numeric columns once, up to (and excluding)
// the furthest requested position. The client chooses what to compute. No
// prefix operation, function name, or accumulated value is encoded here.
type tablePriorColumn struct {
	name string
	read func(*tableSheet, int) any
	data []byte
}

type tablePrior struct {
	columns []tablePriorColumn
	count   int
}

func newTablePrior(view string) *tablePrior {
	p := &tablePrior{}
	for name, column := range tableSheetColumns[view] {
		if column.numeric {
			p.columns = append(p.columns, tablePriorColumn{name, column.read, []byte{'['}})
		}
	}
	return p
}

// Write compact arrays directly instead of boxing every preceding item, which
// can include a large witness stack. Integers outside JavaScript's safe range
// are encoded as decimal text. A missing cell never removes an occurrence.
func (p *tablePrior) add(s *tableSheet, index int) {
	for j := range p.columns {
		c := &p.columns[j]
		b := c.data
		if p.count != 0 {
			b = append(b, ',')
		}
		switch v := c.read(s, index).(type) {
		case int:
			b = strconv.AppendInt(b, int64(v), 10)
		case int32:
			b = strconv.AppendInt(b, int64(v), 10)
		case uint32:
			b = strconv.AppendUint(b, uint64(v), 10)
		case uint64:
			if v > 1<<53-1 {
				b = strconv.AppendUint(append(b, '"'), v, 10)
				b = append(b, '"')
			} else {
				b = strconv.AppendUint(b, v, 10)
			}
		default:
			b = append(b, "null"...)
		}
		c.data = b
	}
	p.count++
}

func (s *tableSheet) orderedFields(ctx context.Context, view string, end int) (map[string]json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	prior := s.witnessPrior
	if prior == nil {
		prior = newTablePrior(view)
	}
	for i := prior.count; i < end; i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		prior.add(s, i)
	}
	result := make(map[string]json.RawMessage, len(prior.columns))
	for _, c := range prior.columns {
		result[c.name] = append(c.data, ']')
	}
	return result, nil
}
