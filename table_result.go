package main

import (
	"fmt"
	"math"
	"net/http"
)

// Publish a one-block projection from the exact bytes the Table user inspected.
// The ordinary Workbench reader and timeline use the same revision and pack.
func (a *app) handleTableResult(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("table results are local only"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		Index     string `json:"index"`
		Revision  string `json:"revision"`
		Height    *int64 `json:"height"`
		BlockHash string `json:"block_hash"`
	}
	if !indexRequestBody(w, r, &q) {
		return
	}
	if q.Height == nil || *q.Height < 0 || *q.Height > math.MaxInt32 || !validBTrackID(q.Index) || !recipeStoreHashValid(q.BlockHash) || !recipeStoreHashValid(q.Revision) {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("select a block height, hash and saved recipe revision"))
		return
	}
	ctx, h := r.Context(), *q.Height
	entry, err := readBTrackFile(a.dataDir, q.Index, "")
	if err != nil || q.Revision != entry.Revision || !entry.canRun() || entry.State != nil {
		jsonError(w, http.StatusConflict, fmt.Errorf("choose the current revision of a block-independent field recipe"))
		return
	}
	target, err := a.bSelectedTarget(ctx, h)
	if err != nil || target.HashDisplay != q.BlockHash {
		jsonError(w, http.StatusConflict, fmt.Errorf("selected block changed or unavailable"))
		return
	}
	store, err := openBTrackStore(a.dataDir, q.Index, q.Revision)
	if err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	_, unit, found, err := store.Read(ctx, h, q.BlockHash)
	if err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	guard := func(publish func() error) error {
		if err := a.lockSelectedHeaders051(); err != nil {
			return err
		}
		defer a.headerChainMu.RUnlock()
		current, err := a.blockHashTargetLocked(h)
		if err != nil || current.HashDisplay != q.BlockHash {
			return fmt.Errorf("selected block changed during field inspection")
		}
		recipeRegistryMu.Lock()
		defer recipeRegistryMu.Unlock()
		head, err := readBTrackFile(a.dataDir, q.Index, "")
		if err != nil || head.Revision != q.Revision {
			return fmt.Errorf("saved recipe revision changed during field inspection")
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return publish()
	}
	if found {
		err = guard(func() error {
			_, current, ok, err := store.Read(ctx, h, q.BlockHash)
			if err != nil {
				return err
			}
			if !ok || current != unit {
				return fmt.Errorf("saved result changed while checking this block")
			}
			return nil
		})
	} else {
		source, openErr := a.tableOpenBlock(ctx, target, false)
		if openErr != nil {
			jsonError(w, http.StatusConflict, openErr)
			return
		}
		if source.view.Height != h || source.view.Hash != q.BlockHash {
			jsonError(w, http.StatusConflict, fmt.Errorf("reopen the verified block before saving fields"))
			return
		}
		payload, evalErr := a.evaluateBTrack(ctx, entry, source.view)
		if evalErr != nil {
			jsonError(w, http.StatusConflict, evalErr)
			return
		}
		unit, err = store.Publish(ctx, h, q.BlockHash, payload, guard)
	}
	if err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, map[string]any{"index": q.Index, "revision": q.Revision, "height": h, "block_hash": q.BlockHash, "unit": unit})
}
