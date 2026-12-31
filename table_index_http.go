package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"time"
)

const streamRoute = "/api/v1/table/index-recipes"

type streamQuery struct {
	Profile    string            `json:"profile,omitempty"`
	Undo       *stateUndoRequest `json:"undo,omitempty"`
	Point      *keyedQuery       `json:"point,omitempty"`
	Example    *indexExample     `json:"example,omitempty"`
	Action     string            `json:"action"`
	Definition *streamDefinition `json:"definition,omitempty"`
	ID         string            `json:"id,omitempty"`
	Revision   string            `json:"revision,omitempty"`
	Query      *locatorQuery     `json:"query,omitempty"`
	Track      *fieldRunTrack    `json:"track,omitempty"`
}
type streamLibrary struct {
	Timeline timelineOverview `json:"timeline"`
	Format   string           `json:"format"`
	Contract string           `json:"contract"`
	Layout   indexLayout      `json:"layout"`
	Tip      int64            `json:"tip"`
	Programs []streamCard     `json:"programs"`
	Columns  streamManifest   `json:"output_columns"`
	Warnings []string         `json:"warnings"`
}

func (a *app) streamLibrary(ctx context.Context) (streamLibrary, error) {
	view := streamLibrary{Format: indexLanguage, Contract: indexV1Contract, Layout: wireFunctions.source, Tip: -1, Warnings: []string{}}
	view.Programs = []streamCard{}
	a.headerChainMu.RLock()
	if v, e := a.openBlockHashesLocked(); e == nil {
		view.Tip = v.headerCount - 1
		v.close()
	}
	a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return view, e
	}
	if e = p.resolveTimeline(); e != nil {
		return view, e
	}
	view.Timeline = p.overview()
	for _, id := range append(slices.Clone(locatorIDs[:]), coinTrack) {
		if prog := p.program(id); prog != nil {
			view.Programs = append(view.Programs, prog.card(true))
		}
	}
	if prog := p.program(timelineColumns); prog != nil {
		view.Columns = prog.manifest()
	}
	ids, e := p.programIDs()
	if e != nil {
		return view, e
	}
	for _, id := range ids {
		if e = ctx.Err(); e != nil {
			return view, e
		}
		prog, e := p.loadProgram(id)
		if e != nil {
			view.Warnings = append(view.Warnings, fmt.Sprintf("Cannot open revision %.12s. Its data is preserved. %v", id, e))
			continue
		}
		view.Programs = append(view.Programs, prog.card(false))
	}
	return view, nil
}

// Review both endpoints under one chain read lock. Play will independently
// recheck the exact range and revision, just like ordinary Table fields.
func (a *app) reviewStream(ctx context.Context, q streamQuery) (fieldRunTrack, error) {
	if q.Track == nil || !recipeStoreHashValid(q.Revision) || q.Track.ID != q.ID || q.Track.Recipe != q.Revision {
		return fieldRunTrack{}, errors.New("select a saved revision and range")
	}
	t := *q.Track
	if err := a.validateJob(&a.recipeRun, t); err != nil {
		return t, err
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return t, e
	}
	defer v.close()
	from, e1 := v.at(t.From)
	to, e2 := v.at(t.To)
	if e1 != nil || e2 != nil || !from.LocalHeader || !to.LocalHeader {
		return t, errors.New("both ends of the range need checked headers")
	}
	t.FromHash, t.ToHash = from.HashDisplay, to.HashDisplay
	t.Fields = fieldRunFields(t.ID)
	if e = t.valid(); e != nil {
		return t, e
	}
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return t, e
	}
	if e = p.writable(); e != nil {
		return t, e
	}
	if e = p.bindProgram(t.ID, t.Recipe); e != nil {
		return t, e
	}
	if statefulID(t.ID) {
		e = p.readCoins(ctx, func(_ *tableStateDB, h stateHead) error {
			policy, e := p.reviewState(h, t)
			if e != nil {
				return e
			}
			t.UndoLimit = &policy.Depth
			t.NoUndo = policy.Depth == 0
			return nil
		})
	}
	return t, e
}

func (a *app) queryStream(ctx context.Context, q streamQuery) (any, error) {
	if !recipeStoreHashValid(q.Revision) || (!isLocator(q.ID) && !statefulID(q.ID)) {
		return nil, errors.New("choose a saved recipe")
	}
	if q.ID == keyedTrack {
		if q.Query != nil || (q.Action == "lookup") != (q.Point != nil) {
			return nil, errors.New("choose a valid state lookup")
		}
		return a.readKeyedReport(ctx, q.Revision, q.Point)
	}
	if q.Point != nil || q.Action == "lookup" && q.Query == nil || q.Action == "status" && q.Query != nil {
		return nil, errors.New("check the requested result")
	}
	if q.ID == coinTrack {
		var query *coinRequest
		if r := q.Query; r != nil {
			if r.ID != q.ID || !recipeStoreHashValid(r.TxID) || r.Vout == nil || r.Hash != "" || r.Height != nil || r.Tx != nil || r.Child != nil || r.Fetch || r.Verify || r.AmountOnly {
				return nil, errors.New("enter a transaction ID and output number")
			}
			query = &coinRequest{TxID: r.TxID, Vout: r.Vout}
		}
		report := a.reportCoinRevision(ctx, query, q.Revision)
		if report.State == "unavailable" {
			return nil, errors.New(report.Message)
		}
		if report.State == "ready" {
			report.Message = "Custom state at this revision. Membership and amounts follow the saved formulas."
		}
		if report.Match != nil {
			if report.Match.Status == "unspent" {
				report.Match.Status = "present"
				report.Match.Message = "Present in this custom state definition."
			}
			report.Match.MatureAt = 0
		}
		return report, nil
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return nil, e
	}
	if e = p.bindProgram(q.ID, q.Revision); e != nil {
		return nil, e
	}
	h, e := readLocatorHead(p, q.ID)
	if e != nil {
		return nil, e
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return nil, e
	}
	defer v.close()
	if q.Query == nil {
		if e = h.checkCoverage(ctx, p, v); e != nil {
			return nil, e
		}
		s := h.status()
		return s, nil
	}
	r := q.Query
	if r.ID != q.ID || r.Fetch || r.Verify || r.AmountOnly || r.validate() != nil {
		return nil, errors.New("enter an exact key or zero-based position")
	}
	if r.TxID != "" {
		rows := []locatorMatch{}
		if len(h.Pieces) > 0 {
			rows, e = h.search(ctx, p, v, r.TxID, r.Vout)
			if e != nil {
				return nil, e
			}
		}
		return map[string]any{"matches": rows, "coverage": h.coverage()}, nil
	}
	t, e := v.at(*r.Height)
	if e != nil || !t.LocalHeader || r.Hash != "" && r.Hash != t.HashDisplay {
		return nil, errLocatorStale
	}
	b, e := h.position(ctx, p, t)
	if e != nil {
		return nil, e
	}
	child := 0
	if r.Child != nil {
		child = *r.Child
	}
	off, _, _, e := b.at(*r.Tx, child)
	if e != nil {
		return nil, e
	}
	// An edited address may name a byte inside a row. Never interpret that
	// address through the verified coin/transaction lookup by accident.
	return map[string]any{"height": t.Height, "block_hash": t.HashDisplay, "offset": off, "tx_index": *r.Tx, "child_index": child}, nil
}

func (a *app) processStream(ctx context.Context, q streamQuery) (any, error) {
	if q.Undo != nil && q.Action != "undo" || q.Point != nil && q.Action != "lookup" {
		return nil, errors.New("unexpected state option")
	}
	switch q.Action {
	case "check-track", "preview-track", "save-track":
		return a.editTimeline(ctx, q)
	case "undo":
		if !statefulID(q.ID) || !recipeStoreHashValid(q.Revision) || q.Undo == nil || !q.Undo.valid() || q.Query != nil || q.Track != nil || q.Definition != nil || q.Example != nil {
			return nil, errors.New("review this saved recipe and the exact changes to remove")
		}
		if e := a.recipeRun.service.resizeIndexUndo(ctx, *q.Undo, q.ID, q.Revision); e != nil {
			return nil, e
		}
		return a.queryStream(ctx, streamQuery{ID: q.ID, Revision: q.Revision, Action: "status"})
	case "check", "save", "preview":
		if q.Definition == nil {
			return nil, errors.New("supply a recipe")
		}
		prog, e := compileIndex(*q.Definition)
		if e != nil {
			return nil, e
		}
		if q.Action == "preview" {
			return a.previewIndex(ctx, prog, q.Example)
		}
		if q.Action == "save" {
			if prog.hash != q.Revision || prog.id != q.ID {
				return nil, errors.New("check this revision again before saving")
			}
			gatewayIndexFolderMu.Lock()
			defer gatewayIndexFolderMu.Unlock()
			p, e := a.pinTableStoreLocked()
			if e != nil {
				return nil, e
			}
			if e = p.saveProgram(ctx, prog); e != nil {
				return nil, e
			}
		}
		return prog.card(false), nil
	case "status", "lookup":
		return a.queryStream(ctx, q)
	case "review":
		return a.reviewStream(ctx, q)
	default:
		return nil, errors.New("unknown recipe operation")
	}
}

func (a *app) handleIndexRecipes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, errors.New("local management required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, errors.New("no URL parameters expected"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		res, e := a.streamLibrary(ctx)
		if e != nil {
			jsonError(w, 409, e)
			return
		}
		writeJSON(w, res)
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		jsonError(w, 415, errors.New("application/json required"))
		return
	}
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, maxStreamDefinition) {
		return
	}
	var q streamQuery
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&q) != nil {
		jsonError(w, 400, errors.New("check the index definition and field types"))
		return
	}
	result, e := a.processStream(ctx, q)
	if e != nil {
		jsonError(w, 409, e)
		return
	}
	writeJSON(w, result)
}
