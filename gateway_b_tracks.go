package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"./internal/updateapply"
)

const bTrackSource = "workbench.block"

type bTrackEntry struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Recipe       string            `json:"recipe"`
	Revision     string            `json:"revision"`
	SemanticHash string            `json:"semantic_hash"`
	Runnable     bool              `json:"runnable"`
	Kind         string            `json:"kind"`
	Schema       map[string]string `json:"schema"`
	Interpreter  string            `json:"interpreter,omitempty"`
	State        *bTrackStateSpec  `json:"state,omitempty"`
}
type bTrackRange struct {
	Start int64 `json:"start_height"`
	End   int64 `json:"end_height"`
}
type bTrackListing struct {
	bTrackEntry
	Coverage      []bTrackRange `json:"coverage"`
	Truncated     bool          `json:"coverage_truncated"`
	CoverageError string        `json:"coverage_error,omitempty"`
}

func validBTrackID(id string) bool {
	if !recipeRegistryID.MatchString(id) || id == "txio" || strings.HasPrefix(id, "txio-") || bitmapConsumerID(id) {
		return false
	}
	_, err := findIndexDefinition(id)
	return err != nil
}

// Archive identities are verified at read time. Never execute a historical definition.
func (e bTrackEntry) canRun() bool { return false }

func bTrackRevision(e bTrackEntry) string { e.Revision = ""; return indexDigest(e) }
func bTrackDefinitions(root string) string {
	return filepath.Join(root, "recipe-workbench", "track-definitions-v1")
}
func bTrackDefinitionDir(root, id string) string {
	return filepath.Join(bTrackDefinitions(root), recipeStoreHash([]byte(id)))
}

func readableBTrackID(id string) bool {
	// An earlier release allowed users to save this now-reserved ID.
	// Its authenticated revisions and rows remain available for reading.
	return validBTrackID(id) || id == blockHeightIndex
}

func readBTrackFile(root, id, revision string) (bTrackEntry, error) {
	var e bTrackEntry
	if !readableBTrackID(id) || revision != "" && !recipeStoreHashValid(revision) {
		return e, fmt.Errorf("invalid Workbench recipe identity")
	}
	name := "head"
	if revision != "" {
		name = revision
	}
	path := filepath.Join(bTrackDefinitionDir(root, id), name+".json")
	raw, err := recipeStoreReadBounded(path, 256<<10)
	if err != nil {
		return e, err
	}
	if err = json.Unmarshal(raw, &e); err != nil {
		return e, err
	}
	if e.ID != id {
		return e, fmt.Errorf("saved Workbench recipe integrity check failed")
	}
	return verifyBTrackFile(root, e, revision)
}

func verifyBTrackFile(root string, e bTrackEntry, revision string) (bTrackEntry, error) {
	if !recipeStoreHashValid(e.SemanticHash) || e.Revision != bTrackRevision(e) || revision != "" && e.Revision != revision {
		return e, fmt.Errorf("saved Workbench recipe integrity check failed")
	}
	if revision == "" {
		revisionEntry, err := readBTrackFile(root, e.ID, e.Revision)
		if err != nil {
			return e, fmt.Errorf("saved Workbench head has an unavailable revision: %v", err)
		}
		return revisionEntry, nil
	}
	return e, nil
}

func (a *app) resolveBTrack(ctx context.Context, id, revision, semantic string) (resolvedSavedRecipe, error) {
	var v resolvedSavedRecipe
	if err := ctx.Err(); err != nil {
		return v, err
	}
	e, err := readBTrackFile(a.dataDir, id, revision)
	if err != nil {
		return v, err
	}
	if !e.canRun() || semantic != "" && e.SemanticHash != semantic {
		return v, fmt.Errorf("recipe cannot run in this selected-block scope or its revision differs")
	}
	v = resolvedSavedRecipe{ID: id, Revision: e.Revision, SemanticHash: e.SemanticHash, Source: bTrackSource, History: "sparse", Execution: "independent_finite_and_live"}
	if e.State != nil {
		v.Origin, v.History, v.Execution = e.State.Origin, "ordered", "ordered_finite_and_live"
	}
	return v, nil
}

func (a *app) saveBTrack(_ context.Context, e bTrackEntry, _ string) (bTrackEntry, error) {
	return e, fmt.Errorf("archived definitions are read-only")
}

func (a *app) bTrackHeads(ctx context.Context) ([]bTrackEntry, error) {
	out := []bTrackEntry{}
	dir := bTrackDefinitions(a.dataDir)
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !d.IsDir() || !recipeStoreHashValid(d.Name()) {
			continue
		}
		raw, err := recipeStoreReadBounded(filepath.Join(dir, d.Name(), "head.json"), 256<<10)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var head bTrackEntry
		if err = json.Unmarshal(raw, &head); err != nil {
			return nil, err
		}
		if !readableBTrackID(head.ID) || recipeStoreHash([]byte(head.ID)) != d.Name() {
			return nil, fmt.Errorf("recipe head identity mismatch")
		}
		e, err := verifyBTrackFile(a.dataDir, head, "")
		if err != nil {
			return nil, err
		}
		e.Runnable = e.canRun()
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (a *app) listBTracks(ctx context.Context) ([]bTrackListing, error) {
	heads, err := a.bTrackHeads(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]bTrackListing, 0, len(heads))
	for _, e := range heads {
		list := bTrackListing{bTrackEntry: e, Coverage: []bTrackRange{}}
		// The authenticated recipe lives in the profile. Its result packs may
		// be on a disconnected drive, so report coverage separately.
		store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err == nil {
			var anchors []recipeCoverageAnchor
			anchors, err = store.Coverage(ctx, 0, 2147483647, 4097)
			if err == nil && len(anchors) > 0 {
				if len(anchors) > 4096 {
					list.Truncated = true
					anchors = anchors[:4096]
				}
				list.Coverage, err = a.bTrackSelectedRanges(ctx, anchors)
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			list.CoverageError = err.Error()
		}
		out = append(out, list)
	}
	return out, nil
}

func (a *app) handleBTracks(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		if id := r.URL.Query().Get("id"); id != "" {
			e, err := readBTrackFile(a.dataDir, id, r.URL.Query().Get("revision"))
			if err != nil {
				jsonError(w, 404, err)
				return
			}
			e.Runnable = e.canRun()
			writeJSON(w, map[string]any{"entry": e})
			return
		}
		list, err := a.listBTracks(r.Context())
		if err != nil {
			jsonError(w, 409, err)
			return
		}
		writeJSON(w, map[string]any{"recipes": list})
		return
	}
	http.Error(w, "Saved tracks are read-only. Use Setup to choose the Base recipe.", http.StatusMethodNotAllowed)
}

func (a *app) bTrackHeader(height int64) (string, error) {
	target, err := a.blockHashTarget(height)
	return target.HashDisplay, err
}

func (a *app) bTrackSelectedRanges(ctx context.Context, anchors []recipeCoverageAnchor) ([]bTrackRange, error) {
	ranges := []bTrackRange{}
	if err := a.lockSelectedHeaders051(); err != nil {
		return ranges, err
	}
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return ranges, err
	}
	defer v.close()
	for _, anchor := range anchors {
		if err = ctx.Err(); err != nil {
			return ranges, err
		}
		if anchor.Height < 0 || anchor.Height > 2147483647 {
			return ranges, fmt.Errorf("invalid saved block height")
		}
		if anchor.Height >= v.count {
			break
		}
		target, err := v.at(anchor.Height)
		if err != nil {
			return ranges, err
		}
		if target.HashDisplay != anchor.BlockHash {
			continue
		}
		n := len(ranges)
		if n > 0 && ranges[n-1].End+1 == anchor.Height {
			ranges[n-1].End = anchor.Height
		} else {
			ranges = append(ranges, bTrackRange{anchor.Height, anchor.Height})
		}
	}
	return ranges, nil
}
