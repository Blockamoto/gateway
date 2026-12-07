package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
)

// Focused collections need only their own authenticated head and revision.
// An unreadable sibling must not hide an otherwise readable collection.
func (a *app) tableSavedTracks(ctx context.Context, recipe string) ([]bTrackEntry, error) {
	if recipe == "" {
		return a.bTrackHeads(ctx)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entry, err := readBTrackFile(a.dataDir, recipe, "")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []bTrackEntry{entry}, nil
}

// A height-local view across recipe packs. Reads the one relevant slot of each
// current revision, and needs neither a raw block nor a transaction lookup index.
func (a *app) handleTableSaved(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	for k, v := range q {
		switch k {
		case "recipe", "collection", "height", "block_hash", "offset", "limit", "tx_index", "input_index", "output_index", "item_index":
		default:
			jsonError(w, 400, fmt.Errorf("unknown field %s", k))
			return
		}
		if len(v) != 1 {
			jsonError(w, 400, fmt.Errorf("one %s required", k))
			return
		}
	}
	coords := map[string]int64{}
	for _, name := range []string{"height", "tx_index", "input_index", "output_index", "item_index", "offset", "limit"} {
		var def int64 = -1
		if name == "offset" {
			def = 0
		} else if name == "limit" {
			def = 32
		}
		n, err := bBrowserNumber(q, name, def)
		if err != nil {
			jsonError(w, 400, err)
			return
		}
		coords[name] = n
	}
	h, offset, limit := coords["height"], coords["offset"], coords["limit"]
	tx, input, output, item := coords["tx_index"], coords["input_index"], coords["output_index"], coords["item_index"]
	if h < 0 || limit < 1 || limit > 200 || (tx < 0 && (input >= 0 || output >= 0)) || (input >= 0 && output >= 0) || (item >= 0 && input < 0) {
		jsonError(w, 400, fmt.Errorf("invalid height, page or nested position"))
		return
	}
	recipe, collection := q.Get("recipe"), q.Get("collection")
	if (recipe != "" && !readableBTrackID(recipe)) || (collection != "" && (recipe == "" || len(collection) > 256)) {
		jsonError(w, 400, fmt.Errorf("invalid saved collection"))
		return
	}
	ctx := r.Context()
	hash, err := a.bTrackHeader(h)
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	if requested := q.Get("block_hash"); requested != "" && requested != hash {
		jsonError(w, 409, fmt.Errorf("block changed; reopen the height"))
		return
	}
	tracks, err := a.tableSavedTracks(ctx, recipe)
	if err != nil {
		jsonError(w, 500, err)
		return
	}
	reply, err := a.tableSavedPage(ctx, tracks, h, hash, collection, savedTableFilter{tx: tx, input: input, output: output, item: item, offset: offset, limit: limit})
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	if current, err := a.bTrackHeader(h); err != nil || hash != current {
		jsonError(w, 409, fmt.Errorf("selected block changed while reading saved fields"))
		return
	}
	writeJSON(w, reply)
}

type savedTableFilter struct {
	tx, input, output, item, offset, limit int64
	blocksOnly                             bool
	store                                  *bTrackStore
}

// Both readers use the same authenticated slots, value conversion, and pagination.
// The batch path pins one store for the entire request.
func (a *app) tableSavedPage(ctx context.Context, tracks []bTrackEntry, h int64, hash, collection string, filter savedTableFilter) (map[string]any, error) {
	offset, limit := filter.offset, filter.limit
	coverage := make([]map[string]any, 0, len(tracks))
	rows := []map[string]any{}
	var total int64
	for _, e := range tracks {
		c := map[string]any{"index": e.ID, "revision": e.Revision, "title": e.Title, "state": "not_run"}
		coverage = append(coverage, c)
		s := filter.store
		var err error
		if s == nil {
			s, err = openBTrackStore(a.dataDir, e.ID, e.Revision)
		}
		if err != nil {
			c["state"], c["error"] = "corrupt", err.Error()
			continue
		}
		raw, unit, found, err := s.Read(ctx, h, hash)
		if err != nil {
			c["state"], c["error"] = "corrupt", err.Error()
			continue
		}
		if !found {
			continue
		}
		var result bTrackResult
		if err = json.Unmarshal(raw, &result); err != nil || result.Height != h || result.Hash != hash || result.Index != e.ID || result.Revision != e.Revision {
			c["state"], c["error"] = "corrupt", "saved identity mismatch"
			continue
		}
		c["unit"], c["row_count"], c["state"] = unit, len(result.Rows), "covered"
		if len(result.Rows) == 0 {
			c["state"] = "checked_empty"
		}
		for i, row := range result.Rows {
			if i%512 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if filter.blocksOnly {
				token := string(row.Fields["token_index"])
				if row.Tx != nil || row.Input != nil || row.Output != nil || row.Item != nil || ((e.Kind == "alchemy" || e.Kind == "tokens") && token != "" && token != "null") {
					continue
				}
			}
			if collection != "" {
				if result.Schema["value"] == "scalar" && result.Schema["bottle"] == "text" {
					var name string
					if json.Unmarshal(row.Fields["bottle"], &name) != nil || name != collection {
						continue
					}
				} else {
					value, ok := row.Fields[collection]
					if !ok {
						continue
					}
					row.Fields = map[string]json.RawMessage{collection: value}
				}
			}
			if !filter.blocksOnly && (!tablePositionMatches(row.Tx, filter.tx) || !tablePositionMatches(row.Input, filter.input) || !tablePositionMatches(row.Output, filter.output) || !tablePositionMatches(row.Item, filter.item)) {
				continue
			}
			total++
			if total <= offset || int64(len(rows)) >= limit {
				continue
			}
			// JavaScript can display larger integer counters losslessly as text.
			for k, f := range row.Fields {
				if (result.Schema[k] == "uint" || result.Schema[k] == "scalar") && len(f) >= 16 && len(f) <= 20 {
					if n, err := strconv.ParseUint(string(f), 10, 64); err == nil && n >= 1<<53 {
						row.Fields[k] = json.RawMessage(strconv.Quote(string(f)))
					}
				}
			}
			record := map[string]any{"index": e.ID, "revision": e.Revision, "title": e.Title, "fields": row.Fields}
			// Other recipes can name an ordinary counter token_index.
			if token := row.Fields["token_index"]; (e.Kind == "alchemy" || e.Kind == "tokens") && len(token) > 0 {
				record["token_index"] = token
			}
			if n := row.Fields["occurrence_index"]; e.Kind == "alchemy" && len(n) > 0 && string(n) != "null" {
				record["occurrence_index"] = n
			}
			if row.Tx != nil {
				at := sort.Search(len(result.Transactions), func(i int) bool { return result.Transactions[i].Index >= *row.Tx })
				if at >= len(result.Transactions) || result.Transactions[at].Index != *row.Tx {
					return nil, fmt.Errorf("saved transaction identity missing")
				}
				record["tx_index"], record["txid"] = *row.Tx, result.Transactions[at].ID
			}
			if row.Input != nil {
				record["input_index"] = *row.Input
			}
			if row.Output != nil {
				record["output_index"] = *row.Output
			}
			if row.Item != nil {
				record["item_index"] = *row.Item
			}
			rows = append(rows, record)
		}
	}
	reply := map[string]any{"height": h, "block_hash": hash, "coverage": coverage, "rows": rows, "total": total}
	if offset+int64(len(rows)) < total {
		reply["next_offset"] = offset + int64(len(rows))
	}
	return reply, nil
}

func tablePositionMatches(position *int, filter int64) bool {
	return filter < 0 || position != nil && int64(*position) == filter
}
