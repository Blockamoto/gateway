package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"
)

const tableInputsRoute = "/api/v1/table/inputs"

// Formula inputs are a read operation. A caller can allow a transient
// network read, but cannot publish any of the intermediate vectors here.
// A checked header-range receipt binds the operation to the selected chain.
type tableInputPin struct {
	Live     bool   `json:"live,omitempty"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type tableInputRequest struct {
	tableInputPin
	Height     int64           `json:"height"`
	Limit      int             `json:"limit"`
	Fields     []string        `json:"fields"`
	Parts      []string        `json:"parts"`
	Columns    []string        `json:"columns"`
	Sources    []tableInputPin `json:"sources"`
	AllowPeers bool            `json:"allow_peers"`
	Page       string          `json:"page"`
	Offset     int             `json:"offset"`
}

func (s *tableSegments) handleInputs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local Table access required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("submit one calculation input selection"))
		return
	}
	var q tableInputRequest
	if !boundedIndexRequestBody(w, r, &q, 16384) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		jsonError(w, 503, ctx.Err())
		return
	}
	data, code, err := s.readInputs(ctx, q)
	if err != nil {
		jsonError(w, code, err)
		return
	}
	writeJSON(w, data)
}
func (s *tableSegments) inputSource(ctx context.Context, ref tableInputPin) (tableSegmentStatus, error) {
	var empty tableSegmentStatus
	if !recipeStoreHashValid(ref.ID) || !recipeStoreHashValid(ref.Revision) {
		return empty, fmt.Errorf("pin a complete saved source")
	}
	value, _, err := s.readSegment(ctx, url.Values{"id": {ref.ID}, "revision": {ref.Revision}}.Encode(), nil, ref.Live)
	if err != nil {
		return empty, err
	}
	st, ok := value.(tableSegmentStatus)
	if !ok || st.ID != ref.ID || st.Revision != ref.Revision || st.State != "ready" || st.VerifiedThrough != st.To {
		return empty, fmt.Errorf("recheck the calculation source")
	}
	return st, nil
}
func (s *tableSegments) readInputs(ctx context.Context, q tableInputRequest) (any, int, error) {
	mask, err := parseBitcoinFields(q.Fields)
	if err != nil || !mask.body() || mask.columnar() || q.Height < 0 || q.Limit < 1 || q.Limit > bitcoinFieldMaxBlocks || len(q.Parts) > 6 || len(q.Sources) > 20 || q.Offset < 0 || q.Offset > 180000 || q.Page == "" && q.Offset != 0 {
		return nil, 400, fmt.Errorf("choose a bounded calculation input batch")
	}
	for i, key := range q.Parts {
		if !mask.has(key) || !slices.Contains([]string{"transactions", "inputs", "outputs", "witnesses", "operations", "block"}, key) || slices.Contains(q.Parts[:i], key) {
			return nil, 400, fmt.Errorf("invalid calculation input scope")
		}
	}
	if q.Page != "" && (q.Limit != 1 || !slices.Contains(q.Parts, q.Page)) {
		return nil, 400, fmt.Errorf("page one requested field group at a time")
	}
	status, err := s.inputSource(ctx, q.tableInputPin)
	if err != nil {
		return nil, 409, err
	}
	if q.Height < status.From || q.Height > status.To {
		return nil, 400, fmt.Errorf("calculation outside the checked source")
	}
	gatewayIndexFolderMu.RLock()
	pin, err := s.app.pinTableStoreLocked()
	if err == nil {
		err = checkFieldPin(ctx, pin)
	}
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return nil, 409, err
	}
	var set *bitcoinFieldSet
	method := "saved columns"
	if len(q.Sources) > 0 {
		want, e := parseBitcoinFields(append([]string{"header"}, q.Columns...))
		if e != nil || !want.columnar() || want.has("expanded") || want.has("block") || want.scope("operations") || q.AllowPeers {
			return nil, 400, fmt.Errorf("choose saved columns or a transient block read")
		}
		set, err = s.joinInputs(ctx, pin, q, want)
		if err != nil {
			return nil, 409, err
		}
	} else {
		if len(q.Columns) != 0 {
			return nil, 400, fmt.Errorf("choose at least one source for a field join")
		}
		last := min(status.To, q.Height+int64(q.Limit)-1)
		h := tableSegmentHead{Plan: tableSegmentPlan{From: q.Height, To: last, Fields: mask}, Through: q.Height - 1}
		budget := s.peerBudget(pin, h, q.Limit, q.AllowPeers)
		var reason string
		set, reason, err = s.app.collectSegment(ctx, h, s.budget, q.Limit, budget)
		if errors.Is(err, errBitcoinFieldSize) {
			return nil, 413, err
		}
		if err != nil {
			return nil, 409, err
		}
		if set == nil {
			return nil, 409, fmt.Errorf("%s", reason)
		}
		method = "verified block bytes"
	}
	// Recheck the exact header and folder generations after a potentially
	// slow fetch. A POST here never grants permission to keep a block.
	s.app.headerChainMu.RLock()
	gatewayIndexFolderMu.RLock()
	if err = pin.check(); err == nil {
		_, err = set.verifyLocked(ctx, s.app)
	}
	gatewayIndexFolderMu.RUnlock()
	s.app.headerChainMu.RUnlock()
	if err != nil {
		return nil, 409, err
	}
	if _, err = s.inputSource(ctx, q.tableInputPin); err != nil {
		return nil, 409, err
	}
	if q.Page != "" {
		rows := bitcoinFieldResult{Rows: []bitcoinRow{}}
		set.page(bitcoinFieldQuery{scope: q.Page, height: q.Height, limit: 8192, offset: q.Offset}, &rows)
		return bitcoinRow{"id": q.ID, "revision": q.Revision, "state": "ready", "rows": rows.Rows, "total": rows.Total, "source": method}, 200, nil
	}
	v, code, err := (segmentScanQuery{parts: q.Parts, limit: q.Limit}).blocks(ctx, set, status, 0, q.Height)
	if out, ok := v.(bitcoinRow); ok {
		out["source"] = method
	}
	return v, code, err
}

// Reads original sibling order from compact sources. A mismatch is a
// conflict, never permission to silently fetch a different data set.
func (s *tableSegments) joinInputs(ctx context.Context, pin tableStorePin, q tableInputRequest, want bitcoinFields) (*bitcoinFieldSet, error) {
	var prepared []tableSegmentStatus
	for _, ref := range q.Sources {
		st, err := s.inputSource(ctx, ref)
		if err != nil {
			return nil, err
		}
		if st.From > q.Height || st.To < q.Height {
			return nil, errTableMissing
		}
		prepared = append(prepared, st)
	}
	a := s.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if err := pin.check(); err != nil {
		return nil, err
	}
	target, err := a.blockHashTargetLocked(q.Height)
	if err != nil || !target.LocalHeader {
		return nil, errBitcoinSnapshot
	}
	var j bitcoinColumnJoin
	for _, st := range prepared {
		pin.live = st.Live
		head, err := pin.readHead(st.ID)
		if err != nil || head.revision() != st.Revision {
			return nil, errTableSegmentDamage
		}
		f := head.Plan.Fields
		if !f.columnar() {
			return nil, errTableMissing
		}
		cols := want & f
		if f.scope("outputs") {
			cols |= want & columnMask("transactions.output_count")
		}
		if f.scope("inputs") {
			cols |= want & columnMask("transactions.input_count")
		}
		if f.scope("witnesses") {
			cols |= want & columnMask("inputs.item_count")
		}
		cols |= want & columnMask("blocks.transaction_count")
		if cols == 1 {
			return nil, errTableMissing
		}
		part, e := a.segmentAtLocked(ctx, pin, &head, target)
		if e != nil {
			return nil, e
		}
		if len(prepared) == 1 && f&want == want {
			return part, nil
		}
		if err = j.addSelected(part, q.Height, cols); err != nil {
			return nil, err
		}
	}
	if j.mask != want {
		return nil, errTableMissing
	}
	return j.fields(ctx)
}
