package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func bBrowserNumber(q url.Values, k string, def int64) (int64, error) {
	if !q.Has(k) {
		return def, nil
	}
	values := q[k]
	if len(values) != 1 {
		return 0, fmt.Errorf("one %s required", k)
	}
	n, err := strconv.ParseInt(values[0], 10, 32)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid %s", k)
	}
	return n, nil
}

func (a *app) handleBTrackBrowser(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/api/v1/index/browser/repair" {
		a.repairBTrack(w, r)
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	for k, v := range q {
		switch k {
		case "index", "revision", "height", "tx_index", "direction", "io_index", "offset", "limit", "outpoint", "snapshot", "cursor":
		default:
			jsonError(w, 400, fmt.Errorf("unknown query field %s", k))
			return
		}
		if len(v) != 1 {
			jsonError(w, 400, fmt.Errorf("one %s required", k))
			return
		}
	}
	h, err := bBrowserNumber(q, "height", -1)
	if err != nil || h < 0 {
		jsonError(w, 400, fmt.Errorf("a nonnegative height is required"))
		return
	}
	tx, err := bBrowserNumber(q, "tx_index", -1)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	io, err := bBrowserNumber(q, "io_index", -1)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	offset, err := bBrowserNumber(q, "offset", 0)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	limit, err := bBrowserNumber(q, "limit", 40)
	if err != nil || limit < 1 || limit > 200 {
		jsonError(w, 400, fmt.Errorf("limit must be 1 to 200"))
		return
	}
	direction := q.Get("direction")
	if io >= 0 && (tx < 0 || direction != "input" && direction != "output") || io < 0 && direction != "" {
		jsonError(w, 400, fmt.Errorf("an input/output needs its transaction and ordinal"))
		return
	}
	entry, err := readBTrackFile(a.dataDir, q.Get("index"), q.Get("revision"))
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	choices := entry.snapshotChoices()
	var snapshot bSnapshotChoice
	if q.Has("snapshot") || q.Has("cursor") {
		for _, choice := range choices {
			if choice.Name == q.Get("snapshot") {
				snapshot = choice
			}
		}
		if snapshot.Name == "" || q.Has("outpoint") || tx >= 0 || offset != 0 || q.Get("revision") == "" {
			jsonError(w, 400, fmt.Errorf("select a saved ledger collection and its revision"))
			return
		}
	}
	if q.Has("outpoint") {
		if _, _, err := recipeUTXOOutpoint(q.Get("outpoint")); err != nil || entry.State == nil || !entry.State.Ledger || tx >= 0 {
			jsonError(w, 400, fmt.Errorf("choose a ledger and one txid:vout at this height"))
			return
		}
	}
	selected, err := a.blockHashTarget(h)
	hash := selected.HashDisplay
	if err != nil {
		jsonError(w, 404, fmt.Errorf("selected header unavailable: %w", err))
		return
	}
	ctx := r.Context()
	s, err := openBTrackStore(a.dataDir, entry.ID, entry.Revision)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	raw, unit, found, readErr := s.Read(ctx, h, hash)
	reply := map[string]any{"state": "not_run", "height": h, "block_hash": hash, "index": entry.ID, "revision": entry.Revision, "semantic_hash": entry.SemanticHash, "kind": entry.Kind, "schema": entry.Schema, "source": bTrackSource, "hash_source": selected.ChainAuthority, "raw_availability": "not_checked", "offset": offset, "limit": limit}
	respond := func() {
		// A reorg during the pack read must not present old-chain rows as current.
		if current, err := a.bTrackHeader(h); err != nil || current != hash {
			jsonError(w, 409, fmt.Errorf("selected block changed while reading index"))
			return
		}
		writeJSON(w, reply)
	}
	if readErr != nil {
		reply["state"] = "corrupt"
		reply["error"] = readErr.Error()
		if page := bDexProblem(readErr); page != nil {
			reply["dex_page"] = page
		}
		if unit != "" {
			reply["unit"] = unit
		}
		respond()
		return
	}
	if !found {
		respond()
		return
	}
	var result bTrackResult
	if err = json.Unmarshal(raw, &result); err != nil || result.Height != h || result.Hash != hash || result.Index != entry.ID || result.Revision != entry.Revision || result.Kind != entry.Kind {
		reply["state"] = "corrupt"
		reply["error"] = "invalid stored Workbench result identity"
		reply["unit"] = unit
		respond()
		return
	}
	reply["unit"], reply["state"], reply["row_count"] = unit, "covered", len(result.Rows)
	// A header alone contains no transaction count.
	if count := max(result.TransactionCount, len(result.Transactions)); count > 0 || !strings.Contains(entry.Recipe, "ingredient decoded_header") {
		reply["transaction_count"] = count
	}
	if entry.State != nil {
		if err := entry.validateCheckpoint(result.Checkpoint, h); err != nil {
			reply["state"], reply["error"] = "corrupt", err.Error()
			respond()
			return
		}
		if tx < 0 && len(choices) > 0 {
			reply["snapshots"] = choices
		}
		// Only a continuation issued for this verified snapshot can skip the
		// prefix scan. The inner page cursor alone just encodes a tree key.
		purpose := "table/" + snapshot.Name
		cursor, err := openBSnapshotPage(s, h, hash, unit, purpose, q.Get("cursor"))
		if err != nil {
			jsonError(w, 400, err)
			return
		}
		if (snapshot.Name != "" || q.Has("outpoint")) && cursor == "" {
			if err := a.verifyBTrackHistory(ctx, s, entry, h, hash, unit); err != nil {
				jsonError(w, 409, err)
				return
			}
		}
		if snapshot.Name != "" {
			if cursor == bSnapshotFirstPage {
				cursor = ""
			}
			after, err := bSnapshotAfter(unit, snapshot.Name, cursor)
			if err != nil {
				jsonError(w, 400, err)
				return
			}
			page, err := s.snapshotPage(ctx, result.Checkpoint.Root, unit, snapshot, after, int(limit))
			if err != nil {
				jsonError(w, 409, err)
				return
			}
			sign := bSnapshotSigner(s, h, hash, unit, purpose, q.Get("cursor"))
			reply["first_cursor"] = sign(bSnapshotFirstPage)
			page.Next = sign(page.Next)
			reply["snapshot"], reply["page"] = snapshot, page
			respond()
			return
		}
		if q.Has("outpoint") {
			tree, err := s.keyedTree(ctx, result.Checkpoint.Root)
			if err != nil {
				jsonError(w, 409, err)
				return
			}
			key := "coin/" + q.Get("outpoint")
			data, err := readTrackKeys(tree, []string{key})
			if err != nil {
				jsonError(w, 409, err)
				return
			}
			reply["outpoint"], reply["unspent"], reply["coin"] = q.Get("outpoint"), data[key] != nil, data[key]
			respond()
			return
		}
		if tx < 0 {
			values := make(map[string]string, len(result.Checkpoint.Values))
			for name, value := range result.Checkpoint.Values {
				values[name] = strconv.FormatUint(value, 10)
			}
			reply["checkpoint"] = map[string]any{"parent_hash": result.Checkpoint.ParentHash, "parent_unit": result.Checkpoint.ParentUnit, "values": values}
		}
		// Browsers parse JSON numbers as floats. Preserve exact large unsigned
		// values in the display response, including projected previous slots.
		for _, row := range result.Rows {
			for name, value := range row.Fields {
				if result.Schema[name] == "uint" && len(value) >= 16 {
					if n, err := strconv.ParseUint(string(value), 10, 64); err == nil && n >= 1<<53 {
						row.Fields[name] = json.RawMessage(strconv.Quote(string(value)))
					}
				}
			}
		}
	}
	if len(result.Rows) == 0 {
		reply["state"] = "checked_empty"
	}
	page := func(count int) (int, int) { return min(int(offset), count), min(int(offset+limit), count) }
	setTotal := func(n int) {
		reply["total"] = n
		if int(offset+limit) < n {
			reply["next_offset"] = offset + limit
		}
	}
	rows := []bTrackRow{}
	if tx < 0 {
		start, end := page(len(result.Transactions))
		reply["transactions"] = result.Transactions[start:end]
		setTotal(len(result.Transactions))
		for _, r := range result.Rows {
			if r.Tx == nil {
				rows = append(rows, r)
			}
		}
	} else {
		at := sort.Search(len(result.Transactions), func(i int) bool { return int64(result.Transactions[i].Index) >= tx })
		if at == len(result.Transactions) || int64(result.Transactions[at].Index) != tx {
			jsonError(w, 404, fmt.Errorf("no saved transaction at this position"))
			return
		}
		t := result.Transactions[at]
		reply["transaction"] = t
		if io >= 0 && (direction == "input" && io >= int64(t.Inputs) || direction == "output" && io >= int64(t.Outputs)) {
			jsonError(w, 404, fmt.Errorf("coordinate is outside this verified transaction"))
			return
		}
		if io < 0 {
			type child struct {
				Index    int         `json:"index"`
				Rows     []bTrackRow `json:"rows"`
				RowCount int         `json:"row_count"`
			}
			children := func(count int) []child {
				start, end := page(count)
				out := make([]child, end-start)
				for i := range out {
					out[i] = child{Index: start + i, Rows: []bTrackRow{}}
				}
				return out
			}
			inputs, outputs := children(t.Inputs), children(t.Outputs)
			for _, r := range result.Rows {
				if r.Tx == nil || *r.Tx != int(tx) {
					continue
				}
				childIndex, values := r.Input, inputs
				if r.Output != nil {
					childIndex, values = r.Output, outputs
				}
				if childIndex == nil {
					rows = append(rows, r)
					continue
				}
				i := *childIndex - int(offset)
				if i >= 0 && i < len(values) {
					values[i].RowCount++
					if len(values[i].Rows) < 1 {
						values[i].Rows = append(values[i].Rows, r)
					}
				}
			}
			reply["inputs"], reply["outputs"] = inputs, outputs
			setTotal(max(t.Inputs, t.Outputs))
		} else {
			for _, r := range result.Rows {
				if r.Tx == nil || *r.Tx != int(tx) {
					continue
				}
				k := r.Input
				if direction == "output" {
					k = r.Output
				}
				if k != nil && *k == int(io) {
					rows = append(rows, r)
				}
			}
			setTotal(len(rows))
			start, end := page(len(rows))
			rows = rows[start:end]
		}
	}
	reply["rows"] = rows
	respond()
}

func (a *app) repairBTrack(w http.ResponseWriter, r *http.Request) {
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		Index     string `json:"index"`
		Revision  string `json:"revision"`
		Height    *int64 `json:"height"`
		BlockHash string `json:"block_hash"`
		Unit      string `json:"unit"`
	}
	if !indexRequestBody(w, r, &q) {
		return
	}
	if q.Height == nil || *q.Height < 0 || *q.Height > math.MaxInt32 || !recipeStoreHashValid(q.Revision) || !recipeStoreHashValid(q.Unit) || !recipeStoreHashValid(q.BlockHash) {
		jsonError(w, 400, fmt.Errorf("repair requires an exact height, block hash, unit and saved revision"))
		return
	}
	h := *q.Height
	ctx := r.Context()
	e, err := readBTrackFile(a.dataDir, q.Index, q.Revision)
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	target, err := a.bSelectedTarget(ctx, h)
	if err != nil || target.HashDisplay != q.BlockHash {
		jsonError(w, 409, fmt.Errorf("selected block changed or unavailable"))
		return
	}
	_, unit, found, err := store.Read(ctx, h, q.BlockHash)
	if !found || err == nil || unit != q.Unit {
		jsonError(w, 409, fmt.Errorf("repair requires the damaged published unit and its original digest"))
		return
	}

	prior, err := a.bTrackPrior(ctx, store, e, h)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	source := a.indexSourceBlock
	if a.indexRunSourceBlock != nil {
		source = a.indexRunSourceBlock
	}
	b, err := source(ctx, target, "transient")
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	if b.Height != h || b.Hash != q.BlockHash {
		jsonError(w, 409, fmt.Errorf("repair source identity differs"))
		return
	}
	payload, err := a.evaluateBTrackFrom(ctx, e, b, prior)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	guard := func(publish func() error) error {
		if err := a.lockSelectedHeaders051(); err != nil {
			return err
		}
		defer a.headerChainMu.RUnlock()
		target, err := a.blockHashTargetLocked(h)
		if err != nil {
			return err
		}
		if target.HashDisplay != q.BlockHash {
			return fmt.Errorf("selected block changed")
		}
		recipeRegistryMu.Lock()
		defer recipeRegistryMu.Unlock()
		if _, err = readBTrackFile(a.dataDir, q.Index, q.Revision); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return publish()
	}
	if err = store.Repair(ctx, h, q.BlockHash, q.Unit, payload, prior.guard(ctx, store, h, guard)); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"state": "repaired", "index": q.Index, "revision": q.Revision, "height": h, "block_hash": q.BlockHash, "unit": q.Unit})
}
