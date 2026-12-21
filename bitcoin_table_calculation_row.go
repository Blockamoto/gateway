package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
)

// Row reads go through the complete pinned receipt checks for both stores.
// Only project values after the selected chain and source are confirmed.
func readCalculationSelection(ctx context.Context, query string, read func(context.Context, string) (any, int, error)) (any, int, error) {
	q, err := url.ParseQuery(query)
	if err != nil {
		return nil, 400, fmt.Errorf("invalid calculation query")
	}
	if !q.Has("table") && !q.Has("row") {
		return read(ctx, query)
	}
	table := q.Get("table")
	index, e := strconv.Atoi(q.Get("row"))
	if len(q) != 4 || len(q["row"]) != 1 || len(q["table"]) != 1 || table == "" || len(table) > 256 ||
		!q.Has("id") || !q.Has("revision") || e != nil || index < 0 || index >= 180000 || strconv.Itoa(index) != q.Get("row") {
		return nil, 400, fmt.Errorf("select a table and a zero-based row in a pinned calculation")
	}
	q.Del("row")
	q.Del("table")
	result, status, err := read(ctx, q.Encode())
	if err != nil || status != 200 {
		return nil, status, err
	}
	var run tableRunSummary
	switch r := result.(type) {
	case tableRunSummary:
		run = r
	case tableLiveRun:
		run = r.tableRunSummary
	}
	if run.State != "ready" || len(run.Values) == 0 {
		return nil, 409, fmt.Errorf("the saved calculation or source changed. Check it before opening the row")
	}
	var data struct {
		Tables map[string]json.RawMessage `json:"tables"`
	}
	if json.Unmarshal(run.Values, &data) != nil {
		return nil, 409, fmt.Errorf("invalid calculation tables")
	}
	raw := data.Tables[table]
	if len(raw) == 0 {
		return nil, 404, fmt.Errorf("saved table not found")
	}
	values, err := calculationRow(ctx, raw, index, run.From, run.To)
	if ctx.Err() != nil {
		return nil, 503, ctx.Err()
	}
	if err != nil {
		return nil, 409, err
	}
	if values == nil {
		return nil, 404, fmt.Errorf("saved row not found")
	}
	return map[string]any{"id": run.ID, "revision": run.Revision, "table": table, "row": index, "values": values}, 200, nil
}

// Reuse a single cell buffer. Only the selected cell in each column survives,
// retaining original JSON types including exact integers and nulls.
func calculationCell(ctx context.Context, raw []byte, index, limit int) (json.RawMessage, int, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	bad := fmt.Errorf("invalid saved column or row array")
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return nil, 0, bad
	}
	var cell, selected json.RawMessage
	i := 0
	for d.More() {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if i >= limit || d.Decode(&cell) != nil {
			return nil, 0, bad
		}
		if i == index {
			selected = bytes.Clone(cell)
		}
		i++
	}
	return selected, i, nil
}

func calculationRow(ctx context.Context, raw []byte, index int, from, to int64) (map[string]any, error) {
	bad := fmt.Errorf("invalid saved calculation row")
	if len(raw) > 0 && raw[0] == '[' {
		cell, _, err := calculationCell(ctx, raw, index, 180000)
		if err != nil || cell == nil {
			return nil, err
		}
		var row map[string]any
		if decodeSecondaryJSON(cell, &row) != nil || row == nil {
			return nil, bad
		}
		return row, nil
	}
	var v secondaryVector
	if decodeSecondaryJSON(raw, &v) != nil {
		return nil, bad
	}
	if _, err := v.fields(from, to); err != nil {
		return nil, err
	}
	if index >= v.Length {
		return nil, nil
	}
	parent := v.Parents[sort.Search(len(v.starts), func(i int) bool { return int(v.starts[i]) > index })-1]
	row := map[string]any{}
	for _, key := range []string{"height", "block_hash", "tx_index", "txid"} {
		if value, ok := parent[key]; ok {
			row[key] = value
		}
	}
	for key, col := range v.Fields {
		cell, count, err := calculationCell(ctx, col, index, v.Length)
		if err != nil || count != v.Length && !slices.Contains(secondaryPositions, key) {
			return nil, bad
		}
		if cell != nil {
			row[key] = cell
		}
	}
	return row, nil
}
