package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

// Keep the original sparse inventory and raw scalar representations. In
// particular a uint64 must never pass through a float64 during replay.
type bSavedFieldInput struct {
	Ingredient       string              `json:"ingredient"`
	Bottle           string              `json:"bottle"`
	Height           int64               `json:"height"`
	Hash             string              `json:"block_hash"`
	Transactions     []bTrackTransaction `json:"transactions"`
	TransactionCount int                 `json:"transaction_count,omitempty"`
	Rows             []bTrackRow         `json:"rows"`
}

// The saved recipe has already been validated by the interpreter. Prove
// directness independently instead of trusting a bottle's user-chosen name.
// Unknown operations invalidate the current path. A fresh ingredient starts
// another path. A direct branch can only refer to an earlier direct bottle.
func (e bTrackEntry) directFieldBottle(field string) string {
	if e.Kind != "alchemy" || field == "" {
		return ""
	}
	started, source := false, ""
	for _, line := range strings.Split(e.Recipe, "\n") {
		w := strings.Fields(line)
		if len(w) == 0 {
			continue
		}
		if !started {
			if len(w) != 1 || w[0] != "blocks" {
				return ""
			}
			started = true
			continue
		}
		if len(w) == 2 && w[0] == "ingredient" {
			source = w[1]
		} else if w[0] == "collect" && source != "" {
			// Only a validated, untransformed Bitcoin record can expose its
			// native children as complete columns. Never trust a parsed JSON key.
			if len(w) == 4 && w[2] == "field" && w[3] == field &&
				(strings.HasPrefix(source, "decoded_") || source == "stored_block" || source == "derived_block") {
				return w[1]
			}
			// A running suffix affects only that collection.
			if len(w) != 2 || source != field {
				continue
			}
			// The first direct collection already contains every occurrence.
			// Do not concatenate later aliases and double-count its rows.
			return w[1]
		} else {
			source = ""
		}
	}
	return ""
}

func (a *app) bSavedFieldRows(ctx context.Context, id, revision, field string, height int64, hash string) (bSavedFieldInput, error) {
	return a.bCollectionRows(ctx, id, revision, field, "", height, hash)
}

func (a *app) bCollectionRows(ctx context.Context, id, revision, field, bottle string, height int64, hash string) (bSavedFieldInput, error) {
	var empty bSavedFieldInput
	if err := bTrackCheckPoint(ctx, height, hash); err != nil {
		return empty, err
	}
	if revision == "" {
		return empty, fmt.Errorf("select an exact saved field revision")
	}
	e, err := readBTrackFile(a.dataDir, id, revision)
	if err != nil {
		return empty, err
	}
	direct := bottle == ""
	if direct {
		bottle = e.directFieldBottle(field)
	}
	if bottle == "" {
		return empty, fmt.Errorf("recipe has no direct collection for %q", field)
	}
	if selected, err := a.bTrackHeader(height); err != nil || selected != hash {
		return empty, fmt.Errorf("saved field requires the selected block at height %d", height)
	}
	store, err := openBTrackStore(a.dataDir, id, revision)
	if err != nil {
		return empty, err
	}
	raw, _, found, err := store.Read(ctx, height, hash)
	if err != nil {
		return empty, err
	}
	if !found {
		return empty, fmt.Errorf("missing saved field %q at height %d", field, height)
	}
	var result bTrackResult
	result.Height = -1 // Missing height must not accidentally match Genesis.
	if err = json.Unmarshal(raw, &result); err != nil || result.Height != height || result.Hash != hash ||
		result.Index != id || result.Revision != revision || result.Kind != e.Kind || !maps.Equal(result.Schema, e.Schema) || result.Rows == nil {
		return empty, fmt.Errorf("invalid saved field result at height %d", height)
	}
	if e.State != nil {
		if err = e.validateCheckpoint(result.Checkpoint, height); err != nil {
			return empty, err
		}
	}
	input := bSavedFieldInput{Ingredient: field, Bottle: bottle, Height: height, Hash: hash, Transactions: result.Transactions, TransactionCount: result.TransactionCount, Rows: []bTrackRow{}}
	if input.Transactions == nil {
		input.Transactions = []bTrackTransaction{}
	}
	heightJSON, hashJSON := strconv.FormatInt(height, 10), strconv.Quote(hash)
	for _, row := range result.Rows {
		if err = ctx.Err(); err != nil {
			return empty, err
		}
		var name string
		if json.Unmarshal(row.Fields["bottle"], &name) != nil || name == "" {
			return empty, fmt.Errorf("missing saved collection identity at height %d", height)
		}
		if name != bottle {
			continue
		}
		if string(row.Fields["height"]) != heightJSON || string(row.Fields["block_hash"]) != hashJSON ||
			direct && string(row.Fields["from_height"]) != heightJSON || len(row.Fields) != len(e.Schema) {
			return empty, fmt.Errorf("saved field row differs from block or schema at height %d", height)
		}
		for key := range e.Schema {
			if len(row.Fields[key]) == 0 {
				return empty, fmt.Errorf("missing saved field column %q", key)
			}
		}
		input.Rows = append(input.Rows, row)
	}
	if selected, err := a.bTrackHeader(height); err != nil || selected != hash {
		return empty, fmt.Errorf("selected block changed while reading saved field at height %d", height)
	}
	return input, nil
}
