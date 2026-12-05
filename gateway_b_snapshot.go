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

// Only a direct ledger (or a field of that ledger) represents a live set.
// In particular, filtered change reports must not reveal the unfiltered map.
func (e bTrackEntry) snapshotChoices() []bSnapshotChoice {
	if e.State == nil || !e.State.Keyed || !e.State.Ledger {
		return nil
	}
	var current bSnapshotChoice
	saved := map[string]bSnapshotChoice{}
	var out []bSnapshotChoice
	for _, line := range strings.Split(e.Recipe, "\n") {
		w := strings.Fields(line)
		if len(w) == 0 {
			continue
		}
		if len(w) != 2 && !(len(w) == 5 && w[0] == "ledger" && w[1] == "sat_ranges") {
			current = bSnapshotChoice{}
			continue
		}
		switch w[0] {
		case "ledger":
			current = bSnapshotChoice{}
			if w[1] == "utxo" || w[1] == "addresses" || w[1] == "sat_ranges" {
				current.Mode = w[1]
			}
		case "branch":
			current = saved[w[1]]
		case "field":
			switch w[1] {
			case "outpoint", "txid", "vout", "height", "value_sats", "tx_index", "coinbase", "script_pubkey", "address", "state", "ranges":
				current.Field = w[1]
			default:
				current = bSnapshotChoice{}
			}
		case "collect":
			if current.Mode != "" {
				current.Name = w[1]
				saved[current.Name] = current
				out = append(out, current)
			}
		default:
			current = bSnapshotChoice{}
		}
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
