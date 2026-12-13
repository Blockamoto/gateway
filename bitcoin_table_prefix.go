package main

import (
	"cmp"
	"context"
	"math"
	"math/big"
	"slices"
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

type tablePrefixTarget struct {
	index int
	row   map[string]any
}

type tablePrefix struct {
	values []tablePrefixValue
	term   big.Int // reuse the numeric scratch buffer across all siblings
}

type tablePrefixValue struct {
	name    string
	read    func(*tableSheet, int) any
	total   big.Int
	missing bool
}

func newTablePrefix(view string) *tablePrefix {
	cols := tableSheetColumns[view]
	sums := make([]tablePrefixValue, len(cols))
	n := 0
	for name, col := range cols {
		if col.numeric {
			sums[n].name, sums[n].read = name, col.read
			n++
		}
	}
	return &tablePrefix{values: sums[:n]}
}

func (sums *tablePrefix) add(s *tableSheet, index int) {
	for j := range sums.values {
		sum := &sums.values[j]
		if sum.missing {
			continue
		}
		switch v := sum.read(s, index).(type) {
		case int:
			sums.term.SetInt64(int64(v))
		case int32:
			sums.term.SetInt64(int64(v))
		case uint32:
			sums.term.SetUint64(uint64(v))
		case uint64:
			sums.term.SetUint64(v)
		default:
			// Once an earlier value is unknown, later totals of that
			// column remain unknown. Other columns are independent.
			sum.missing = true
			continue
		}
		sum.total.Add(&sum.total, &sums.term)
	}
}

// Only the page's selected destinations are sorted here. Walk the original
// sibling sequence once, taking snapshots immediately BEFORE each requested
// position. Filters, sort direction and page boundaries cannot change a sum.
func (s *tableSheet) formulaPrefixes(ctx context.Context, view string, targets []tablePrefixTarget) error {
	sums := s.witnessPrefix
	if sums == nil {
		sums = newTablePrefix(view)
	}
	slices.SortFunc(targets, func(a, b tablePrefixTarget) int { return cmp.Compare(a.index, b.index) })
	next := s.witnessBase // zero except where bytesView already accumulated the prefix
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		for ; next < target.index; next++ {
			if next%4096 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			sums.add(s, next)
		}
		snapshot := make(map[string]string, len(sums.values))
		for i := range sums.values {
			if !sums.values[i].missing {
				snapshot[sums.values[i].name] = sums.values[i].total.String()
			}
		}
		target.row["sum_before"] = snapshot
	}
	return nil
}
