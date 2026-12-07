package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Source IDs belong to the saved Bitcoin row. Protocol payloads may have
// a field named txid that refers to an entirely different transaction.
const bSourceTxID = "@source_txid"

var bLookupField = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]{0,63}$")

func lookupScalar(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" || raw[0] == '{' || raw[0] == '[' {
		return "", false
	}
	if raw[0] == '"' {
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err == nil
	}
	return string(raw), true // keep exact decimal digits and boolean spelling
}

func bLookupRowIdentity(r bTrackResult, i int) (bLookupMatch, error) {
	row := r.Rows[i]
	m := bLookupMatch{Height: r.Height, Hash: r.Hash, Row: i, TxIndex: row.Tx, InputIndex: row.Input, OutputIndex: row.Output, ItemIndex: row.Item}
	m.TxID, _ = lookupScalar(row.Fields["txid"])
	if token := row.Fields["token_index"]; len(token) > 0 && string(token) != "null" {
		if json.Unmarshal(token, &m.TokenIndex) != nil || m.TokenIndex == nil || *m.TokenIndex < 0 {
			return m, fmt.Errorf("invalid token index at height %d", r.Height)
		}
	}

	if raw := row.Fields["occurrence_index"]; r.Kind == "alchemy" && len(raw) > 0 && string(raw) != "null" {
		if json.Unmarshal(raw, &m.OccurrenceIndex) != nil || m.OccurrenceIndex == nil || *m.OccurrenceIndex < 0 {
			return m, fmt.Errorf("invalid occurrence index at height %d", r.Height)
		}
	}
	return m, nil
}

func (m *bLookupMatch) preview() {
	if len(m.Value) > 4096 {
		cut := 4096
		for !utf8.RuneStart(m.Value[cut]) {
			cut--
		}
		m.Value = strings.Clone(m.Value[:cut])
		m.Truncated = true
	}

}

func visitLookupValues(ctx context.Context, q bLookupQuery, r bTrackResult, visit func(bLookupMatch) error) error {
	if q.Distinct == bDistinctTransaction {
		return visitBLookupTransactions(ctx, q.Bottle, r, visit)
	}
	for i, row := range r.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, _ := lookupScalar(row.Fields["bottle"])
		if name != q.Bottle {
			continue
		}
		m, err := bLookupRowIdentity(r, i)
		if err != nil {
			return err
		}
		if q.Field == bSourceTxID {
			if row.Tx == nil || *row.Tx < 0 {
				continue
			}
			if *row.Tx < len(r.Transactions) {
				tx := r.Transactions[*row.Tx]
				if tx.Index != *row.Tx || m.TxID != "" && m.TxID != tx.ID {
					return fmt.Errorf("inconsistent source transaction at block %d", r.Height)
				}
				m.TxID = tx.ID
			}
			if recipeStoreHashValid(m.TxID) {
				m.Value = m.TxID
				if err := visit(m); err != nil {
					return err
				}
			}
			continue
		}
		value, ok := lookupScalar(row.Fields["value"])
		if !ok {
			continue
		}
		if q.Field != "" {
			var record map[string]json.RawMessage
			if strings.HasPrefix(strings.TrimSpace(value), "{") {
				if json.Unmarshal([]byte(value), &record) != nil {
					record = nil
				}
			}
			value, ok = lookupScalar(record[q.Field])
			if !ok && q.Field == "txid" {
				if m.TxID != "" {
					value, ok = m.TxID, true
				} else if raw := record["transactions"]; len(raw) > 0 && raw[0] == '[' {
					// Legacy decoded blocks may include transaction IDs. Stored Bitcoin
					// structs without them can't be assumed to carry derived hashes.
					var txs []struct {
						ID string `json:"txid"`
					}
					if json.Unmarshal(raw, &txs) != nil {
						continue
					}
					for idx, tx := range txs {
						if !recipeStoreHashValid(tx.ID) {
							continue
						}
						n := idx
						m.TxIndex = &n
						m.TxID = tx.ID
						m.Value = tx.ID
						if err := visit(m); err != nil {
							return err
						}
					}
					continue
				}
			}
			if !ok {
				continue
			}
		}
		m.Value = value
		if err := visit(m); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) lookupBTrack(ctx context.Context, q bLookupQuery) (bLookupResult, error) {
	var empty bLookupResult
	if q.Distinct != "" && !q.validDistinct() {
		return empty, errBLookupDistinct
	}
	if q.Limit == 0 {
		q.Limit = 40
	}
	if q.Snapshot != "" && !recipeStoreHashValid(q.Snapshot) || !recipeStoreHashValid(q.Revision) || !bLookupField.MatchString(q.Bottle) || q.Field != "" && q.Field != bSourceTxID && !bLookupField.MatchString(q.Field) || q.Limit < 1 || q.Limit > 200 || q.Offset < 0 || len(q.Value) > 64<<10 || !utf8.ValidString(q.Value) {
		return empty, fmt.Errorf("choose a saved revision, collection and valid lookup parameters")
	}
	results, err := a.lookupBPages(ctx, q, []string{q.Bottle})
	if err != nil {
		return empty, err
	}
	return results[0], nil
}

func (q bLookupQuery) validateGroup(bottles []string) error {
	if !q.validDistinct() || q.Position != nil || q.Snapshot != "" || q.Offset != 0 || len(bottles) < 2 || len(bottles) > 12 || !readableBTrackID(q.Index) || !recipeStoreHashValid(q.Revision) || q.Limit < 0 || q.Limit > 200 || q.From < -1 || q.To < -1 || q.From > 2147483647 || q.To > 2147483647 || q.To >= 0 && q.From > q.To {
		return fmt.Errorf("choose 2 to 12 collections and one exact source transaction without pagination")
	}
	seen := make(map[string]bool, len(bottles))
	for _, name := range bottles {
		if !bLookupField.MatchString(name) || seen[name] {
			return fmt.Errorf("choose distinct collection names")
		}
		seen[name] = true
	}
	return nil
}

func (a *app) lookupBTransactionGroup(ctx context.Context, q bLookupQuery, bottles []string) ([]bLookupResult, error) {
	if err := q.validateGroup(bottles); err != nil {
		return nil, err
	}
	if q.Limit == 0 {
		q.Limit = 40
	}
	return a.lookupBPages(ctx, q, bottles)
}

// A group is one selected-chain scan. Sidecars, counts, limits, and snapshot
// identities stay per collection so a later single-collection page can resume.
func (a *app) lookupBPages(ctx context.Context, q bLookupQuery, bottles []string) ([]bLookupResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e, err := readBTrackFile(a.dataDir, q.Index, q.Revision)
	if err != nil {
		return nil, err
	}
	if e.Kind != "alchemy" {
		return nil, fmt.Errorf("choose an Alchemy collection")
	}
	declared := make(map[string]bool)
	for _, line := range strings.Split(e.Recipe, "\n") {
		args := strings.Fields(line)
		if len(args) >= 2 && args[0] == "collect" {
			declared[args[1]] = true
		}
	}
	queries := make([]bLookupQuery, len(bottles))
	results := make([]bLookupResult, len(bottles))
	for i, name := range bottles {
		if !declared[name] {
			return nil, fmt.Errorf("unknown collection %q", name)
		}
		queries[i] = q
		queries[i].Bottle = name
		results[i].Matches = []bLookupMatch{}
	}
	if q.Position != nil {
		results[0], err = a.lookupBPosition(ctx, e, q)
		return results, err
	}
	// Bind the source slots in height order, not pack offsets or cache checksums.
	slots := sha256.New()
	var coordinate [8 + 64 + 64]byte
	coverage, err := a.scanBLookupPacks(ctx, e, q.From, q.To, func(p bTrackPackIndex, s *bTrackStore, first, last int64) error {
		reader := bLookupReader{store: s, entry: e, pack: p}
		counts, err := reader.counts(ctx, queries, first, last)
		if err != nil {
			return err
		}
		for j, count := range counts {
			if count.built {
				results[j].Built++
			}
			results[j].digestPages += count.digestPages
			results[j].FieldPresent = results[j].FieldPresent || count.Present
		}
		for h := first; h <= last; h++ {
			i := h - p.First
			slot := p.Slots[i]
			if slot == nil {
				continue
			}
			binary.LittleEndian.PutUint64(coordinate[:8], uint64(h))
			copy(coordinate[8:72], slot.BlockHash)
			copy(coordinate[72:], slot.Unit)
			slots.Write(coordinate[:])
			for j, query := range queries {
				n := counts[j].Rows[i]
				if n == 0 {
					continue
				}
				result := &results[j]
				if result.Total+n > query.Offset && len(result.Matches) < query.Limit {
					r, err := reader.read(ctx, int(i))
					if err != nil {
						return err
					}
					seen := 0
					err = visitLookupValues(ctx, query, r, func(m bLookupMatch) error {
						if !query.List && m.Value != query.Value {
							return nil
						}
						if result.Total+seen >= query.Offset && len(result.Matches) < query.Limit {
							if query.Distinct == bDistinctTransaction {
								m.Unit = slot.Unit
							}
							m.preview()
							result.Matches = append(result.Matches, m)
						}
						seen++
						return nil
					})
					if err != nil {
						return err
					}
					if seen != n {
						return fmt.Errorf("saved lookup index differs from source at height %d", r.Height)
					}
				}
				result.Total += n
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	digest := slots.Sum(nil)
	for i, query := range queries {
		result := &results[i]
		result.From, result.To = coverage.From, coverage.To
		result.Covered, result.Missing, result.FirstMissing = coverage.Covered, coverage.Missing, coverage.FirstMissing
		result.Snapshot = indexDigest([]any{"b-lookup-snapshot-v1", query.Index, query.Revision, query.Bottle,
			query.indexField(), query.List, query.Value, query.From, query.To, result.From, result.To, digest})
		if query.Snapshot != "" && query.Snapshot != result.Snapshot {
			return nil, fmt.Errorf("saved lookup changed, restart from the first page")
		}
		result.Distinct = query.Distinct
	}
	return results, nil
}

func (a *app) handleBLookup(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		jsonError(w, 400, fmt.Errorf("invalid lookup query"))
		return
	}
	for k, v := range q {
		switch k {
		case "index", "revision", "bottle", "field", "value", "from", "to", "limit", "offset", "snapshot", "distinct", "position_height", "position_tx", "position_hash", "position_txid", "position_unit":
		default:
			jsonError(w, 400, fmt.Errorf("unknown lookup parameter %q", k))
			return
		}
		if len(v) != 1 && k != "bottle" {
			jsonError(w, 400, fmt.Errorf("one %s required", k))
			return
		}
	}
	if q.Has("snapshot") && !recipeStoreHashValid(q.Get("snapshot")) {
		jsonError(w, 400, fmt.Errorf("invalid lookup snapshot"))
		return
	}
	query := bLookupQuery{Distinct: q.Get("distinct"), Snapshot: q.Get("snapshot"), Index: q.Get("index"), Revision: q.Get("revision"), Bottle: q.Get("bottle"), Field: q.Get("field"), Value: q.Get("value"), List: !q.Has("value")}
	query.Position, err = parseBLookupPosition(q)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	if q.Has("distinct") && !query.validDistinct() {
		jsonError(w, 400, errBLookupDistinct)
		return
	}
	for _, key := range []string{"from", "to", "limit", "offset"} {
		n, err := bBrowserNumber(q, key, -1)
		if err != nil {
			jsonError(w, 400, err)
			return
		}
		switch key {
		case "from":
			query.From = n
		case "to":
			query.To = n
		case "limit":
			if n != -1 && (n < 1 || n > 200) {
				jsonError(w, 400, fmt.Errorf("limit must be 1 to 200"))
				return
			}
			query.Limit = int(max(int64(0), n))
		case "offset":
			query.Offset = int(max(int64(0), n))
		}
	}
	if bottles := q["bottle"]; len(bottles) > 1 {
		if err := query.validateGroup(bottles); err != nil {
			jsonError(w, 400, err)
			return
		}
		results, err := a.lookupBTransactionGroup(r.Context(), query, bottles)
		if err != nil {
			jsonError(w, 409, err)
			return
		}
		rows := make([]map[string]any, len(results))
		for i, result := range results {
			rows[i] = map[string]any{"bottle": bottles[i], "result": result}
		}
		writeJSON(w, map[string]any{"index": query.Index, "revision": query.Revision, "results": rows})
		return
	}
	result, err := a.lookupBTrack(r.Context(), query)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}
