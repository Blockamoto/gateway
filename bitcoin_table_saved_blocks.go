package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxTableSavedBlocks = 10
const maxTableSavedPage = 128 << 10

type savedBlockKey struct {
	height int64
	hash   string
}

func parseSavedBlockKeys(raw string) ([]savedBlockKey, error) {
	if len(raw) == 0 || len(raw) > maxTableSavedBlocks*76 || strings.Count(raw, ",") >= maxTableSavedBlocks {
		return nil, fmt.Errorf("expected 1 to %d blocks", maxTableSavedBlocks)
	}
	keys := []savedBlockKey{}
	seen := make(map[int64]bool)
	for _, pair := range strings.Split(raw, ",") {
		h, hash, ok := strings.Cut(pair, ":")
		height, err := strconv.ParseInt(h, 10, 32)
		if !ok || err != nil || height < 0 || h != strconv.FormatInt(height, 10) || seen[height] || !recipeStoreHashValid(hash) {
			return nil, fmt.Errorf("invalid or repeated block position")
		}
		seen[height] = true
		keys = append(keys, savedBlockKey{height, hash})
	}
	return keys, nil
}

// Open the selected chain once per pass. Do not hold the header lock while
// reading recipe storage, and recheck every position before returning values.
func (a *app) savedBlockMatches(keys []savedBlockKey) []bool {
	matches := make([]bool, len(keys))
	if err := a.lockSelectedHeaders051(); err != nil {
		return matches
	}
	defer a.headerChainMu.RUnlock()
	view, err := a.openBlockHashesLocked()
	if err != nil {
		return matches
	}
	defer view.close()
	for i, k := range keys {
		target, err := view.at(k.height)
		matches[i] = err == nil && target.HashDisplay == k.hash
	}
	return matches
}

func (a *app) handleTableSavedBlocks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 4 || len(q["recipe"]) != 1 || len(q["collection"]) != 1 || len(q["revision"]) != 1 || len(q["blocks"]) != 1 {
		jsonError(w, 400, fmt.Errorf("expected one recipe, revision, collection and block list"))
		return
	}
	id, rev, key := q.Get("recipe"), q.Get("revision"), q.Get("collection")
	if !readableBTrackID(id) || !recipeStoreHashValid(rev) || strings.TrimSpace(key) == "" || len(key) > 256 {
		jsonError(w, 400, fmt.Errorf("invalid saved collection"))
		return
	}
	keys, err := parseSavedBlockKeys(q.Get("blocks"))
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	ctx := r.Context()
	tracks, err := a.tableSavedTracks(ctx, id)
	issue := ""
	var store *bTrackStore
	if err != nil {
		issue = "Unreadable result"
	} else if len(tracks) != 1 || tracks[0].Revision != rev {
		issue = "Recipe changed"
	} else {
		store, err = openBTrackStore(a.dataDir, id, rev)
		if err != nil {
			issue = "Unreadable result"
		}
	}
	matches := a.savedBlockMatches(keys)
	pages := make([]any, len(keys))
	for i, k := range keys {
		if ctx.Err() != nil {
			return
		}
		if issue != "" || !matches[i] {
			continue
		}
		page, err := a.tableSavedPage(ctx, tracks, k.height, k.hash, key, savedTableFilter{store: store, limit: 2, blocksOnly: true})
		coverage, _ := page["coverage"].([]map[string]any)
		if err != nil || len(coverage) != 1 || coverage[0]["state"] == "corrupt" {
			continue
		}
		raw, err := json.Marshal(page)
		if err != nil {
			continue
		}
		if len(raw) > maxTableSavedPage {
			pages[i] = map[string]any{"height": k.height, "block_hash": k.hash, "error": "Read separately"}
		} else {
			pages[i] = json.RawMessage(raw)
		}
	}
	if ctx.Err() != nil {
		return
	}
	if issue == "" {
		current, err := a.tableSavedTracks(ctx, id)
		if err != nil {
			issue = "Unreadable result"
		} else if len(current) != 1 || current[0].Revision != rev {
			issue = "Recipe changed"
		}
	}
	after := a.savedBlockMatches(keys)
	for i, k := range keys {
		reason := issue
		if !matches[i] || !after[i] {
			reason = "Block changed"
		} else if reason == "" && pages[i] == nil {
			reason = "Unreadable result"
		}
		if reason != "" {
			pages[i] = map[string]any{"height": k.height, "block_hash": k.hash, "error": reason}
		}
	}
	writeJSON(w, map[string]any{"pages": pages})
}
