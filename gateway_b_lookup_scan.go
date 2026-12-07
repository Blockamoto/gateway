package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strconv"
	"strings"

	"./internal/updateapply"
)

type bLookupQuery struct {
	Position                              *bLookupPosition
	Distinct                              string
	Snapshot                              string
	Index, Revision, Bottle, Field, Value string
	From, To                              int64
	Limit, Offset                         int
	List, TXIO                            bool
}

type bLookupMatch struct {
	Unit            string `json:"unit,omitempty"`
	Height          int64  `json:"height"`
	Hash            string `json:"block_hash"`
	Row             int    `json:"row"`
	TxIndex         *int   `json:"tx_index,omitempty"`
	TxID            string `json:"txid,omitempty"`
	InputIndex      *int   `json:"input_index,omitempty"`
	OutputIndex     *int   `json:"output_index,omitempty"`
	ItemIndex       *int   `json:"item_index,omitempty"`
	TokenIndex      *int   `json:"token_index,omitempty"`
	OccurrenceIndex *int   `json:"occurrence_index,omitempty"`
	Value           string `json:"value"`
	Truncated       bool   `json:"truncated,omitempty"`
}

type bLookupResult struct {
	Distinct     string         `json:"distinct,omitempty"`
	digestPages  int            // internal I/O accounting, excluded from the HTTP response
	Snapshot     string         `json:"snapshot,omitempty"`
	Matches      []bLookupMatch `json:"matches"`
	Total        int            `json:"total"`
	From         int64          `json:"from"`
	To           int64          `json:"to"`
	Covered      int64          `json:"covered"`
	Missing      int64          `json:"missing"`
	FirstMissing *int64         `json:"first_missing,omitempty"`
	Built        int            `json:"built"`
	FieldPresent bool           `json:"field_present"`
}

// Keep the selected-header lock out of potentially slow callbacks. A pack
// is admitted against one header view, then rechecked before returning.
func (a *app) checkBLookupPack(ctx context.Context, p bTrackPackIndex, from, to, priorHeight int64, priorHash string) error {
	if err := a.lockSelectedHeaders051(); err != nil {
		return err
	}
	defer a.headerChainMu.RUnlock()
	view, err := a.openBlockHashesLocked()
	if err != nil {
		return err
	}
	defer view.close()
	// The preceding selected hash commits to the entire earlier chain. Check
	// it again under this view so a fork cannot splice two passes together.
	if priorHeight >= 0 {
		prior, err := view.at(priorHeight)
		if err != nil || prior.HashDisplay != priorHash {
			return fmt.Errorf("selected chain changed during lookup")
		}
	}
	for i, slot := range p.Slots {
		h := p.First + int64(i)
		if slot == nil || h < from || h > to {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := view.at(h)
		if err != nil {
			return err
		}
		if target.HashDisplay != slot.BlockHash {
			return fmt.Errorf("saved block at height %d is no longer selected", h)
		}
	}
	return nil
}

func readBLookupResult(ctx context.Context, e bTrackEntry, height int64, slot *bTrackPackSlot, store *bTrackStore) (bTrackResult, error) {
	var result bTrackResult
	raw, unit, found, err := store.Read(ctx, height, slot.BlockHash)
	if err != nil {
		return result, err
	}
	if !found || unit != slot.Unit {
		return result, fmt.Errorf("saved result changed at height %d", height)
	}
	result.Height = -1
	if err = json.Unmarshal(raw, &result); err != nil || result.Height != height || result.Hash != slot.BlockHash || result.Index != e.ID || result.Revision != e.Revision || result.Kind != e.Kind || !maps.Equal(result.Schema, e.Schema) || result.Rows == nil {
		return result, fmt.Errorf("invalid saved result at height %d", height)
	}
	if e.State != nil {
		if err = e.validateCheckpoint(result.Checkpoint, height); err != nil {
			return result, err
		}
	}
	heightJSON, hashJSON := strconv.FormatInt(height, 10), strconv.Quote(slot.BlockHash)
	for _, row := range result.Rows {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		var name string
		if json.Unmarshal(row.Fields["bottle"], &name) != nil || name == "" || string(row.Fields["height"]) != heightJSON || string(row.Fields["block_hash"]) != hashJSON || len(row.Fields) != len(e.Schema) {
			return result, fmt.Errorf("saved row differs from block or schema at height %d", height)
		}
		for key := range e.Schema {
			if len(row.Fields[key]) == 0 {
				return result, fmt.Errorf("missing saved field %q", key)
			}
		}
		for k, idx := range map[string]*int{"tx_index": row.Tx, "input_index": row.Input, "output_index": row.Output, "item_index": row.Item} {
			if idx != nil && (*idx < 0 || string(row.Fields[k]) != strconv.Itoa(*idx)) || idx == nil && string(row.Fields[k]) != "null" {
				return result, fmt.Errorf("invalid %s at height %d", k, height)
			}
		}
	}
	return result, ctx.Err()
}

func (a *app) scanBLookup(ctx context.Context, e bTrackEntry, from, to int64, visit func(int64, *bTrackPackSlot, *bTrackStore) error) (bLookupResult, error) {
	return a.scanBLookupPacks(ctx, e, from, to, func(p bTrackPackIndex, store *bTrackStore, first, last int64) error {
		for i, slot := range p.Slots {
			h := p.First + int64(i)
			if slot != nil && h >= first && h <= last {
				if err := visit(h, slot, store); err != nil {
					return err
				}
			}
		}
		return ctx.Err()
	})
}

// A bounded lookup within one pack (including a reverse TXIO input)
// already knows the filename. Avoid listing an entire long-lived track.
// For wide, sparse ranges, visit only packs that actually exist on disk.
func lookupPackBases(ctx context.Context, store *bTrackStore, from, to int64) ([]int64, error) {
	if from >= 0 && to >= 0 && bTrackFirst(from) == bTrackFirst(to) {
		return []int64{bTrackFirst(from)}, nil
	}
	files, err := os.ReadDir(store.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var bases []int64
	var prev int64 = -1
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, ext, _ := strings.Cut(f.Name(), ".")
		if ext != "index" && ext != "pack" {
			continue
		}
		base, err := strconv.ParseInt(name, 16, 64)
		if err != nil || base < 0 || base > 2147483647 || base%bTrackPackHeights != 0 || recipeStoreHeightKey(base) != name {
			return nil, fmt.Errorf("invalid Workbench pack filename")
		}
		if base == prev || base+bTrackPackHeights <= from || to >= 0 && base > to {
			continue
		}
		prev = base
		bases = append(bases, base)
	}
	return bases, ctx.Err()
}

func (a *app) scanBLookupPacks(ctx context.Context, e bTrackEntry, from, to int64, visit func(bTrackPackIndex, *bTrackStore, int64, int64) error) (bLookupResult, error) {
	var empty bLookupResult
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if from < -1 || to < -1 || from > 2147483647 || to > 2147483647 || from >= 0 && to >= 0 && to < from {
		return empty, fmt.Errorf("invalid lookup range")
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		return empty, err
	}
	if err = updateapply.CheckPath(store.dir); err != nil {
		return empty, err
	}
	bases, err := lookupPackBases(ctx, store, from, to)
	if err != nil {
		return empty, err
	}
	result := bLookupResult{Matches: []bLookupMatch{}, From: from, To: to}
	read := func(base int64) (bTrackPackIndex, error) {
		lock := store.groupLock(base)
		lock.RLock()
		defer lock.RUnlock()
		p, _, err := store.readLockedIndex(ctx, base)
		return p, err
	}
	var finalHeight int64 = -1
	var finalHash string
	for _, base := range bases {
		p, err := read(base)
		if err != nil {
			return empty, err
		}
		var first, last int64 = -1, -1
		priorHeight, priorHash := finalHeight, finalHash
		for i, slot := range p.Slots {
			h := base + int64(i)
			if slot == nil || h < from || to >= 0 && h > to {
				continue
			}
			if first < 0 {
				first = h
			}
			last = h
			if result.From < 0 {
				result.From = h
			}
			next := result.From + result.Covered
			if result.FirstMissing == nil && h > next {
				result.FirstMissing = &next
			}
			result.Covered++
			finalHeight, finalHash = h, slot.BlockHash
		}
		if first < 0 {
			continue
		}
		if result.From >= 0 && last-result.From >= 2000000 {
			return empty, fmt.Errorf("choose at most 2000000 heights")
		}
		// A warm negative or a page skipped by pagination never reads its
		// payload. Even then, a missing or truncated source cannot prove
		// coverage. Check only the extents inside this query's window.
		path := store.groupPath(base, ".pack")
		if err = updateapply.CheckPath(path); err != nil {
			return empty, bResultPackError(first, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			return empty, bResultPackError(first, err)
		}
		for i, slot := range p.Slots[first-base : last-base+1] {
			if slot != nil && (!info.Mode().IsRegular() || slot.Offset+slot.Length > info.Size()) {
				return empty, bResultPackError(first+int64(i), errBTrackExtent)
			}
		}
		if err = a.checkBLookupPack(ctx, p, first, last, priorHeight, priorHash); err != nil {
			return empty, err
		}
		if err = visit(p, store, first, last); err != nil {
			return empty, err
		}
		if err = ctx.Err(); err != nil {
			return empty, err
		}
	}
	if finalHeight < 0 && (from < 0 || to < 0) {
		// With no observed heights an open range has no concrete bounds.
		// Never invent a missing block zero, or imply complete history.
		return result, ctx.Err()
	}
	if result.To < 0 {
		result.To = max(result.From, finalHeight)
	}
	if result.To-result.From >= 2000000 {
		return empty, fmt.Errorf("choose at most 2000000 heights")
	}
	result.Missing = result.To - result.From + 1 - result.Covered
	if result.FirstMissing == nil && result.Missing > 0 {
		next := result.From + result.Covered
		result.FirstMissing = &next
	}
	if finalHeight >= 0 {
		selected, err := a.bTrackHeader(finalHeight)
		if err != nil || selected != finalHash {
			return empty, fmt.Errorf("selected chain changed during lookup")
		}
	}
	return result, ctx.Err()
}
