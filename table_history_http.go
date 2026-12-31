package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"sort"
)

const historyContract = "gateway.output-history/1"
const historyRoute = "/api/v1/table/output-history"

type historyRequest struct {
	Action  string  `json:"action"`
	Review  string  `json:"review,omitempty"`
	Prune   *bool   `json:"prune,omitempty"`
	Discard *uint64 `json:"discard,omitempty"`
}
type historyReview struct {
	Question indexOption `json:"question"`
	Prune    bool        `json:"prune"`
	Review   string      `json:"review"`
	Height   int64       `json:"height"`
	Through  int64       `json:"through"`
	Saved    int         `json:"saved"`
	Depth    int         `json:"depth"`
	Rows     uint64      `json:"rows"`
	Eligible uint64      `json:"eligible"`
	Removed  uint64      `json:"removed"`
	Blocked  string      `json:"blocked,omitempty"`
}

func (q historyRequest) valid() bool {
	switch q.Action {
	case "review":
		return q.Review == "" && q.Discard == nil && q.Prune == nil
	case "choose":
		return recipeStoreHashValid(q.Review) && q.Prune != nil && q.Discard == nil
	case "apply":
		return recipeStoreHashValid(q.Review) && q.Prune != nil && *q.Prune && q.Discard != nil && *q.Discard > 0
	}
	return false
}
func (s *tableSegments) handleOutputHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" || r.URL.RawQuery != "" {
		jsonError(w, 400, errors.New("use a local JSON selection"))
		return
	}
	var data json.RawMessage
	if !boundedIndexRequestBody(w, r, &data, 4096) {
		return
	}
	var q historyRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(data) != nil || dec.Decode(&q) != nil || !q.valid() {
		jsonError(w, 400, errors.New("review the history choice, checkpoint and exact number of spent outputs first"))
		return
	}
	result, err := s.outputHistory(r.Context(), q)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}

func (p tableStorePin) reviewHistory(ctx context.Context, h stateHead) (historyReview, error) {
	b := p.book
	q := historyReview{Height: -1, Through: -1, Depth: h.undoPolicy().Depth}
	if b.History != nil {
		q.Prune = b.History.Prune
		q.Removed = b.History.Removed
	}
	option, enabled, e := historyChoice(q.Prune)
	if e != nil || enabled != q.Prune {
		return q, errStateData
	}
	q.Question = option
	q.Review = indexDigest([]any{historyContract, fieldStoreKey(p), b.Revision, h.Revision, historyQuestion, historyFunction, historyField})
	if len(h.Frames) == 0 {
		q.Blocked = errHistoryWaiting.Error()
		return q, nil
	}
	tip := h.tip()
	q.Height = tip.Height
	q.Rows = tip.Rows
	q.Saved = len(h.Frames) - 1
	q.Through = h.Frames[0].Height
	if !h.Policy.positionsOnly() || b.commonThrough() != tip.Height || len(b.Spends.Pieces) == 0 || b.Spends.Pieces[len(b.Spends.Pieces)-1].To != tip.Height {
		q.Blocked = errHistoryWaiting.Error()
		return q, nil
	}
	for _, role := range []byte{outputScript, outputValue} {
		var heads []tableSegmentHead
		for _, head := range b.Columns {
			if !head.transactionColumns() {
				continue
			}
			if !nativeOutputColumns(head.Plan.Fields) {
				q.Blocked = errHistoryLayout.Error()
				return q, nil
			}
			if head.Through >= head.Plan.From && outputColumnRoles(head.Plan.Fields)&role != 0 {
				heads = append(heads, head)
			}
		}
		sort.Slice(heads, func(i, j int) bool { return heads[i].Plan.From < heads[j].Plan.From })
		end := int64(-1)
		for _, head := range heads {
			if head.Plan.From != end+1 {
				q.Blocked = errHistoryLayout.Error()
				return q, nil
			}
			end = head.Through
		}
		if end != tip.Height {
			q.Blocked = errHistoryWaiting.Error()
			return q, nil
		}
	}
	v, e := p.app.openBlockHashesLocked()
	if e != nil {
		return q, e
	}
	defer v.close()
	if at, err := h.common(v); err != nil || at != tip.Height {
		q.Blocked = "Finish Chain State recovery before pruning."
		return q, nil
	}
	if e = p.checkSecondary(ctx, h, v); e != nil {
		return q, e
	}
	if e = b.Spends.checkCoverage(ctx, p, v); e != nil {
		return q, e
	}
	if q.Removed > 0 {
		t, e := v.at(b.History.Through)
		if e != nil || t.HashDisplay != b.History.Anchor || b.History.Through > q.Through {
			return q, errStateBranch
		}
	}
	var count int64
	for _, r := range b.Spends.Pieces {
		if r.Owner != "" {
			return q, errHistoryLayout
		}
		if r.From > q.Through {
			break
		}
		count += r.Rows
		// At most the retained Undo window can cross the cutoff.
		for n := q.Through + 1; n <= r.To; n++ {
			t, e := v.at(n)
			if e != nil {
				return q, e
			}
			pos, e := b.Spends.position(ctx, p, t)
			if e != nil || pos.hash != t.HashRaw {
				return q, errLocatorDamage
			}
			count -= int64(pos.rows)
		}
	}
	if count < 0 || uint64(count) < q.Removed {
		return q, errTableSegmentDamage
	}
	q.Eligible = uint64(count) - q.Removed
	return q, nil
}

func (s *tableSegments) outputHistory(ctx context.Context, q historyRequest) (historyReview, error) {
	var result historyReview
	if s == nil || !q.valid() {
		return result, errStateChanged
	}
	a := s.app
	c := &a.fieldRun
	if !c.op.TryLock() {
		return result, fmt.Errorf("wait for the current job change, then retry")
	}
	defer c.op.Unlock()
	if c.closed || c.service != s {
		return result, errStateChanged
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return result, ctx.Err()
	}
	if q.Action == "apply" {
		defer a.refreshIndexUsage()
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return result, e
	}
	if p.legacyTransactions {
		return result, errHistoryLayout
	}
	if q.Action != "review" {
		if e = p.writable(); e != nil {
			return result, e
		}
	}
	read := p
	if e = read.pinTransactions(); e != nil {
		return result, e
	}
	if read.book.Format != transactionsFormat {
		return result, errHistoryLayout
	}
	var head stateHead
	var plan *historyPlan
	e = read.readCoins(ctx, func(db *tableStateDB, h stateHead) error {
		head = h
		var err error
		result, err = read.reviewHistory(ctx, h)
		if err != nil || q.Action == "review" {
			return err
		}
		if q.Review != result.Review {
			return errors.New("Transactions or Undo changed. Review output history again")
		}
		if q.Action == "apply" {
			if result.Blocked != "" || !result.Prune || *q.Discard != result.Eligible {
				return errStateChanged
			}
			plan, err = prepareHistory(ctx, db, h)
		}
		return err
	})
	if e != nil || q.Action == "review" {
		return result, e
	}
	if q.Action == "choose" {
		if result.Prune == *q.Prune {
			return result, nil
		}
		_, prune, err := historyChoice(*q.Prune)
		if err != nil || prune != *q.Prune {
			return result, errStateChanged
		}
		b := read.book
		if b.History == nil {
			b.History = &outputHistory{}
		}
		b.History.Prune = prune
		if !prune && b.History.Removed == 0 {
			b.History = nil
		}
		if e = p.publishTransactions(ctx, b); e != nil {
			return result, e
		}
	} else {
		if e = s.compactHistory(ctx, read, result, plan); e != nil {
			return result, e
		}
		read.book = nil
		if e = read.pinTransactions(); e != nil {
			return result, e
		}
	}
	return read.reviewHistory(ctx, head)
}
