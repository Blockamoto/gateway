package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// A secondary on a saved calculation describes the exact bytes of that
// receipt. Neither reading nor indexing a receipt grants it replay authority.
func (s *tableSegments) secondaryCalculationLocked(ctx context.Context, pin tableStorePin, src secondarySource) (secondaryData, error) {
	var empty secondaryData
	live := src.Kind == "live-calculation"
	dir, err := s.app.tableRunDir()
	if err != nil {
		return empty, err
	}
	if live {
		pin.live = true
		dir = pin.liveRunsDir()
	}
	r, err := readTableRun(dir, src.ID, true)
	if err != nil || r.Revision != src.Revision || r.State == "damaged" || live && !tableLiveDefinition(r) {
		return empty, fmt.Errorf("the saved calculation changed or is damaged. Check its source and replay it")
	}
	if r.SourceID == "" {
		r.bind(s.app.tableRunSourceLocked(ctx))
	} else {
		h, err := pin.readHead(r.SourceID)
		if err != nil {
			return empty, fmt.Errorf("the calculation source is unavailable")
		}
		status := s.status(pin, &h)
		if status.State != "ready" {
			return empty, fmt.Errorf("check the saved source before searching this calculation")
		}
		if err = s.confirmContent(ctx, pin, &h, s.segmentWatches, !s.requiresSegmentWatch(&h)); err != nil {
			return empty, err
		}
		if live {
			revisions := map[string]int64{r.SourceRevision: -1}
			if err = h.livePrefixes(ctx, pin, revisions); err != nil {
				return empty, err
			}
			if revisions[r.SourceRevision] < status.From {
				return empty, fmt.Errorf("this calculation has left its Live window")
			}
			status.Revision, status.To = r.SourceRevision, revisions[r.SourceRevision]
		}
		s.bindSegmentRunLocked(&r, status)
	}
	if r.State != "ready" {
		return empty, fmt.Errorf("replay this calculation on the current source before searching it")
	}
	return secondaryResultData(ctx, r)
}

var secondaryPositions = []string{"height", "block_hash", "tx_index", "txid", "input_index", "output_index", "item_index", "token_index", "occurrence"}

type secondaryVector struct {
	Layout  string                     `json:"layout"`
	Length  int                        `json:"length"`
	Parents []map[string]any           `json:"parents"`
	Fields  map[string]json.RawMessage `json:"fields"`
	starts  []uint32
}

func decodeSecondaryJSON(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(out)
}

func secondaryNames(m map[string]bool) []string {
	fields := make([]string, 0, len(m))
	for name := range m {
		fields = append(fields, name)
	}
	sort.Strings(fields)
	return fields
}

func (v *secondaryVector) fields(from, to int64) ([]string, error) {
	bad := fmt.Errorf("invalid row positions in the saved calculation")
	if v.Layout != "columns" || v.Length < 0 || v.Length > 180000 || len(v.Parents) > v.Length || (v.Length > 0 && len(v.Parents) == 0) {
		return nil, bad
	}
	names := make(map[string]bool)
	for k := range v.Fields {
		if k == "height" || k == "block_hash" || k == "txid" || k == "tx_index" {
			return nil, bad
		}
		names[k] = true
	}
	for i, p := range v.Parents {
		start, _ := p["start"].(json.Number)
		at, e := start.Int64()
		height, _ := p["height"].(json.Number)
		h, he := height.Int64()
		hash, _ := p["block_hash"].(string)
		if e != nil || at < 0 || at >= int64(v.Length) || (i == 0 && at != 0) || (i > 0 && at <= int64(v.starts[i-1])) ||
			he != nil || h < from || h > to || !recipeStoreHashValid(hash) {
			return nil, bad
		}
		v.starts = append(v.starts, uint32(at))
		for _, key := range []string{"height", "block_hash", "txid", "tx_index"} {
			if _, ok := p[key]; ok {
				names[key] = true
			}
		}
	}
	return secondaryNames(names), nil
}

// Decode just the selected column and compact row positions. The other fields
// may contain many megabytes of script bytes.
func (v *secondaryVector) open(ctx context.Context, field string) (secondaryRows, error) {
	count := uint32(v.Length)
	columns := map[string][]any{}
	for k, raw := range v.Fields {
		if err := ctx.Err(); err != nil {
			return secondaryRows{}, err
		}
		if k != field && !slices.Contains(secondaryPositions, k) {
			continue
		}
		var values []any
		if len(raw) == 0 || raw[0] != '[' || decodeSecondaryJSON(raw, &values) != nil || len(values) > int(count) ||
			(len(values) != int(count) && !slices.Contains(secondaryPositions, k)) {
			return secondaryRows{}, fmt.Errorf("invalid length for saved column %q", k)
		}
		columns[k] = values
	}
	read := func(i uint32, key string) any {
		if col, ok := columns[key]; ok {
			if int(i) < len(col) {
				return col[i]
			}
			return nil
		}
		idx := sort.Search(len(v.starts), func(j int) bool { return v.starts[j] > i }) - 1
		return v.Parents[idx][key]
	}
	return secondaryPositionedRows(count, field, read), nil
}

func secondaryPositionedRows(count uint32, field string, read func(uint32, string) any) secondaryRows {
	bad := fmt.Errorf("row is outside the saved result")
	return secondaryRows{Count: count, At: func(i uint32) (any, error) {
		if i >= count {
			return nil, bad
		}
		return read(i, field), nil
	}, Locate: func(i uint32) (bitcoinRow, error) {
		if i >= count {
			return nil, bad
		}
		row := bitcoinRow{}
		for _, key := range secondaryPositions {
			val := read(i, key)
			switch v := val.(type) {
			case string:
				if (key == "block_hash" || key == "txid") && recipeStoreHashValid(v) {
					row[key] = v
				}
			case json.Number:
				if n, err := v.Int64(); err == nil && n >= 0 && n <= 4294967295 {
					row[key] = n
				}
			}
		}
		if len(row) == 0 {
			row["row"] = i
		}
		return row, nil
	}}
}

// Match recipes, projected rows and snapshots use row-oriented arrays.
// Collect their scalar field names across the table, even if row zero is empty.
func secondaryRecordTable(ctx context.Context, raw []byte) ([]string, func(context.Context, string) (secondaryRows, error), error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if _, err := decoder.Token(); err != nil {
		return nil, nil, err
	}
	var records []map[string]any
	names, invalid := map[string]bool{}, map[string]bool{}
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if len(records) >= 180000 {
			return nil, nil, fmt.Errorf("result exceeds the saved row limit")
		}
		var row map[string]any
		if err := decoder.Decode(&row); err != nil || row == nil {
			return nil, nil, fmt.Errorf("invalid row in saved results")
		}
		for k, v := range row {
			if _, err := secondaryScalar(v); err != nil {
				invalid[k] = true
			}
			names[k] = true
		}
		records = append(records, row)
	}
	for key := range invalid {
		delete(names, key)
	}
	return secondaryNames(names), func(ctx context.Context, field string) (secondaryRows, error) {
		return secondaryPositionedRows(uint32(len(records)), field, func(i uint32, key string) any { return records[i][key] }), ctx.Err()
	}, nil
}

func secondaryResultData(ctx context.Context, r tableRunSummary) (secondaryData, error) {
	var payload struct {
		Tables map[string]json.RawMessage `json:"tables"`
	}
	if err := json.Unmarshal(r.Values, &payload); err != nil || payload.Tables == nil {
		return secondaryData{}, fmt.Errorf("invalid saved result tables")
	}
	opens := make(map[string]func(context.Context, string) (secondaryRows, error))
	d := secondaryData{From: r.From, To: r.To, Fields: map[string][]string{}}
	for table, raw := range payload.Tables {
		if err := ctx.Err(); err != nil {
			return secondaryData{}, err
		}
		if len(raw) == 0 || len(table) > 1024 {
			return secondaryData{}, fmt.Errorf("invalid saved result table")
		}
		var err error
		switch raw[0] {
		case '{':
			var v secondaryVector
			if err = decodeSecondaryJSON(raw, &v); err != nil {
				return secondaryData{}, err
			}
			d.Fields[table], err = v.fields(r.From, r.To)
			opens[table] = v.open
		case '[':
			d.Fields[table], opens[table], err = secondaryRecordTable(ctx, raw)
		default:
			err = fmt.Errorf("unknown calculation layout")
		}
		if err != nil {
			return secondaryData{}, err
		}
		if len(d.Fields[table]) == 0 {
			delete(d.Fields, table)
		}
	}
	d.Parts = []secondaryPart{{Revision: r.Revision, Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
		if !slices.Contains(d.Fields[table], field) {
			return secondaryRows{}, fmt.Errorf("choose a field in the saved result")
		}
		return opens[table](ctx, field)
	}}}
	return d, nil
}
