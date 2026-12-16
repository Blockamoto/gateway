package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type rawTrackStatus struct {
	Armed  bool   `json:"armed"`
	Epoch  string `json:"epoch"`
	Locked bool   `json:"locked"`
}

func rawTrackFor(d indexRunDocument) rawTrackStatus {
	r := setupRetentionFor(d)
	return rawTrackStatus{r.Enabled, strconv.FormatUint(r.Revision, 10), r.Locked}
}

// Arm is staged intent only. It cannot admit a download, change a range,
// override a paused run or discard existing retained bytes.
func (a *app) saveRawTrack(w http.ResponseWriter, r *http.Request) {
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		Armed *bool  `json:"armed"`
		Epoch string `json:"epoch"`
	}
	if !indexRequestBody(w, r, &q) {
		return
	}
	rev, err := strconv.ParseUint(q.Epoch, 10, 64)
	if err != nil || q.Armed == nil {
		jsonError(w, 400, fmt.Errorf("provide current Timeline revision and Raw Blocks selection"))
		return
	}
	if err = a.saveSetupRetention(*q.Armed, rev); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, rawTrackFor(a.indexRunSnapshot()))
}

// The manual keep-all track writes to the same exact-byte store as setup.
// One checked height per request limits cancellation latency. This operation
// never changes a prepared selection or admits an open-ended daemon run.
func (a *app) retainTableRaw(w http.ResponseWriter, r *http.Request) {
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		Epoch  string `json:"epoch"`
		Height *int64 `json:"height"`
		Hash   string `json:"block_hash"`
		Peers  bool   `json:"allow_peers"`
	}
	if !indexRequestBody(w, r, &q) {
		return
	}
	if q.Height == nil || *q.Height < 0 || *q.Height > 2147483647 || !validHash(q.Hash) {
		jsonError(w, 400, fmt.Errorf("choose a checked block"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	guard := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		d, err := readIndexRunDocument(a.dataDir)
		if err != nil {
			return err
		}
		st := rawTrackFor(d)
		if st.Locked || !st.Armed || st.Epoch != q.Epoch {
			return fmt.Errorf("Raw Blocks selection changed or busy. Review the range again")
		}
		target, err := a.blockHashTarget(*q.Height)
		if err != nil || !target.LocalHeader || target.HashDisplay != q.Hash {
			return fmt.Errorf("checked header changed at block %d", *q.Height)
		}
		return nil
	}
	if err := guard(); err != nil {
		jsonError(w, 409, err)
		return
	}
	target, err := a.blockHashTarget(*q.Height)
	if err != nil || !target.LocalHeader || target.HashDisplay != q.Hash {
		jsonError(w, 409, fmt.Errorf("recheck the selected header"))
		return
	}
	body, err := a.tableOpenBlock(ctx, target, false)
	if errors.Is(err, errTableMissing) {
		body, err = a.openSavedBitcoinTableBlock(ctx, target, new(nativeTableHint))
	}
	if errors.Is(err, errTableMissing) && q.Peers {
		a.settingsMu.RLock()
		configured := a.settings.tablePeerSource()
		a.settingsMu.RUnlock()
		if configured {
			body, err = a.acquireWorkbenchSourceBlock(ctx, target)
		}
	}
	if err != nil {
		jsonError(w, 409, fmt.Errorf("block %d unavailable. Check local data and peer access: %w", *q.Height, err))
		return
	}
	a.rawCoverageState()
	if _, err = retainVerifiedRawBlock(ctx, a.dataDir, body.view, guard); err != nil {
		jsonError(w, 409, err)
		return
	}
	if err = guard(); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"height": *q.Height, "block_hash": q.Hash, "retained": true})
}
