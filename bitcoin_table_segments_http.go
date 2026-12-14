package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"time"
)

type tableSegmentRequest struct {
	MaxBlocks *int     `json:"max_blocks"`
	Action    string   `json:"action"`
	From      *int64   `json:"from"`
	To        *int64   `json:"to"`
	Fields    []string `json:"fields"`
	FromHash  string   `json:"from_hash"`
	ToHash    string   `json:"to_hash"`
	ID        string   `json:"id"`
	Previous  string   `json:"previous"`
}
type tableSegmentStatus struct {
	ID              string   `json:"id"`
	Revision        string   `json:"revision"`
	From            int64    `json:"from"`
	To              int64    `json:"to"`
	FromHash        string   `json:"from_hash"`
	ToHash          string   `json:"to_hash"`
	Fields          []string `json:"fields"`
	Next            int64    `json:"next"`
	Through         int64    `json:"through"`
	VerifiedThrough int64    `json:"verified_through"`
	Segments        int      `json:"segments"`
	Checked         int      `json:"checked_segments"`
	Bytes           int64    `json:"bytes"`
	State           string   `json:"state"`
	Message         string   `json:"message"`
}
type tableSegmentCheck struct {
	seal             segmentSeal
	trace            [32]byte
	revision         string
	checked          int
	through          int64
	bytes            int64
	headers          os.FileInfo
	folder           os.FileInfo
	blocked, damaged string
}
type tableSegments struct {
	watches      segmentSeal
	app          *app
	slot         chan struct{}
	checks       map[string]tableSegmentCheck
	budget       int
	verifyBudget int64
}

func newTableSegments(a *app) *tableSegments {
	return &tableSegments{app: a, slot: make(chan struct{}, 1), checks: map[string]tableSegmentCheck{}, budget: bitcoinFieldMaxBytes, verifyBudget: 4 * bitcoinFieldMaxBytes}
}

func (s *tableSegments) create(ctx context.Context, req tableSegmentRequest) (tableSegmentStatus, int, error) {
	var status tableSegmentStatus
	fields, err := parseBitcoinFields(req.Fields)
	if err != nil {
		return status, 400, err
	}
	if req.From == nil || req.To == nil || !tableSegmentRange(*req.From, *req.To) {
		return status, 400, fmt.Errorf("select a range of one to %d consecutive heights", tableSegmentMaxPages*tableSegmentPageSize)
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return status, 503, err
	}
	first, err := s.app.blockHashTargetLocked(*req.From)
	if err != nil || !first.LocalHeader {
		return status, 409, fmt.Errorf("the first selected header is unavailable")
	}
	last, err := s.app.blockHashTargetLocked(*req.To)
	if err != nil || !last.LocalHeader {
		return status, 409, fmt.Errorf("the last selected header is unavailable")
	}
	if req.FromHash != "" && req.FromHash != first.HashDisplay || req.ToHash != "" && req.ToHash != last.HashDisplay {
		return status, 409, fmt.Errorf("a Timeline marker belongs to another chain")
	}
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, *req.From, *req.To, first.HashDisplay, last.HashDisplay, fields}
	h := tableSegmentHead{Plan: plan, Through: plan.From - 1}
	id := plan.id()
	existing, err := pin.readHead(id)
	if err == nil {
		return s.progress(ctx, pin, &existing), 200, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return status, 503, err
	}
	ids, err := pin.listHeads()
	if err != nil {
		return status, 503, err
	}
	if len(ids) >= tableSegmentMaxHeads {
		return status, 409, fmt.Errorf("no more than %d segmented ranges per profile", tableSegmentMaxHeads)
	}
	if err = pin.writeHead(ctx, &h); err != nil {
		return status, 503, err
	}
	return s.status(pin, &h), 200, nil
}

// Only the durable frontier lives in the head. A fresh app has no verified
// cursor. Reopening requires explicit bounded checks against the current
// selection, and every requested page still rechecks its own source bytes.
func (s *tableSegments) status(pin tableStorePin, h *tableSegmentHead) tableSegmentStatus {
	p := h.Plan
	id := p.id()
	out := tableSegmentStatus{ID: id, Revision: h.Checksum, From: p.From, To: p.To, FromHash: p.FromHash, ToHash: p.ToHash, Fields: p.Fields.names(), Next: h.Through + 1, Through: h.Through, VerifiedThrough: p.From - 1, Segments: h.segments(), Bytes: h.Bytes, State: "stale"}
	v, err := s.app.openBlockHashesLocked()
	if err != nil {
		out.Message = err.Error()
		return out
	}
	defer v.close()
	for _, end := range []struct {
		height int64
		hash   string
	}{{0, genesisHashDisplay}, {p.From, p.FromHash}, {p.To, p.ToHash}, {h.Through, h.Tip}} {
		if end.hash == "" {
			continue
		}
		actual, err := v.at(end.height)
		if err != nil || !actual.LocalHeader || actual.HashDisplay != end.hash {
			delete(s.checks, id)
			out.Message = fmt.Sprintf("The selected header at %d is missing or has changed.", end.height)
			return out
		}
	}
	stat, err := v.headers.Stat()
	if err != nil {
		out.Message = err.Error()
		return out
	}
	mark, ok := s.checks[id]
	if !ok || mark.revision != h.Checksum || !os.SameFile(mark.folder, pin.info) || !os.SameFile(stat, mark.headers) ||
		stat.Size() < mark.headers.Size() || stat.Size() == mark.headers.Size() && !stat.ModTime().Equal(mark.headers.ModTime()) {
		mark = tableSegmentCheck{revision: h.Checksum, through: p.From - 1, headers: stat, folder: pin.info}
		s.checks[id] = mark
	}
	out.Checked, out.VerifiedThrough = mark.checked, mark.through
	switch {
	case mark.damaged != "":
		out.State, out.Message = "damaged", mark.damaged
	case mark.checked < h.segments():
		out.State, out.Message = "resume", "Recheck saved chunks to continue."
	case mark.through != h.Through || mark.bytes != h.Bytes:
		out.State, out.Message = "damaged", "Saved chunk totals do not match."
	case h.Through == p.To:
		out.State, out.Message = "ready", "All saved chunks checked in this session."
	case mark.blocked != "":
		out.State, out.Message = "blocked", mark.blocked
	default:
		out.State, out.Message = "active", "Ready for the next local chunk."
	}
	return out
}

func (s *tableSegments) read(ctx context.Context, query string, req *tableSegmentRequest) (any, int, error) {
	var id, previous string
	chunk := -1
	var q bitcoinFieldQuery
	var scan segmentScanQuery
	var find *segmentFindQuery
	var err error
	if req != nil {
		id, previous = req.ID, req.Previous
	} else if query != "" {
		params, e := url.ParseQuery(query)
		if e != nil || len(params["id"]) != 1 || !recipeStoreHashValid(params.Get("id")) {
			return nil, 400, fmt.Errorf("open one segmented range by identifier")
		}
		id = params.Get("id")
		params.Del("id")
		if params.Get("scope") == "find" {
			find, err = parseSegmentFind(params)
			if err != nil {
				return nil, 400, err
			}
			scan.pinned, previous = true, find.revision
		} else if params.Has("chunk") {
			value, e := strconv.ParseUint(params.Get("chunk"), 10, 31)
			if e != nil || len(params["chunk"]) != 1 || !params.Has("revision") {
				return nil, 400, fmt.Errorf("provide a chunk number and saved revision")
			}
			chunk = int(value)
			params.Del("chunk")
			q, err = parseBitcoinFieldQuery(params.Encode())
			if err != nil {
				return nil, 400, err
			}
			if q.lookup || q.input >= 0 {
				return nil, 400, fmt.Errorf("chunk reads support the original row scopes only")
			}
			previous = q.revision
		} else if len(params) != 0 {
			scan, q, err = parseSegmentScanQuery(params)
			if err != nil {
				return nil, 400, err
			}
			previous = q.revision
		}
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return nil, 503, err
	}
	if id == "" {
		ids, err := pin.listHeads()
		if err != nil {
			return nil, 503, err
		}
		rows := make([]tableSegmentStatus, 0, len(ids))
		for _, key := range ids {
			if err = ctx.Err(); err != nil {
				return nil, 503, err
			}
			h, err := pin.readHead(key)
			if err != nil {
				rows = append(rows, tableSegmentStatus{ID: key, State: "damaged", Fields: []string{}, Through: -1, VerifiedThrough: -1, Message: err.Error()})
				continue
			}
			rows = append(rows, s.progress(ctx, pin, &h))
		}
		return map[string]any{"runs": rows}, 200, nil
	}
	h, err := pin.readHead(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 404, fmt.Errorf("saved range is missing")
	}
	if err != nil {
		return nil, 503, err
	}
	if previous != "" && h.Checksum != previous {
		return nil, 409, fmt.Errorf("saved progress changed. Reopen this range")
	}
	if req == nil && chunk < 0 && !scan.pinned {
		return s.progress(ctx, pin, &h), 200, nil
	}
	status := s.status(pin, &h)
	if scan.pinned {
		if status.State != "ready" {
			return nil, 409, fmt.Errorf("check all saved chunks before calculating. %s", status.Message)
		}
		if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
			return nil, 409, err
		}
		if find != nil {
			return s.findLocked(ctx, pin, &h, status, *find)
		}
		if scan.statusOnly {
			return status, 200, nil
		}
		if scan.hash != "" {
			q.height, err = s.findSegmentHashLocked(ctx, h.Plan, scan.hash)
			if err != nil {
				return nil, 409, err
			}
			if q.height < 0 {
				return nil, 404, fmt.Errorf("block hash outside the saved long run")
			}
		}
		if q.height < h.Plan.From || q.height > h.Plan.To {
			return nil, 400, fmt.Errorf("height outside the saved long run")
		}
		chunk, err = h.findHeight(pin, q.height)
		if err != nil {
			return nil, 409, err
		}
	}
	if status.State == "stale" {
		return nil, 409, errors.New(status.Message)
	}
	mark := s.checks[id]
	if req != nil {
		chunk = mark.checked
		if chunk >= status.Segments {
			return s.progress(ctx, pin, &h), 200, nil
		}
		// Arm before reading the first byte. If the generation changes
		// during a long cold resume, its prefix cannot later be reused.
		if chunk == 0 {
			mark.seal = s.segmentWatches(pin)
		}
	} else if chunk >= status.Segments {
		return nil, 400, fmt.Errorf("chunk is outside this range")
	}
	fields, ref, err := h.openChunk(ctx, pin, chunk)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 503, ctx.Err()
		}
		if chunk < mark.checked {
			mark.checked, mark.through, mark.bytes = 0, h.Plan.From-1, 0
			mark.trace = [32]byte{}
			mark.seal = segmentSeal{}
		}
		mark.damaged = fmt.Sprintf("Cannot verify saved chunk %d. Restore its original file and recheck.", chunk)
		s.checks[id] = mark
		if req != nil {
			return s.status(pin, &h), 200, nil
		}
		return nil, 409, errors.New(mark.damaged)
	}
	if _, err = fields.verifyLocked(ctx, s.app); err != nil {
		delete(s.checks, id)
		if req != nil {
			status.State, status.Message = "stale", err.Error()
			status.Checked, status.VerifiedThrough = 0, h.Plan.From-1
			return status, 200, nil
		}
		return nil, 409, err
	}
	if req != nil {
		if ref.From != mark.through+1 {
			return nil, 409, errTableSegmentDamage
		}
		mark.note(ref, fields)
		mark.checked++
		mark.bytes += ref.Bytes
		mark.through = ref.To
		mark.damaged = ""
		s.checks[id] = mark
		return s.progress(ctx, pin, &h), 200, nil
	}
	if scan.bundle {
		return scan.blocks(ctx, fields, status, chunk, q.height)
	}
	result := emptyBitcoinResult()
	result.Bytes, result.Revision = int(ref.Bytes), h.Checksum
	fields.summary(&result)
	if err = fields.query(q, &result); err != nil {
		return nil, 400, err
	}
	return result, 200, nil
}

func (s *tableSegments) currentLocked(req tableSegmentRequest) (tableStorePin, tableSegmentHead, int, error) {
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return pin, tableSegmentHead{}, 503, err
	}
	h, err := pin.readHead(req.ID)
	if errors.Is(err, os.ErrNotExist) {
		return pin, h, 404, fmt.Errorf("saved range is missing")
	}
	if err != nil {
		return pin, h, 503, err
	}
	if h.Checksum != req.Previous {
		return pin, h, 409, fmt.Errorf("saved progress changed. Reopen this range")
	}
	status := s.status(pin, &h)
	if status.State != "active" && status.State != "blocked" {
		return pin, h, 409, errors.New(status.Message)
	}
	return pin, h, 200, nil
}
func (s *tableSegments) advance(ctx context.Context, req tableSegmentRequest) (any, int, error) {
	select {
	case bitcoinFieldWriter <- struct{}{}:
		defer func() { <-bitcoinFieldWriter }()
	default:
		return nil, 409, fmt.Errorf("another Bitcoin field save is in progress")
	}
	s.app.headerChainMu.RLock()
	gatewayIndexFolderMu.RLock()
	pin, h, code, err := s.currentLocked(req)
	gatewayIndexFolderMu.RUnlock()
	s.app.headerChainMu.RUnlock()
	if err != nil {
		return nil, code, err
	}
	maxBlocks := bitcoinFieldMaxBlocks
	if req.MaxBlocks != nil {
		maxBlocks = *req.MaxBlocks
	}
	fields, reason, err := s.app.collectSegment(ctx, h, s.budget, maxBlocks)
	if errors.Is(err, errBitcoinFieldSize) {
		return nil, 413, err
	}
	if err != nil {
		return nil, 409, err
	}
	var data []byte
	if fields != nil {
		data, err = fields.encodeSegment()
		if err != nil {
			return nil, 500, err
		}
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err = pin.check(); err != nil {
		return nil, 503, err
	}
	_, h, code, err = s.currentLocked(req)
	if err != nil {
		return nil, code, err
	}
	mark := s.checks[req.ID]
	if fields != nil {
		if _, err = fields.verifyLocked(ctx, s.app); err != nil {
			return nil, 409, err
		}
		if err = h.append(ctx, pin, fields, data); err != nil {
			return nil, 503, err
		}
		ref, err := h.ref(pin, h.segments()-1)
		if err != nil {
			return nil, 409, err
		}
		mark.seal = segmentSeal{}
		mark.note(ref, fields)
		mark.revision, mark.through, mark.bytes, mark.checked = h.Checksum, h.Through, h.Bytes, h.segments()
	}
	mark.blocked = reason
	s.checks[req.ID] = mark
	return s.progress(ctx, pin, &h), 200, nil
}
func (s *tableSegments) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	var req tableSegmentRequest
	if r.Method == http.MethodPost {
		if r.URL.RawQuery != "" {
			jsonError(w, 400, fmt.Errorf("save without query parameters"))
			return
		}
		if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
			jsonError(w, 415, fmt.Errorf("application/json required"))
			return
		}
		var raw json.RawMessage
		if !boundedIndexRequestBody(w, r, &raw, 4096) {
			return
		}
		err := recipeValidateJSON(raw)
		if err == nil {
			err = recipeCheckJSONShape(raw, reflect.TypeOf(req), "")
		}
		if err == nil {
			err = json.Unmarshal(raw, &req)
		}
		if err != nil {
			jsonError(w, 400, err)
			return
		}
		var keys map[string]json.RawMessage
		_ = json.Unmarshal(raw, &keys)
		switch req.Action {
		case "create":
			if keys["id"] != nil || keys["previous"] != nil || keys["max_blocks"] != nil {
				jsonError(w, 400, fmt.Errorf("create takes a range and fields"))
				return
			}
		case "advance", "resume":
			if keys["max_blocks"] != nil {
				if req.Action != "advance" || req.MaxBlocks == nil || *req.MaxBlocks < 1 || *req.MaxBlocks > bitcoinFieldMaxBlocks {
					jsonError(w, 400, fmt.Errorf("only advance accepts max_blocks from 1 to %d", bitcoinFieldMaxBlocks))
					return
				}
				delete(keys, "max_blocks")
			}
			if len(keys) != 3 || !recipeStoreHashValid(req.Previous) || !recipeStoreHashValid(req.ID) {
				jsonError(w, 400, fmt.Errorf("supply id and previous revision"))
				return
			}
		default:
			jsonError(w, 400, fmt.Errorf("choose create, resume or advance"))
			return
		}
	} else if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		jsonError(w, 503, ctx.Err())
		return
	}
	var output any
	var code int
	var err error
	switch req.Action {
	case "create":
		output, code, err = s.create(ctx, req)
	case "advance":
		output, code, err = s.advance(ctx, req)
	case "resume":
		output, code, err = s.read(ctx, "", &req)
	default:
		output, code, err = s.read(ctx, r.URL.RawQuery, nil)
	}
	if err != nil {
		jsonError(w, code, err)
		return
	}
	writeJSON(w, output)
}
