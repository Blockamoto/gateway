package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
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
// Browser requests own either a single height or a bounded peer batch. This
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
		Epoch    string `json:"epoch"`
		Height   *int64 `json:"height"`
		Hash     string `json:"block_hash"`
		Peers    bool   `json:"allow_peers"`
		From     *int64 `json:"from"`
		To       *int64 `json:"to"`
		FromHash string `json:"from_hash"`
		ToHash   string `json:"to_hash"`
	}
	if !indexRequestBody(w, r, &q) {
		return
	}
	if q.From != nil || q.To != nil || q.FromHash != "" || q.ToHash != "" {
		if q.Height != nil || q.Hash != "" || q.From == nil || q.To == nil {
			jsonError(w, 400, fmt.Errorf("choose either a single height or a checked Raw Blocks batch"))
			return
		}
		batch := rawRangeRequest{Epoch: q.Epoch, From: *q.From, To: *q.To, FromHash: q.FromHash, ToHash: q.ToHash, AllowPeers: q.Peers}
		if !batch.valid() || batch.To-batch.From >= 32 {
			jsonError(w, 400, fmt.Errorf("select 1 to 32 checked blocks and allow peers"))
			return
		}
		if err := a.retainRawBatch(r.Context(), batch); err != nil {
			jsonError(w, 409, err)
			return
		}
		writeJSON(w, map[string]any{"from": batch.From, "to": batch.To, "from_hash": batch.FromHash, "to_hash": batch.ToHash, "retained": true})
		return
	}
	if q.Height == nil || *q.Height < 0 || *q.Height > 2147483647 || !validHash(q.Hash) {
		jsonError(w, 400, fmt.Errorf("choose a checked block"))
		return
	}
	ctx := r.Context()
	guard := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		d, err := readIndexRunDocument(a.dataDir)
		if err != nil {
			return err
		}
		st := rawTrackFor(d)
		if a.rawRange.snapshot().locked() || st.Locked || !st.Armed || st.Epoch != q.Epoch {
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
	if err := a.waitRawHeaders(ctx, true, nil); err != nil {
		jsonError(w, 409, err)
		return
	}
	// The per-block timeout covers acquisition, not the initial header sync.
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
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
	if errors.Is(err, errTableMissing) && a.canDownloadRaw(q.Peers) {
		body, err = a.acquireWorkbenchSourceBlock(ctx, target)
	}
	if err != nil {
		jsonError(w, 409, fmt.Errorf("block %d unavailable. Check local data and peer access: %w", *q.Height, err))
		return
	}
	a.rawCoverageState()
	if _, err = retainVerifiedRawBlock(ctx, a.dataDir, body.view, guard, a); err != nil {
		jsonError(w, 409, err)
		return
	}
	if err = guard(); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"height": *q.Height, "block_hash": q.Hash, "retained": true})
}

// At most one waiting mixed-job batch per app. A disconnected browser
// cancels the HTTP context, its retry timer and its downloader ownership.
var rawBatchOwners sync.Map

func (a *app) retainRawBatch(ctx context.Context, q rawRangeRequest) error {
	if _, busy := rawBatchOwners.LoadOrStore(a, true); busy {
		return fmt.Errorf("another Raw Blocks batch is active")
	}
	defer rawBatchOwners.Delete(a)
	guard := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if a.rawRange.snapshot().locked() {
			return fmt.Errorf("Raw Blocks selection is busy. Review the range again")
		}
		return a.checkRawRange(q)
	}
	if err := guard(); err != nil {
		return err
	}
	sourceChanged := a.tableSourceChanges()
	next, delay := q.From, time.Second
	for next <= q.To {
		if err := guard(); err != nil {
			return err
		}
		if err := a.waitRawHeaders(ctx, true, nil); err != nil {
			return err
		}
		peers := a.canDownloadRaw(q.AllowPeers)
		err := a.retainRawSource(ctx, next, q.To, peers, guard, func(h int64, hash string) error {
			if h != next || !validHash(hash) {
				return fmt.Errorf("unexpected Raw Blocks receipt at %d", h)
			}
			next++
			delay = time.Second
			return nil
		}, nil)
		if err == nil {
			break
		}
		if !errors.Is(err, errRawWaitingPeers) {
			return err
		}
		if err = guard(); err != nil {
			return err
		}
		// Keep the original end and pins. Restart at the first unacknowledged
		// height, where the worker checks local receipts again before any fetch.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sourceChanged:
			sourceChanged = a.tableSourceChanges()
			delay = time.Second
			continue
		case <-time.After(delay):
		}
		delay = min(10*time.Second, delay*2)
	}
	if next != q.To+1 {
		return fmt.Errorf("incomplete Raw Blocks batch")
	}
	return guard()
}
