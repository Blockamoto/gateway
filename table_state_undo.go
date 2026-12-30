package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"time"
)

const stateUndoRoute = coinRoute + "/undo"

// The Timeline row configures the derived secondary. It never participates
// in ordinary field selection, raw downloads or group coverage.
type stateUndoRequest struct {
	Review  string `json:"review"`
	Depth   *int   `json:"depth"`
	Discard *int   `json:"discard"`
	Disable bool   `json:"disable"`
}

func (h stateHead) undoPolicy() statePolicy {
	if h.Revision != "" {
		return h.Policy
	}
	return transactionsPolicy(utxoRecoveryTransitions)
}

func (p tableStorePin) undoReview(h stateHead) string {
	return indexDigest([]any{"gateway.chain-state.undo/1", fieldStoreKey(p), h.Revision, h.undoPolicy()})
}

func (s *tableSegments) handleStateUndo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" || r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("use a local JSON selection"))
		return
	}
	var data json.RawMessage
	if !boundedIndexRequestBody(w, r, &data, 4096) {
		return
	}
	var q stateUndoRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(data) != nil || dec.Decode(&q) != nil || !recipeStoreHashValid(q.Review) ||
		q.Depth == nil || *q.Depth < 0 || *q.Depth > maxStateUndo || q.Disable != (*q.Depth == 0) ||
		q.Discard == nil || *q.Discard < 0 || *q.Discard > maxStateUndo {
		jsonError(w, 400, fmt.Errorf("review the Undo limit and the exact number of changes to remove"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.resizeStateUndo(ctx, q); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, s.app.coinReport(ctx, nil))
}

// Take a turn between publications, including while following. A reviewed
// reduction is invalid if a block arrived, a reorg is pending, the folder
// changed, or another window change was saved while the dialog was open.
func (s *tableSegments) resizeStateUndo(ctx context.Context, q stateUndoRequest) (err error) {
	a := s.app
	if !a.fieldRun.op.TryLock() {
		return fmt.Errorf("wait for the current job change, then try again")
	}
	defer a.fieldRun.op.Unlock()
	if a.fieldRun.closed || a.fieldRun.service != s {
		return errStateChanged
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return e
	}
	if p.legacyTransactions {
		return errStateChanged
	}
	if e = p.writable(); e != nil {
		return e
	}
	if e = p.pinTransactions(); e != nil {
		return e
	}
	var head stateHead
	if e = p.readCoins(ctx, func(_ *tableStateDB, h stateHead) error { head = h; return nil }); e != nil {
		return e
	}
	policy := head.undoPolicy()
	if !policy.positionsOnly() || q.Review != p.undoReview(head) || *q.Discard != max(0, len(head.Frames)-1-*q.Depth) {
		return fmt.Errorf("Chain State changed. Refresh Undo and review the new recovery window")
	}
	if len(head.Frames) > 0 {
		v, e := a.openBlockHashesLocked()
		if e != nil {
			return e
		}
		defer v.close()
		if e = p.checkSecondary(ctx, head, v); e != nil {
			return e
		}
	}
	if policy.Depth == *q.Depth {
		return nil
	}
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	slot.preview = nil
	d := slot.writer
	if d == nil {
		d, e = openTableState(ctx, p, true)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, d.close()); a.refreshIndexUsage() }()
	}
	b, e := newStateBatch(d.db, head, policy)
	if e != nil {
		return e
	}
	if e = b.resizeUndo(*q.Depth); e != nil {
		return e
	}
	return d.writeStateBatch(ctx, p, b)
}
