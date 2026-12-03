package main

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The column definitions are shared by query validation, selection and JSON
// rendering. A query reads only its filter and sort cells off-page.
type tableSheet struct {
	block                 *blockView
	tx                    *transactionView
	in                    *inputView
	inputIndex, candidate int
	witness               []tableWitnessPosition
	witnessBase           int
}

type tableWitnessPosition struct{ offset, data int }

type tableColumn struct {
	numeric bool
	read    func(*tableSheet, int) any
}

func tablePosition(_ *tableSheet, i int) any { return i }

var tableSheetColumns = map[string]map[string]tableColumn{
	"transactions": {
		"tx_index":      {true, tablePosition},
		"txid":          {false, func(s *tableSheet, i int) any { return s.block.Transactions[i].TxID }},
		"wtxid":         {false, func(s *tableSheet, i int) any { return s.block.Transactions[i].WTxID }},
		"version":       {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].Version }},
		"offset":        {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].wireOffset }},
		"length":        {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].Size }},
		"input_count":   {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].InputCount }},
		"output_count":  {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].OutputCount }},
		"locktime":      {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].LockTime }},
		"has_witness":   {false, func(s *tableSheet, i int) any { return s.block.Transactions[i].Segwit }},
		"coinbase":      {false, func(s *tableSheet, i int) any { return s.block.Transactions[i].Coinbase }},
		"stripped_size": {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].StrippedSize }},
		"weight":        {true, func(s *tableSheet, i int) any { return s.block.Transactions[i].Weight }},
		"marker": {true, func(s *tableSheet, i int) any {
			if s.block.Transactions[i].Segwit {
				return 0
			}
			return nil
		}},
		"flag": {true, func(s *tableSheet, i int) any {
			if s.block.Transactions[i].Segwit {
				return 1
			}
			return nil
		}},
	},
	"inputs": {
		"input_index": {true, tablePosition},
		"offset":      {true, func(s *tableSheet, i int) any { return s.tx.Inputs[i].wireOffset }},
		"length": {true, func(s *tableSheet, i int) any {
			v := &s.tx.Inputs[i]
			return v.scriptOffset + len(v.ScriptSig)/2 + 4 - v.wireOffset
		}},
		"prev_txid": {false, func(s *tableSheet, i int) any {
			v := &s.tx.Inputs[i]
			if v.Coinbase {
				return "0000000000000000000000000000000000000000000000000000000000000000"
			}
			return v.PrevTxID
		}},
		"prev_vout": {true, func(s *tableSheet, i int) any {
			v := &s.tx.Inputs[i]
			if v.Coinbase {
				return uint32(math.MaxUint32)
			}
			return v.PrevVout
		}},
		"script_offset": {true, func(s *tableSheet, i int) any { return s.tx.Inputs[i].scriptOffset }},
		"script_length": {true, func(s *tableSheet, i int) any { return len(s.tx.Inputs[i].ScriptSig) / 2 }},
		"script_sig":    {false, func(s *tableSheet, i int) any { return s.tx.Inputs[i].ScriptSig }},
		"sequence":      {true, func(s *tableSheet, i int) any { return s.tx.Inputs[i].Sequence }},
		"coinbase":      {false, func(s *tableSheet, i int) any { return s.tx.Inputs[i].Coinbase }},
		"item_count":    {true, func(s *tableSheet, i int) any { return len(s.tx.Inputs[i].Witness) }},
	},
	"outputs": {
		"output_index": {true, tablePosition},
		"offset":       {true, func(s *tableSheet, i int) any { return s.tx.Outputs[i].wireOffset }},
		"length": {true, func(s *tableSheet, i int) any {
			v := &s.tx.Outputs[i]
			return v.scriptOffset + len(v.ScriptPubKey)/2 - v.wireOffset
		}},
		"value_sats":    {true, func(s *tableSheet, i int) any { return s.tx.Outputs[i].ValueSats }},
		"script_offset": {true, func(s *tableSheet, i int) any { return s.tx.Outputs[i].scriptOffset }},
		"script_length": {true, func(s *tableSheet, i int) any { return len(s.tx.Outputs[i].ScriptPubKey) / 2 }},
		"script_pubkey": {false, func(s *tableSheet, i int) any { return s.tx.Outputs[i].ScriptPubKey }},
	},
	"witnesses": {
		"input_index": {true, func(s *tableSheet, i int) any { return s.inputIndex }},
		"item_index":  {true, tablePosition},
		"item_count":  {true, func(s *tableSheet, i int) any { return len(s.in.Witness) }},
		"offset":      {true, func(s *tableSheet, i int) any { return s.witness[i-s.witnessBase].offset }},
		"length": {true, func(s *tableSheet, i int) any {
			p := s.witness[i-s.witnessBase]
			return p.data - p.offset + len(s.in.Witness[i])/2
		}},
		"data_offset":      {true, func(s *tableSheet, i int) any { return s.witness[i-s.witnessBase].data }},
		"data_length":      {true, func(s *tableSheet, i int) any { return len(s.in.Witness[i]) / 2 }},
		"data":             {false, func(s *tableSheet, i int) any { return s.in.Witness[i] }},
		"script_candidate": {false, func(s *tableSheet, i int) any { return i == s.candidate }},
	},
}

type tableSelection struct {
	from, until int // exclusive upper bound, zero means no upper bound
	sort, field string
	desc        bool
	contains    string
	min, max    int64
}

func (q *tableBlockQuery) parseSelection(v url.Values) error {
	cols := tableSheetColumns[q.view]
	if cols == nil {
		return fmt.Errorf("selection requires a nested table view")
	}
	from, err := bBrowserNumber(v, "from", 0)
	if err != nil {
		return err
	}
	to, err := bBrowserNumber(v, "to", math.MaxInt32)
	if err != nil {
		return err
	}
	if from > to {
		return fmt.Errorf("from exceeds to")
	}
	q.from = int(from)
	if to < math.MaxInt32 {
		q.until = int(to) + 1
	}
	q.sort = v.Get("sort")
	if v.Has("sort") || v.Has("order") {
		if _, ok := cols[q.sort]; !ok {
			return fmt.Errorf("invalid sort column")
		}
		if v.Has("order") && v.Get("order") != "asc" && v.Get("order") != "desc" {
			return fmt.Errorf("order must be asc or desc")
		}
		q.desc = v.Get("order") == "desc"
	}
	if !v.Has("field") && !v.Has("q") && !v.Has("min") && !v.Has("max") {
		return nil
	}
	q.field = v.Get("field")
	col, ok := cols[q.field]
	if !ok {
		return fmt.Errorf("invalid filter column")
	}
	bounds := v.Has("min") || v.Has("max")
	if !col.numeric {
		if !v.Has("q") || bounds {
			return fmt.Errorf("text and boolean columns require q")
		}
		q.contains = strings.ToLower(v.Get("q"))
		return nil
	}
	if !bounds || v.Has("q") {
		return fmt.Errorf("numeric columns require min or max")
	}
	q.min, q.max = math.MinInt64, math.MaxInt64
	for name, target := range map[string]*int64{"min": &q.min, "max": &q.max} {
		if v.Has(name) {
			*target, err = strconv.ParseInt(v.Get(name), 10, 64)
			if err != nil {
				return fmt.Errorf("invalid %s", name)
			}
		}
	}
	if q.min > q.max {
		return fmt.Errorf("min exceeds max")
	}
	return nil
}

type tableSortKey struct {
	number  int64
	text    string
	missing bool
}

func tableKey(value any) tableSortKey {
	switch v := value.(type) {
	case int:
		return tableSortKey{number: int64(v)}
	case int32:
		return tableSortKey{number: int64(v)}
	case uint32:
		return tableSortKey{number: int64(v)}
	case uint64:
		return tableSortKey{number: int64(v)} // money range is checked during parsing
	case string:
		return tableSortKey{text: v} // all strings are canonical lowercase hex
	case bool:
		return tableSortKey{text: strconv.FormatBool(v)}
	default:
		return tableSortKey{missing: true}
	}
}

// Position ranges are applied before selection. Without a column operation,
// only the requested page needs to be decoded.
func (q tableBlockQuery) scanWindow(count int) (int, int, int) {
	end := count
	if q.until != 0 {
		end = min(end, q.until)
	}
	first := min(q.from, end)
	total := end - first
	if q.field == "" && q.sort == "" {
		first += min(q.offset, total)
		end = min(end, first+q.limit)
	}
	return first, end, total
}

func (q tableBlockQuery) page(ctx context.Context, reply map[string]any, count int, s *tableSheet) error {
	cols := tableSheetColumns[q.view]
	filter, order := cols[q.field], cols[q.sort]
	first, end, total := q.scanWindow(count)
	type match struct {
		index int
		key   tableSortKey
	}
	rows := make([]map[string]any, 0, min(end-first, q.limit))
	emit := func(i int) {
		row := make(map[string]any, len(cols))
		for name, column := range cols {
			if value := column.read(s, i); value != nil {
				row[name] = value
			}
		}
		rows = append(rows, row)
	}
	var sorted []match
	if q.sort != "" {
		sorted = make([]match, 0, end-first)
	}
	if q.field != "" || q.sort != "" {
		total = 0
	}
	for i := first; i < end; i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if q.field != "" {
			key := tableKey(filter.read(s, i))
			if key.missing || filter.numeric && (key.number < q.min || key.number > q.max) || !filter.numeric && !strings.Contains(key.text, q.contains) {
				continue
			}
		}
		if q.sort != "" {
			sorted = append(sorted, match{i, tableKey(order.read(s, i))})
		} else if q.field == "" || total >= q.offset && len(rows) < q.limit {
			emit(i)
		}
		if q.field != "" || q.sort != "" {
			total++
		}
	}
	if q.sort != "" {
		slices.SortFunc(sorted, func(a, b match) int {
			if a.key.missing != b.key.missing {
				if a.key.missing {
					return 1
				}
				return -1
			}
			d := cmp.Compare(a.key.number, b.key.number)
			if !order.numeric {
				d = strings.Compare(a.key.text, b.key.text)
			}
			if d == 0 {
				return cmp.Compare(a.index, b.index)
			}
			if q.desc {
				return -d
			}
			return d
		})
		start := min(q.offset, total)
		for _, m := range sorted[start:min(total, start+q.limit)] {
			emit(m.index)
		}
	}
	reply["rows"], reply["total"], reply["unfiltered_total"] = rows, total, count
	if q.offset+len(rows) < total {
		reply["next_offset"] = q.offset + len(rows)
	}
	return nil
}
