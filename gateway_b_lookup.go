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
	e, err := readBTrackFile(a.dataDir, q.Index, q.Revision)
	if err != nil {
		return empty, err
	}
	if e.Kind != "alchemy" {
		return empty, fmt.Errorf("choose an Alchemy collection")
	}
	declared := false
	for _, line := range strings.Split(e.Recipe, "\n") {
		args := strings.Fields(line)
		if len(args) >= 2 && args[0] == "collect" && args[1] == q.Bottle {
			declared = true
			break
		}
	}
	if !declared {
		return empty, fmt.Errorf("unknown collection %q", q.Bottle)
	}
	if q.Position != nil {
		return a.lookupBPosition(ctx, e, q)
	}
	// Bind the source slots in height order, not pack offsets or cache
	// checksums. Repairs with identical content and adjacent publications
	// outside the requested range must leave existing pages usable.
	slots := sha256.New()
	var coordinate [8 + 64 + 64]byte
	total, built, present := 0, 0, false
	digestPages := 0
	matches := []bLookupMatch{}
	result, err := a.scanBLookupPacks(ctx, e, q.From, q.To, func(p bTrackPackIndex, s *bTrackStore, first, last int64) error {
		for h := first; h <= last; h++ {
			if slot := p.Slots[h-p.First]; slot != nil {
				binary.LittleEndian.PutUint64(coordinate[:8], uint64(h))
				copy(coordinate[8:72], slot.BlockHash)
				copy(coordinate[72:], slot.Unit)
				slots.Write(coordinate[:])
			}
		}
		counts, created, err := lookupPackCounts(ctx, s, e, p, q, first, last)
		if err != nil {
			return err
		}
		if created {
			built++
		}
		digestPages += counts.digestPages
		present = present || counts.Present
		for i, n := range counts.Rows {
			if n == 0 {
				continue
			}
			if total+n > q.Offset && len(matches) < q.Limit {
				r, err := readBLookupResult(ctx, e, p.First+int64(i), p.Slots[i], s)
				if err != nil {
					return err
				}
				seen := 0
				err = visitLookupValues(ctx, q, r, func(m bLookupMatch) error {
					if !q.List && m.Value != q.Value {
						return nil
					}
					if total+seen >= q.Offset && len(matches) < q.Limit {
						if q.Distinct == bDistinctTransaction {
							m.Unit = p.Slots[i].Unit
						}
						m.preview()
						matches = append(matches, m)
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
			total += n
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	// Offset and limit are deliberately excluded so the caller can page
	// the same exact search or collection with any page size.
	result.Snapshot = indexDigest([]any{"b-lookup-snapshot-v1", q.Index, q.Revision, q.Bottle,
		q.indexField(), q.List, q.Value, q.From, q.To, result.From, result.To, slots.Sum(nil)})
	if q.Snapshot != "" && q.Snapshot != result.Snapshot {
		return empty, fmt.Errorf("saved lookup changed, restart from the first page")
	}
	result.Distinct = q.Distinct
	result.digestPages = digestPages
	result.Matches, result.Total, result.Built, result.FieldPresent = matches, total, built, present
	return result, nil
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
		if len(v) != 1 {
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
	result, err := a.lookupBTrack(r.Context(), query)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}
