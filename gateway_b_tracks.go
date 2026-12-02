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
	"sync"

	"./internal/updateapply"
)

const bTrackSource = "workbench.block"

// A revision also pins the shipped decoder and language semantics. The archived
// rows remain readable after an interpreter update; continuing a run requires
// reviewing the recipe under that implementation.
var bTrackInterpreter = sync.OnceValue(func() string {
	files := []string{"bitcoin.py", "engine.py", "cbor_reader.py", "script_flow.py", "node_worker.py"}
	hashes := make([]string, 0, len(files))
	for _, name := range files {
		data, err := bRecipeRuntime.ReadFile("experiment-b/" + name)
		if err != nil {
			return ""
		}
		hashes = append(hashes, recipeStoreHash(data))
	}
	return indexDigest(hashes)
})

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

func (e bTrackEntry) canRun() bool {
	current := bTrackInterpreter()
	return e.ID != blockHeightIndex && e.Runnable && e.Interpreter != "" && (e.Interpreter == current ||
		(current == sparseTableInterpreter && e.Interpreter == priorTableInterpreter))
}

// Only this audited transition shares evaluation semantics. Old revisions
// retain their serialized inventory and omit the new witness-item coordinate.
const priorTableInterpreter = "4f49c2798dc0d182349cd1cea1b5931e8f30f85992083e43d49b3679f9e7f122"
const sparseTableInterpreter = "fa88484d1f4cd22eb30a92fc62edb3b398efaec8e116ce3a81c3d07922e20e9c"

func bTrackRevision(e bTrackEntry) string { e.Revision = ""; return indexDigest(e) }
func bTrackDefinitions(root string) string {
	return filepath.Join(root, "recipe-workbench", "track-definitions-v1")
}
func bTrackDefinitionDir(root, id string) string {
	return filepath.Join(bTrackDefinitions(root), recipeStoreHash([]byte(id)))
}

func readBTrackFile(root, id, revision string) (bTrackEntry, error) {
	var e bTrackEntry
	// An earlier release allowed users to save this now-reserved ID.
	// Its authenticated revisions and rows remain available for reading.
	if (!validBTrackID(id) && id != blockHeightIndex) || revision != "" && !recipeStoreHashValid(revision) {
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
	if e.ID != id || !recipeStoreHashValid(e.SemanticHash) || e.Revision != bTrackRevision(e) || revision != "" && e.Revision != revision {
		return e, fmt.Errorf("saved Workbench recipe integrity check failed")
	}
	if revision == "" {
		revisionEntry, err := readBTrackFile(root, id, e.Revision)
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

func (a *app) bTrackCall(ctx context.Context, path string, q any, reply any) error {
	if a.bTrackEngine == nil {
		return fmt.Errorf("Workbench interpreter is unavailable")
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	frame, err := a.bTrackEngine.call(ctx, "INTERNAL", "/internal/track/"+path, raw)
	if err != nil {
		return err
	}
	if frame.Status != 200 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(frame.Body, &problem)
		return fmt.Errorf("Workbench: %s", problem.Error)
	}
	if len(frame.Body) > bTrackResultMaxBytes {
		return fmt.Errorf("Workbench result exceeds per-block result budget")
	}
	return json.Unmarshal(frame.Body, reply)
}

func (a *app) saveBTrack(ctx context.Context, e bTrackEntry, previous string) (bTrackEntry, error) {
	if !validBTrackID(e.ID) || !indexPresentationText(e.Title, 128) || len(e.Recipe) == 0 || len(e.Recipe) > 64<<10 || previous != "" && !recipeStoreHashValid(previous) {
		return e, fmt.Errorf("invalid recipe ID, title, text or previous revision")
	}
	var plan struct {
		Version  string
		Lines    [][]string
		Kind     string
		Schema   map[string]string
		Runnable bool
		State    *bTrackStateSpec
	}
	if err := a.bTrackCall(ctx, "plan", map[string]string{"recipe": e.Recipe}, &plan); err != nil {
		return e, err
	}
	e.Schema, e.Kind, e.Runnable, e.State = plan.Schema, plan.Kind, plan.Runnable, plan.State
	e.Interpreter = bTrackInterpreter()
	if e.Interpreter == "" {
		return e, fmt.Errorf("could not identify the Workbench interpreter")
	}
	e.SemanticHash = indexDigest(struct {
		Contract string
		Version  string
		Lines    [][]string
		Kind     string
		Schema   map[string]string
	}{"gateway-workbench-track-v1/" + e.Interpreter, plan.Version, plan.Lines, plan.Kind, plan.Schema})
	e.Revision = bTrackRevision(e)
	recipeRegistryMu.Lock()
	defer recipeRegistryMu.Unlock()
	dir := bTrackDefinitionDir(a.dataDir, e.ID)
	current, err := readBTrackFile(a.dataDir, e.ID, "")
	if err == nil && current.Revision == e.Revision {
		return current, nil
	}
	if err == nil && previous != current.Revision || errors.Is(err, os.ErrNotExist) && previous != "" {
		return e, fmt.Errorf("saved recipe changed; reopen the current revision")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	if err = updateapply.CheckPath(dir); err != nil {
		return e, err
	}
	dirs, err := os.ReadDir(bTrackDefinitions(a.dataDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	if current.ID == "" && len(dirs) >= recipeRegistryMaxEntries {
		return e, fmt.Errorf("recipe definition limit reached")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return e, err
	}
	for _, name := range []string{e.Revision, "head"} {
		path := filepath.Join(dir, name+".json")
		if err = updateapply.CheckPath(path); err != nil {
			return e, err
		}
		if err = atomicWriteJSON(path, e); err != nil {
			return e, err
		}
	}
	return e, nil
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
		var head struct{ ID string }
		if err = json.Unmarshal(raw, &head); err != nil {
			return nil, err
		}
		if recipeStoreHash([]byte(head.ID)) != d.Name() {
			return nil, fmt.Errorf("recipe head identity mismatch")
		}
		e, err := readBTrackFile(a.dataDir, head.ID, "")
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
		store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err != nil {
			return nil, err
		}
		anchors, err := store.Coverage(ctx, 0, 2147483647, 4097)
		if err != nil {
			list.CoverageError = err.Error()
		} else {
			if len(anchors) > 4096 {
				list.Truncated = true
				anchors = anchors[:4096]
			}
			if len(anchors) > 0 {
				list.Coverage, err = a.bTrackSelectedRanges(ctx, anchors)
				if err != nil {
					list.CoverageError = err.Error()
				}
			}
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
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Recipe   string `json:"recipe"`
		Previous string `json:"previous_revision,omitempty"`
	}
	if !boundedIndexRequestBody(w, r, &q, 128<<10) {
		return
	}
	e, err := a.saveBTrack(r.Context(), bTrackEntry{ID: q.ID, Title: q.Title, Recipe: q.Recipe}, q.Previous)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"entry": e})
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
