package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A holder snapshot requires every change. A filtered projection, scalar
// column or one of several different writes cannot establish the final value.
type bBalanceChoice struct {
	Name, Mode string
	Keys       []string
}

func (e bTrackEntry) balanceChoice(name string) (bBalanceChoice, error) {
	var none bBalanceChoice
	if name == "" || e.Kind != "alchemy" || e.State == nil || !e.State.Keyed {
		return none, fmt.Errorf("select a saved, stateful collection")
	}
	var path []string
	saved := map[string][]string{}
	writers := map[string]map[string]bool{}
	for _, line := range strings.Split(e.Recipe, "\n") {
		w := strings.Fields(line)
		if len(w) == 0 {
			continue
		}
		switch w[0] {
		case "blocks", "state", "source":
			continue
		case "ingredient":
			path = []string{strings.Join(w, " ")}
		case "branch":
			if len(w) != 2 {
				return none, fmt.Errorf("invalid branch")
			}
			path = saved[w[1]]
		case "collect":
			if len(w) == 2 {
				saved[w[1]] = append([]string(nil), path...)
			}
		default:
			path = append(path, strings.Join(w, " "))
			if w[0] == "memory" && len(w) >= 5 && w[2] != "lookup" {
				if writers[w[1]] == nil {
					writers[w[1]] = map[string]bool{}
				}
				writers[w[1]][strings.Join(path, "\n")] = true
			}
		}
	}
	p := saved[name]
	if len(p) == 2 && p[0] == "ingredient decoded_tx" && e.State.Origin == 0 {
		switch p[1] {
		case "track brc20_balances":
			return bBalanceChoice{name, "brc20", []string{"ticker", "script_pubkey"}}, nil
		case "ledger addresses":
			return bBalanceChoice{name, "addresses", []string{"address"}}, nil
		}
	}
	if len(p) > 1 {
		w := strings.Fields(p[len(p)-1])
		if len(w) >= 5 && w[0] == "memory" && w[2] != "lookup" && len(writers[w[1]]) == 1 {
			return bBalanceChoice{name, "memory", strings.Split(w[3], ",")}, nil
		}
	}
	return none, fmt.Errorf("select whole, unfiltered balance changes, address UTXOs or the sole write to a Memory store")
}

type bBalanceRow struct {
	Outputs   int64    `json:"outputs,omitempty"`
	Key       []string `json:"key"`
	Total     string   `json:"total"`
	Available string   `json:"available,omitempty"`
	Reserved  string   `json:"reserved,omitempty"`
	Address   string   `json:"address,omitempty"`
	Changed   int64    `json:"changed"`
}

type bBalanceSweep struct {
	Holdings                        *bHoldingsScan
	Pin, Hash, Parent, Unit, Filter string
	Next, Changes                   int64
	Choice                          bBalanceChoice
	Holders                         map[string]bBalanceRow
	Sorted                          []string
	Offset, Bytes                   int
	expires                         time.Time
	idleTimer                       *time.Timer
}

var bBalanceDecimal = regexp.MustCompile("^(0|[1-9][0-9]{0,19})([.][0-9]{1,18})?$")

func bBalanceString(v json.RawMessage) (string, error) {
	if len(v) == 0 || string(v) == "null" {
		return "", fmt.Errorf("missing saved value")
	}
	if v[0] == '"' {
		var s string
		err := json.Unmarshal(v, &s)
		return s, err
	}
	if v[0] == '[' || v[0] == '{' {
		return "", fmt.Errorf("expected a scalar balance field")
	}
	return string(v), nil
}
func (b *bBalanceSweep) change(raw json.RawMessage, h int64) error {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return fmt.Errorf("expected a whole collected record")
	}
	var rec map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &rec) != nil {
		return fmt.Errorf("invalid balance record")
	}
	if b.Choice.Mode == "memory" {
		switch string(rec["memory_applied"]) {
		case "false":
			return nil
		case "true":
		default:
			return fmt.Errorf("missing write status")
		}
	}
	row := bBalanceRow{Changed: h}
	for _, k := range b.Choice.Keys {
		part, err := bBalanceString(rec[k])
		if err != nil {
			return fmt.Errorf("invalid key %s", k)
		}
		row.Key = append(row.Key, part)
	}
	if b.Filter != "" && row.Key[0] != b.Filter {
		return nil
	}
	encoded, _ := json.Marshal(row.Key)
	key := string(encoded)
	if len(key) > 64<<10 {
		return fmt.Errorf("balance key exceeds display limit")
	}
	old, exists := b.Holders[key]
	switch b.Choice.Mode {
	case "brc20":
		var values [3]*big.Rat
		for i, k := range []string{"available", "reserved", "total"} {
			v, err := bBalanceString(rec[k])
			if err != nil || !bBalanceDecimal.MatchString(v) {
				return fmt.Errorf("invalid %s", k)
			}
			values[i], _ = new(big.Rat).SetString(v)
			switch i {
			case 0:
				row.Available = v
			case 1:
				row.Reserved = v
			case 2:
				row.Total = v
			}
		}
		if values[0].Add(values[0], values[1]).Cmp(values[2]) != 0 {
			return fmt.Errorf("inconsistent available and reserved amounts")
		}
		if err := json.Unmarshal(rec["address"], &row.Address); err != nil || len(row.Address) > 512 {
			return fmt.Errorf("invalid address")
		}
	case "memory":
		before, err := bBalanceString(rec["memory_before"])
		if err != nil || exists && before != old.Total || !exists && before != "0" {
			return fmt.Errorf("missing earlier memory change")
		}
		after, err := bBalanceString(rec["memory_after"])
		if err != nil {
			return err
		}
		value, err := strconv.ParseUint(after, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid saved memory value")
		}
		row.Total = strconv.FormatUint(value, 10)
	case "addresses":
		var amount int64
		if row.Key[0] == "" || string(rec["value_sats"]) == "null" || json.Unmarshal(rec["value_sats"], &amount) != nil || amount < 0 || amount > 2100000000000000 {
			return fmt.Errorf("invalid address change")
		}
		previous, _ := strconv.ParseInt(old.Total, 10, 64)
		event, _ := bBalanceString(rec["event"])
		switch event {
		case "create":
			previous += amount
		case "spend", "overwrite":
			previous -= amount
		default:
			return fmt.Errorf("unrecognized address change")
		}
		if previous < 0 || previous > 2100000000000000 {
			return fmt.Errorf("inconsistent address balance")
		}
		row.Total = strconv.FormatInt(previous, 10)
	}
	if !exists {
		b.Bytes += 2*len(key) + len(row.Address) + 400
	}
	if b.Bytes > 96<<20 {
		return fmt.Errorf("balance snapshot exceeds the in-memory limit. Filter by key or choose an earlier height")
	}
	b.Holders[key] = row
	b.Changes++
	return nil
}

// A sweep is never exposed until all saved units, including blocks without
// changes, have been checked against selected headers and the predecessor chain.
func (b *bBalanceSweep) consume(ctx context.Context, e bTrackEntry, raw json.RawMessage, anchor recipeCoverageAnchor, unit string) error {
	h, hash := anchor.Height, anchor.BlockHash
	r := bTrackResult{Height: -1}
	if json.Unmarshal(raw, &r) != nil || r.Height != h || r.Hash != hash || r.Index != e.ID || r.Revision != e.Revision || r.Kind != e.Kind || !maps.Equal(r.Schema, e.Schema) || r.Rows == nil {
		return fmt.Errorf("saved result identity or schema differs")
	}
	if err := e.validateCheckpoint(r.Checkpoint, h); err != nil {
		return err
	}
	if b.Parent != r.Checkpoint.ParentHash || b.Unit != r.Checkpoint.ParentUnit {
		return fmt.Errorf("checkpoint history is incomplete or stale")
	}
	heightJSON, hashJSON := strconv.FormatInt(h, 10), strconv.Quote(hash)
	for _, row := range r.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		var name string
		if json.Unmarshal(row.Fields["bottle"], &name) != nil || name == "" {
			return fmt.Errorf("missing collection identity")
		}
		if string(row.Fields["height"]) != heightJSON || string(row.Fields["block_hash"]) != hashJSON || len(row.Fields) != len(e.Schema) {
			return fmt.Errorf("invalid saved row coordinates or schema")
		}
		for field := range e.Schema {
			if len(row.Fields[field]) == 0 {
				return fmt.Errorf("missing saved field %q", field)
			}
		}
		for _, coord := range [...]struct {
			name     string
			position *int
		}{
			{"tx_index", row.Tx}, {"input_index", row.Input}, {"output_index", row.Output}, {"item_index", row.Item},
		} {
			expected := "null"
			if coord.position != nil {
				expected = strconv.Itoa(*coord.position)
			}
			if coord.position != nil && *coord.position < 0 || string(row.Fields[coord.name]) != expected {
				return fmt.Errorf("invalid saved %s", coord.name)
			}
		}
		if b.Holdings != nil || name != b.Choice.Name {
			continue
		}
		if err := b.change(row.Fields["value"], h); err != nil {
			return err
		}
	}
	if b.Holdings != nil {
		b.Holdings.Root = r.Checkpoint.Root
	}
	b.Next, b.Parent, b.Unit = h+1, hash, unit
	return nil
}

// verifyBTrackHistory checks a pinned stateful checkpoint from its declared
// origin. No output is selected, so the shared sweep verifies the units and
// parent links without replaying balance changes or walking the state tree.
func (a *app) verifyBTrackHistory(ctx context.Context, s *bTrackStore, e bTrackEntry, to int64, hash, unit string) error {
	if e.State == nil || e.State.Origin < 0 || to < e.State.Origin || to > 2147483647 || !recipeStoreHashValid(hash) || !recipeStoreHashValid(unit) {
		return fmt.Errorf("invalid checkpoint history request")
	}
	b := bBalanceSweep{Next: e.State.Origin}
	for b.Next <= to {
		if err := b.advance(ctx, a, s, e, to); err != nil {
			return err
		}
	}
	if b.Parent != hash || b.Unit != unit {
		return fmt.Errorf("saved checkpoint changed at block %d", to)
	}
	if selected, err := a.bTrackHeader(to); err != nil || selected != hash {
		return fmt.Errorf("selected header changed at block %d", to)
	}
	return ctx.Err()
}

func (b *bBalanceSweep) advance(ctx context.Context, a *app, s *bTrackStore, e bTrackEntry, to int64) error {
	deadline := time.Now().Add(500 * time.Millisecond)
	for n := 0; b.Next <= to && n < 128; n++ {
		first := bTrackFirst(b.Next)
		lock := s.groupLock(first)
		lock.RLock()
		index, _, err := s.readLockedIndex(ctx, first)
		lock.RUnlock()
		if err != nil {
			return err
		}
		last := min(to, first+bTrackPackHeights-1)
		// Recheck the preceding header under the same selection lock. This
		// also binds a continued cursor to the earlier verified chain.
		prior := b.Next - 1
		if b.Next == e.State.Origin {
			prior = -1
		}
		if err = a.checkBLookupPack(ctx, index, b.Next, last, prior, b.Parent); err != nil {
			return err
		}
		for h := b.Next; h <= last; h++ {
			slot := index.Slots[h-first]
			if slot == nil {
				return fmt.Errorf("missing saved history at block %d", h)
			}
			anchor := recipeCoverageAnchor{Height: h, BlockHash: slot.BlockHash}
			lock.RLock()
			raw, err := s.readResult(ctx, anchor.Height, slot)
			lock.RUnlock()
			if err == nil {
				err = b.consume(ctx, e, raw, anchor, slot.Unit)
			}
			if err != nil {
				return fmt.Errorf("block %d: %w", anchor.Height, err)
			}
			if time.Now().After(deadline) && b.Next <= to {
				return nil
			}
		}
	}
	if b.Next > to && b.Sorted == nil {
		if b.Holdings != nil {
			tree, err := s.keyedTree(ctx, b.Holdings.Root)
			if err != nil {
				return err
			}
			return b.walkHoldings(ctx, tree, to, deadline)
		}
		b.Sorted = make([]string, 0, len(b.Holders))
		for k := range b.Holders {
			b.Sorted = append(b.Sorted, k)
		}
		sort.Strings(b.Sorted)
	}
	return nil
}

// Opaque, single-use cursors keep large sweeps out of URLs. Limit both idle
// and in-flight scans. No temporary files or user profile writes are needed.
var bBalanceSessions = struct {
	sync.Mutex
	items map[string]*bBalanceSweep
}{items: map[string]*bBalanceSweep{}}
var bBalanceWorkers = make(chan struct{}, 2)

func bBalanceTake(cursor, pin string) (*bBalanceSweep, error) {
	bBalanceSessions.Lock()
	defer bBalanceSessions.Unlock()
	b := bBalanceSessions.items[cursor]
	if b == nil || b.Pin != pin {
		return nil, fmt.Errorf("balance snapshot changed or expired. Reopen balances")
	}
	delete(bBalanceSessions.items, cursor)
	b.idleTimer.Stop()
	b.idleTimer = nil
	if !time.Now().Before(b.expires) {
		return nil, fmt.Errorf("balance snapshot expired. Reopen balances")
	}
	return b, nil
}
func bBalanceKeep(b *bBalanceSweep) string {
	var nonce [24]byte
	rand.Read(nonce[:])
	token := hex.EncodeToString(nonce[:])
	bBalanceSessions.Lock()
	if len(bBalanceSessions.items) >= 2 {
		var oldest string
		for key, item := range bBalanceSessions.items {
			if oldest == "" || item.expires.Before(bBalanceSessions.items[oldest].expires) {
				oldest = key
			}
		}
		bBalanceSessions.items[oldest].idleTimer.Stop()
		delete(bBalanceSessions.items, oldest)
	}
	b.expires = time.Now().Add(3 * time.Minute)
	b.idleTimer = time.AfterFunc(time.Until(b.expires), func() { bBalanceSessions.Lock(); delete(bBalanceSessions.items, token); bBalanceSessions.Unlock() })
	bBalanceSessions.items[token] = b
	bBalanceSessions.Unlock()
	return token
}

func (a *app) handleBBalances(w http.ResponseWriter, r *http.Request) {
	a.handleBSavedBalances(w, r, false)
}

func (a *app) handleBSavedBalances(w http.ResponseWriter, r *http.Request, holdings bool) {
	w.Header().Set("Cache-Control", "no-store")
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	for k, v := range q {
		switch k {
		case "index", "revision", "collection", "height", "cursor", "limit", "key", "offset":
		default:
			jsonError(w, 400, fmt.Errorf("unknown field %s", k))
			return
		}
		if len(v) != 1 {
			jsonError(w, 400, fmt.Errorf("one %s required", k))
			return
		}
	}
	h, err := bBrowserNumber(q, "height", -1)
	if err != nil || h < 0 || q.Get("revision") == "" {
		jsonError(w, 400, fmt.Errorf("select a revision and block height"))
		return
	}
	limit, err := bBrowserNumber(q, "limit", 50)
	if err != nil || limit < 1 || limit > 200 {
		jsonError(w, 400, fmt.Errorf("limit must be 1 to 200"))
		return
	}
	offset, err := bBrowserNumber(q, "offset", -1)
	if err != nil || q.Has("offset") && (offset < 0 || q.Get("cursor") == "") {
		jsonError(w, 400, fmt.Errorf("a page offset requires a verified balance cursor"))
		return
	}
	e, err := readBTrackFile(a.dataDir, q.Get("index"), q.Get("revision"))
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	choice, err := e.balanceChoice(q.Get("collection"))
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	if holdings && (choice.Mode != "addresses" || !e.State.Ledger) {
		jsonError(w, 400, fmt.Errorf("select a complete address ledger for unspent holdings"))
		return
	}
	if h < e.State.Origin {
		jsonError(w, 409, fmt.Errorf("state starts at block %d", e.State.Origin))
		return
	}
	select {
	case bBalanceWorkers <- struct{}{}:
		defer func() { <-bBalanceWorkers }()
	default:
		jsonError(w, 429, fmt.Errorf("another snapshot is running. Try again"))
		return
	}
	ctx := r.Context()
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	hash, err := a.bTrackHeader(h)
	if err != nil {
		jsonError(w, 409, fmt.Errorf("selected header unavailable at block %d", h))
		return
	}
	first := bTrackFirst(h)
	lock := s.groupLock(first)
	lock.RLock()
	idx, _, err := s.readLockedIndex(ctx, first)
	lock.RUnlock()
	slot := idx.Slots[h-first]
	if err != nil || slot == nil || slot.BlockHash != hash {
		jsonError(w, 409, fmt.Errorf("saved history is missing or stale at block %d", h))
		return
	}
	filter := q.Get("key")
	if len(filter) > 4096 {
		jsonError(w, 400, fmt.Errorf("balance filter exceeds 4096 bytes"))
		return
	}
	pin := indexDigest([]any{s.dir, e.Revision, choice.Name, h, hash, slot.Unit, filter, holdings})
	var b *bBalanceSweep
	if q.Has("cursor") {
		b, err = bBalanceTake(q.Get("cursor"), pin)
		if err != nil {
			jsonError(w, 409, err)
			return
		}
	} else {
		b = &bBalanceSweep{Pin: pin, Hash: hash, Filter: filter, Next: e.State.Origin, Choice: choice, Holders: map[string]bBalanceRow{}}
	}
	// Only completed sweeps may reposition. Never let an offset skip
	// verification or skip changes while building the holder map.
	if offset >= 0 {
		if b.Sorted == nil || offset >= int64(len(b.Sorted)) {
			jsonError(w, 409, fmt.Errorf("balance page unavailable. Reopen balances"))
			return
		}
		b.Offset = int(offset)
	} else if b.Sorted != nil && b.Offset >= len(b.Sorted) {
		jsonError(w, 409, fmt.Errorf("no further balance page. Reopen balances"))
		return
	}
	if holdings && b.Holdings == nil {
		b.Holdings = &bHoldingsScan{}
	}
	if err = b.advance(ctx, a, s, e, h); err != nil {
		jsonError(w, 409, err)
		return
	}
	if selected, err := a.bTrackHeader(h); err != nil || selected != b.Hash || b.Next > h && b.Unit != slot.Unit {
		jsonError(w, 409, fmt.Errorf("selected checkpoint changed. Reopen balances"))
		return
	}
	reply := map[string]any{"index": e.ID, "revision": e.Revision, "collection": choice.Name, "height": h, "block_hash": hash, "origin": e.State.Origin, "checked_through": b.Next - 1, "mode": choice.Mode, "keys": choice.Keys}
	if holdings {
		reply["mode"] = "holdings"
		reply["scanned"] = b.Holdings.Scanned
	}
	if b.Sorted == nil {
		reply["state"] = "checking"
		reply["next"] = bBalanceKeep(b)
	} else {
		reply["state"] = "ready"
		reply["count"] = len(b.Sorted)
		reply["filter"] = b.Filter
		reply["changes"] = b.Changes
		reply["offset"] = b.Offset
		page := []bBalanceRow{}
		end := min(b.Offset+int(limit), len(b.Sorted))
		for _, key := range b.Sorted[b.Offset:end] {
			page = append(page, b.Holders[key])
		}
		reply["rows"] = page
		if holdings {
			rows := []map[string]any{}
			for _, row := range page {
				rows = append(rows, map[string]any{"key": row.Key, "total": row.Total, "outputs": row.Outputs})
			}
			reply["rows"] = rows
			delete(reply, "changes")
			reply["unspent_outputs"] = b.Changes
		}
		hasPrevious := b.Offset > 0
		b.Offset = end
		if hasPrevious || end < len(b.Sorted) {
			// Both directions share one single-use token, even on the last page.
			cursor := bBalanceKeep(b)
			if hasPrevious {
				reply["page_cursor"] = cursor
			}
			if end < len(b.Sorted) {
				reply["next"] = cursor
			}
		}
	}
	writeJSON(w, reply)
}
