package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The column definitions are shared by query validation, selection and JSON
// rendering. Formula pages can also project earlier values off-page.
type tableSheet struct {
	script                []byte
	scriptStart           int
	tokenStarts           []uint32
	block                 *blockView
	tx                    *transactionView
	in                    *inputView
	inputIndex, candidate int
	witness               []tableWitnessPosition
	witnessBase           int
	witnessPrior          *tablePrior
	cachedToken           recipeStreamScriptToken
	cachedTokenNumber     int // one-based, zero means no token cached
}

type tableWitnessPosition struct{ offset, data int }

type tableColumn struct {
	numeric bool
	read    func(*tableSheet, int) any
}

func tablePosition(_ *tableSheet, i int) any { return i }

func (s *tableSheet) token(i int) recipeStreamScriptToken {
	// Length, payload offset and payload length share the same parse.
	if s.cachedTokenNumber != i+1 {
		s.cachedToken = recipeStreamScriptHeader(s.script, int(s.tokenStarts[i]))
		if !s.cachedToken.valid {
			s.cachedToken.end = len(s.script)
		}
		s.cachedTokenNumber = i + 1
	}
	return s.cachedToken
}

var tableSheetColumns = map[string]map[string]tableColumn{
	"script": {
		"token_index": {true, tablePosition},
		"opcode":      {true, func(s *tableSheet, i int) any { return int(s.script[s.tokenStarts[i]]) }},
		"offset":      {true, func(s *tableSheet, i int) any { return s.scriptStart + int(s.tokenStarts[i]) }},
		"length":      {true, func(s *tableSheet, i int) any { t := s.token(i); return t.end - t.start }},
		"is_push":     {false, func(s *tableSheet, i int) any { return s.token(i).push }},
		"token_bytes": {false, func(s *tableSheet, i int) any { t := s.token(i); return hex.EncodeToString(s.script[t.start:t.end]) }},
		"data": {false, func(s *tableSheet, i int) any {
			t := s.token(i)
			if !t.valid {
				return hex.EncodeToString(s.script[t.start:t.end])
			}
			if !t.push {
				return nil
			}
			return hex.EncodeToString(s.script[t.dataStart:t.end])
		}},
		"data_offset": {true, func(s *tableSheet, i int) any {
			t := s.token(i)
			if t.valid && t.push {
				return s.scriptStart + t.dataStart
			}
			return nil
		}},
		"data_length": {true, func(s *tableSheet, i int) any {
			t := s.token(i)
			if t.valid && t.push {
				return t.dataSize
			}
			return nil
		}},
		"error": {false, func(s *tableSheet, i int) any {
			if !s.token(i).valid {
				return "incomplete data push"
			}
			return nil
		}},
	},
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
		"length":      {true, func(s *tableSheet, i int) any { return tableInputBytes(&s.tx.Inputs[i]) }},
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
		"output_index":  {true, tablePosition},
		"offset":        {true, func(s *tableSheet, i int) any { return s.tx.Outputs[i].wireOffset }},
		"length":        {true, func(s *tableSheet, i int) any { return 8 + tableScriptBytes(s.tx.Outputs[i].ScriptPubKey) }},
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
	sort        string
	desc        bool
	filters     []tableFilter
	formulaData bool
}

func (q *tableSelection) setFormulaData(value string) error {
	if value != "1" && value != "0" {
		return fmt.Errorf("formula_data must be 0 or 1")
	}
	q.formulaData = value == "1"
	return nil
}

type tableFilter struct {
	field    string
	min, max int64
	text     string
	exact    bool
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
	return q.parseFilter(v, cols)
}

func isTableFilter(name string) bool {
	op, _, dotted := strings.Cut(name, ".")
	return op == "min" || op == "max" || op == "q" || op == "eq" || !dotted && op == "field"
}

// The original field/min/max/q form and column-qualified filters can coexist.
// Each filter must match a present cell, even for an empty text query.
func (q *tableSelection) parseFilter(v url.Values, cols map[string]tableColumn) error {
	add := func(field, suffix string) error {
		col, ok := cols[field]
		if !ok {
			return fmt.Errorf("invalid filter column %q", field)
		}
		lo, hi, contains, exact := "min"+suffix, "max"+suffix, "q"+suffix, "eq"+suffix
		bounds := v.Has(lo) || v.Has(hi)
		f := tableFilter{field: field, min: math.MinInt64, max: math.MaxInt64}
		if col.numeric {
			if !bounds || v.Has(contains) || v.Has(exact) {
				return fmt.Errorf("numeric columns require min or max")
			}
			for name, target := range map[string]*int64{lo: &f.min, hi: &f.max} {
				if v.Has(name) {
					n, err := strconv.ParseInt(v.Get(name), 10, 64)
					if err != nil {
						return fmt.Errorf("invalid %s", name)
					}
					*target = n
				}
			}
			if f.min > f.max {
				return fmt.Errorf("min exceeds max")
			}
		} else {
			if bounds || v.Has(contains) == v.Has(exact) {
				return fmt.Errorf("text and boolean columns require either q or eq")
			}
			f.exact = v.Has(exact)
			if f.exact {
				f.text = v.Get(exact)
			} else {
				f.text = strings.ToLower(v.Get(contains))
			}
		}
		q.filters = append(q.filters, f)
		return nil
	}
	if v.Has("field") || v.Has("min") || v.Has("max") || v.Has("q") || v.Has("eq") {
		if err := add(v.Get("field"), ""); err != nil {
			return err
		}
	}
	for name := range v {
		op, field, dotted := strings.Cut(name, ".")
		if !dotted || !isTableFilter(name) {
			continue
		}
		// Parse a pair of numeric bounds together, just once.
		if op == "max" && v.Has("min."+field) {
			continue
		}
		if err := add(field, "."+field); err != nil {
			return err
		}
	}
	return nil
}

func (f tableFilter) matches(k tableSortKey) bool {
	if k.missing || k.number < f.min || k.number > f.max {
		return false
	}
	if f.exact {
		return strings.EqualFold(k.text, f.text)
	}
	// Text cells are canonical lowercase hex, booleans or error messages.
	return strings.Contains(k.text, f.text)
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
// only the requested page needs to be rendered.
func (q tableBlockQuery) scanWindow(count int) (int, int, int) {
	end := count
	if q.until != 0 {
		end = min(end, q.until)
	}
	first := min(q.from, end)
	total := end - first
	if len(q.filters) == 0 && q.sort == "" {
		first += min(q.offset, total)
		end = min(end, first+q.limit)
	}
	return first, end, total
}

func (q tableBlockQuery) page(ctx context.Context, reply map[string]any, count int, s *tableSheet) error {
	cols := tableSheetColumns[q.view]
	order := cols[q.sort]
	reads := make([]func(*tableSheet, int) any, len(q.filters))
	for i, f := range q.filters {
		reads[i] = cols[f.field].read
	}
	first, end, total := q.scanWindow(count)
	type match struct {
		index int
		key   tableSortKey
	}
	rows := make([]map[string]any, 0, min(end-first, q.limit))
	// Materialize wire bytes only after filtering, sorting and paging. Keep
	// them out of the searchable column definitions and the decoded cache.
	budget := coreBlockMessageBytes
	lastPosition := -1
	emit := func(i int) error {
		row := make(map[string]any, len(cols))
		for name, column := range cols {
			if value := column.read(s, i); value != nil {
				row[name] = value
			}
		}
		if q.formulaData {
			lastPosition = max(lastPosition, i)
			switch q.view {
			case "transactions":
				tx := &s.block.Transactions[i]
				if err := tableFormulaTransaction(row, tx, s.block.verifiedRaw, budget); err != nil {
					return err
				}
				budget -= tx.Size + tx.StrippedSize
			case "witnesses":
				stack := s.in.Witness
				tableFormulaWitness(row, "last_item", stack, len(stack)-1)
				tableFormulaWitness(row, "penultimate_item", stack, len(stack)-2)
			}
		}
		rows = append(rows, row)
		return nil
	}
	var sorted []match
	if q.sort != "" {
		sorted = make([]match, 0, end-first)
	}
	if len(q.filters) != 0 || q.sort != "" {
		total = 0
	}
rowsLoop:
	for i := first; i < end; i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		for j, f := range q.filters {
			if !f.matches(tableKey(reads[j](s, i))) {
				continue rowsLoop
			}
		}
		if q.sort != "" {
			sorted = append(sorted, match{i, tableKey(order.read(s, i))})
		} else if len(q.filters) == 0 || total >= q.offset && len(rows) < q.limit {
			if err := emit(i); err != nil {
				return err
			}
		}
		if len(q.filters) != 0 || q.sort != "" {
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
			if err := emit(m.index); err != nil {
				return err
			}
		}
	}
	if lastPosition >= 0 {
		ordered, err := s.orderedFields(ctx, q.view, lastPosition)
		if err != nil {
			return err
		}
		reply["ordered"] = ordered
	}
	reply["rows"], reply["total"], reply["unfiltered_total"] = rows, total, count
	if q.offset+len(rows) < total {
		reply["next_offset"] = q.offset + len(rows)
	}
	return nil
}

// The two serializations together fit within the block weight limit.
// Reuse the encoded wire bytes so stripped_hex retains the original
// CompactSize encodings, version and locktime, without a second parse.
func tableFormulaTransaction(row map[string]any, tx *transactionView, raw []byte, budget int) error {
	start, size := tx.wireOffset, tx.Size
	if len(raw) > coreBlockMessageBytes || start < 0 || size < 8 || size > len(raw)-start ||
		len(tx.Inputs) == 0 || tx.StrippedSize < 8 || tx.StrippedSize > budget-size {
		return fmt.Errorf("inconsistent transaction byte range")
	}
	end := start + size
	input := &tx.Inputs[0]
	bodyEnd := end - 4
	if tx.Segwit {
		bodyEnd = input.witnessOffset
		if bodyEnd >= end-4 || bodyEnd <= start+6 || bodyEnd-start+2 != tx.StrippedSize {
			return fmt.Errorf("inconsistent transaction witness offset")
		}
	} else if size != tx.StrippedSize {
		return fmt.Errorf("inconsistent transaction size")
	}
	prev := input.wireOffset
	if prev < start+5 || prev > bodyEnd-36 {
		return fmt.Errorf("inconsistent input reference")
	}
	encoded := hex.EncodeToString(raw[start:end])
	row["raw_hex"], row["stripped_hex"] = encoded, encoded
	if tx.Segwit {
		// Retain version, input/output vectors and locktime. Skip the
		// marker and flag after version, and all stacks before locktime.
		row["stripped_hex"] = encoded[:8] + encoded[12:2*(bodyEnd-start)] + encoded[len(encoded)-8:]
	}
	row["first_prev_txid"] = reverseHex(raw[prev : prev+32])
	row["first_prev_vout"] = binary.LittleEndian.Uint32(raw[prev+32 : prev+36])
	return nil
}

func tableFormulaWitness(row map[string]any, name string, stack []string, i int) {
	item := ""
	if i >= 0 {
		item = stack[i]
	}
	row[name+"_prefix"] = item[:min(2, len(item))]
	row[name+"_length"] = len(item) / 2
}
