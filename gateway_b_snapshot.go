package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type bSnapshotChoice struct {
	Name  string `json:"name"`
	Mode  string `json:"mode"`
	Field string `json:"field,omitempty"`
}

// Inspect the paths that led to each collected result, including branches of
// previous collections. Never infer a live set from a name or a shared root.
func (e bTrackEntry) walkCollectionPaths(visit func(string, []string), writer func([]string, []string)) error {
	var path []string
	saved := map[string][]string{}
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
			if len(w) != 2 || saved[w[1]] == nil {
				return fmt.Errorf("invalid branch")
			}
			path = saved[w[1]]
		case "collect":
			if len(w) == 2 || len(w) == 4 && w[2] == "field" {
				// Cap the slice so a later branch cannot overwrite this path.
				saved[w[1]] = path[:len(path):len(path)]
				published := saved[w[1]]
				if len(w) == 4 {
					// Branches resume the stream, only this vial projects a field.
					published = append(published, "field "+w[3])
				}
				visit(w[1], published)
			}
		default:
			path = append(path, strings.Join(w, " "))
			if writer != nil && w[0] == "memory" && len(w) >= 5 && w[2] != "lookup" {
				writer(w, path)
			}
		}
	}
	return nil
}

// Only a whole, unfiltered output stream with spend removal can establish
// a live set. The old transaction source had an explicit outputs step.
func bLiveOutputMode(path []string) string {
	if len(path) < 2 {
		return ""
	}
	var allocation []string
	if path[0] == "ingredient decoded_tx" && len(path) == 2 {
		switch path[1] {
		case "ledger utxo":
			return "utxo"
		case "ledger addresses":
			return "addresses"
		case "ledger sat_ranges":
			return "sat_ranges"
		}
		if !strings.HasPrefix(path[1], "ledger sat_ranges ") {
			return ""
		}
		allocation = strings.Fields(strings.TrimPrefix(path[1], "ledger sat_ranges "))
	} else {
		switch {
		case path[0] == "ingredient decoded_output":
			path = path[1:]
		case path[0] == "ingredient decoded_tx" && path[1] == "outputs":
			path = path[2:]
		default:
			return ""
		}
		if len(path) == 1 && path[0] == "remove_spent" {
			return "utxo"
		}
		if len(path) != 2 || path[1] != "remove_spent" {
			return ""
		}
		if path[0] == "derive_address" {
			return "addresses"
		}
		if !strings.HasPrefix(path[0], "assign_ranges ") {
			return ""
		}
		allocation = strings.Fields(strings.TrimPrefix(path[0], "assign_ranges "))
	}
	if len(allocation) != 3 {
		return ""
	}
	for _, direction := range allocation {
		if direction != "first" && direction != "last" {
			return ""
		}
	}
	return "sat_ranges"
}

func (e bTrackEntry) snapshotChoices() []bSnapshotChoice {
	if e.State == nil || !e.State.Keyed || !e.State.Ledger || e.State.Origin != 0 {
		return nil
	}
	var out []bSnapshotChoice
	err := e.walkCollectionPaths(func(name string, path []string) {
		var field string
		if len(path) > 0 && strings.HasPrefix(path[len(path)-1], "field ") {
			field = strings.TrimPrefix(path[len(path)-1], "field ")
			path = path[:len(path)-1]
		}
		mode := bLiveOutputMode(path)
		if mode == "" {
			return
		}
		switch field {
		case "", "outpoint", "txid", "vout", "height", "value_sats", "tx_index", "coinbase", "script_pubkey", "state":
		case "address":
			if mode != "addresses" {
				return
			}
		case "ranges":
			if mode != "sat_ranges" {
				return
			}
		default:
			return
		}
		out = append(out, bSnapshotChoice{Name: name, Mode: mode, Field: field})
	}, nil)
	if err != nil {
		return nil
	}
	return out
}

// A cursor is scoped to an immutable result and bottle. It carries no coin
// data and cannot be reused after switching checkpoints or projections.
func bSnapshotCursor(unit, name, key string) string {
	raw, _ := hex.DecodeString(key)
	digest := recipeStoreHash([]byte(unit + "\n" + name + "\n" + key))
	return base64.RawURLEncoding.EncodeToString(raw) + "." + digest
}
func bSnapshotAfter(unit, name, cursor string) (string, error) {
	if cursor == "" {
		return "", nil
	}
	encoded, _, _ := strings.Cut(cursor, ".")
	if len(encoded) == 43 {
		raw, err := base64.RawURLEncoding.DecodeString(encoded)
		if err == nil && len(raw) == 32 {
			key := hex.EncodeToString(raw)
			if bSnapshotCursor(unit, name, key) == cursor {
				return key, nil
			}
		}
	}
	return "", fmt.Errorf("snapshot changed or cursor is invalid. Reopen the snapshot")
}

type bSnapshotPage struct {
	Coins []map[string]json.RawMessage `json:"coins"`
	Next  string                       `json:"next,omitempty"`
}

func (s *bTrackStore) snapshotPage(ctx context.Context, root, unit string, choice bSnapshotChoice, after string, limit int) (bSnapshotPage, error) {
	page := bSnapshotPage{Coins: []map[string]json.RawMessage{}}
	tree, err := s.keyedTree(ctx, root)
	if err != nil {
		return page, err
	}
	stop := errors.New("page complete")
	scanned, size, last := 0, 0, ""
	// Counts and First occurrences share the tree. Bound work even when
	// thousands of those keys occur between two live outputs.
	err = tree.walkAfter(after, func(kv ordinalKV) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(page.Coins) >= limit || scanned >= 1024 || size >= 2<<20 {
			page.Next = bSnapshotCursor(unit, choice.Name, last)
			return stop
		}
		scanned++
		last = kv.Key
		size += len(kv.Value)
		if len(kv.Value) == 0 || kv.Value[0] != '{' {
			return nil
		}
		var coin map[string]json.RawMessage
		var point string
		if json.Unmarshal(kv.Value, &coin) != nil {
			return fmt.Errorf("invalid saved checkpoint value")
		}
		// Other keyed processes may store objects (for example commitments).
		if json.Unmarshal(coin["outpoint"], &point) != nil || recipeStoreHash([]byte("coin/"+point)) != kv.Key {
			return nil
		}
		if string(coin["state"]) != "\"unspent\"" {
			return fmt.Errorf("invalid saved unspent output")
		}
		txid, vout, err := recipeUTXOOutpoint(point)
		if err != nil || string(coin["txid"]) != fmt.Sprintf("%q", txid) || string(coin["vout"]) != fmt.Sprint(vout) {
			return fmt.Errorf("saved output identity differs")
		}
		fields := map[string]json.RawMessage{}
		if choice.Field != "" {
			if coin[choice.Field] == nil {
				return fmt.Errorf("saved output lacks %s", choice.Field)
			}
			fields[choice.Field] = coin[choice.Field]
		} else {
			for _, key := range []string{"outpoint", "txid", "vout", "value_sats", "height", "tx_index", "coinbase", "script_pubkey", "state"} {
				if coin[key] != nil {
					fields[key] = coin[key]
				}
			}
			if choice.Mode == "addresses" {
				fields["address"] = coin["address"]
			}
			if choice.Mode == "sat_ranges" {
				fields["ranges"] = coin["ranges"]
			}
		}
		page.Coins = append(page.Coins, fields)
		return nil
	})
	if errors.Is(err, stop) {
		err = nil
	}
	return page, err
}
