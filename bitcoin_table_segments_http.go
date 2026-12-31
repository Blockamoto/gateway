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

const (
	tableResumeMaxChunks = 32
	tableResumeMaxBytes  = bitcoinFieldMaxBytes
	tableResumeMaxTime   = 2 * time.Second
)

type tableSegmentRequest struct {
	ShareID    string   `json:"share_id,omitempty"`
	ShareFrom  *int64   `json:"share_from,omitempty"`
	ShareTo    *int64   `json:"share_to,omitempty"`
	AllowPeers bool     `json:"allow_peers"`
	Keep       int      `json:"keep,omitempty"`
	Owner      string   `json:"owner,omitempty"`
	MaxBlocks  *int     `json:"max_blocks"`
	MaxChunks  *int     `json:"max_chunks"`
	Action     string   `json:"action"`
	From       *int64   `json:"from"`
	To         *int64   `json:"to"`
	Fields     []string `json:"fields"`
	FromHash   string   `json:"from_hash"`
	ToHash     string   `json:"to_hash"`
	ID         string   `json:"id"`
	Previous   string   `json:"previous"`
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
	Live            bool     `json:"live,omitempty"`
	Blocked         bool     `json:"blocked,omitempty"`
	BlockedReason   string   `json:"blocked_reason,omitempty"`
	Keep            int      `json:"keep,omitempty"`
	Owner           string   `json:"owner,omitempty"`
}
type tableSegmentCheck struct {
	// One digest per sealed primary reference page. Discarded with the
	// verified cursor on a changed revision, folder, chain or restart.
	secondaryProofs  [][32]byte
	seal             segmentSeal
	trace            [32]byte
	revision         string
	live             string
	checked          int
	through          int64
	bytes            int64
	headers          os.FileInfo
	folder           os.FileInfo
	blocked, damaged string
	blockedReason    string
}
type tableSegments struct {
	transactions   transactionCache
	childDirectory *childPageDirectory // serialized by tableRunSlot
	watches        segmentSeal
	liveWatches    segmentSeal
	peerBodies     *tablePeerHandoff
	app            *app
	slot           chan struct{}
	checks         map[string]tableSegmentCheck
	budget         int
	verifyBudget   int64
	space          func(string) (uint64, error)
}

func newTableSegments(a *app) *tableSegments {
	return &tableSegments{app: a, slot: make(chan struct{}, 1), checks: map[string]tableSegmentCheck{}, budget: bitcoinFieldMaxBytes, verifyBudget: 4 * bitcoinFieldMaxBytes}
}

func (s *tableSegments) create(ctx context.Context, req tableSegmentRequest) (tableSegmentStatus, int, error) {
	var status tableSegmentStatus
	fields, err := parseBitcoinFields(req.Fields)
	if fields.has("expanded") {
		return status, 400, errLegacyExpansion
	}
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
	if err = checkFieldPin(ctx, pin); err != nil {
		return status, 409, err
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
	pin.space = s.space
	if err = pin.writeHead(ctx, &h); err != nil {
		if tableStorageFull(err) {
			return status, http.StatusInsufficientStorage, fmt.Errorf("not enough disk space to start a saved range. Free space in the index folder and retry: %w", err)
		}
		return status, 503, err
	}
	return s.status(pin, &h), 200, nil
}

// Only the durable frontier lives in the head. A fresh app has no verified
// cursor. Reopening requires explicit bounded checks against the current
// selection, and every requested page still rechecks its own source bytes.
func (s *tableSegments) status(pin tableStorePin, h *tableSegmentHead) tableSegmentStatus {
	p := h.Plan
	id := h.id()
	out := tableSegmentStatus{ID: id, Revision: h.revision(), Live: pin.live, From: p.From, To: p.To, FromHash: p.FromHash, ToHash: p.ToHash, Fields: p.Fields.names(), Next: h.Through + 1, Through: h.Through, VerifiedThrough: p.From - 1, Segments: h.segments(), Bytes: h.Bytes, State: "stale"}
	if h.Window != nil {
		out.Keep, out.Owner = h.Window.Keep, h.Window.Owner
	}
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
		mark = tableSegmentCheck{revision: h.Checksum, through: p.From - 1, headers: stat, folder: pin.info, trace: h.headerSeed()}
		if pin.live {
			mark.live = h.liveSeed()
		}
		s.checks[id] = mark
	}
	out.Checked, out.VerifiedThrough = mark.checked, mark.through
	switch {
	case mark.damaged != "":
		out.State, out.Message = "damaged", mark.damaged
	case mark.checked < h.segments():
		out.State, out.Message = "resume", "Recheck saved chunks to continue."
	case mark.through != h.Through || mark.bytes != h.Bytes || mark.live != h.Live:
		out.State, out.Message = "damaged", "Saved chunk totals do not match."
	case h.Through == p.To:
		out.State, out.Message = "ready", "All saved chunks checked in this session."
		if pin.live && mark.blocked != "" {
			out.Blocked, out.Message = true, mark.blocked
		}
	case mark.blocked != "":
		out.State, out.Message = "blocked", mark.blocked
		out.BlockedReason = mark.blockedReason
	default:
		out.State, out.Message = "active", "Ready for the next local chunk."
	}
	return out
}

func (s *tableSegments) read(ctx context.Context, query string, req *tableSegmentRequest) (any, int, error) {
	return s.readSegment(ctx, query, req, false)
}

func (s *tableSegments) readSegment(ctx context.Context, query string, req *tableSegmentRequest, live bool) (any, int, error) {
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
	// A resume may finish a committed window or append a shared lookup.
	if req != nil && req.Action != "verify" {
		gatewayIndexFolderMu.Lock()
		defer gatewayIndexFolderMu.Unlock()
	} else {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	}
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
	pin.live = live
	h, err := pin.readHead(id)
	if errors.Is(err, os.ErrNotExist) && req == nil {
		pin.live = true
		h, err = pin.readHead(id)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, 404, fmt.Errorf("saved range is missing")
	}
	if err != nil {
		return nil, 503, err
	}
	if previous != "" && h.revision() != previous {
		return nil, 409, fmt.Errorf("saved progress changed. Reopen this range")
	}
	pin.txFields = !pin.legacyTransactions && h.rangeColumns()
	if pin.txFields {
		if err = pin.pinTransactions(); err != nil {
			return nil, 409, err
		}
	}
	// Browsing may warm the local verification cursor. It must never
	// finish an interrupted release or rebuild any secondary lookup.
	verifyOnly := req != nil && req.Action == "verify"
	if verifyOnly && h.Window != nil && h.Window.Pending != nil {
		return nil, 409, fmt.Errorf("resume the interrupted Live window before reading this range")
	}
	if req == nil && chunk < 0 && !scan.pinned {
		return s.progress(ctx, pin, &h), 200, nil
	}
	status := s.status(pin, &h)
	if pin.live && chunk >= 0 {
		if status.State != "ready" {
			return nil, 409, errors.New(status.Message)
		}
		if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
			return nil, 409, err
		}
	}
	if scan.pinned {
		if status.State != "ready" {
			return nil, 409, fmt.Errorf("check all saved chunks before calculating. %s", status.Message)
		}
		if find != nil {
			// A page may be empty because a match was in an earlier chunk.
			// Recheck bounded sources in full before using a search cursor.
			if err = s.confirmContent(ctx, pin, &h, s.segmentWatches, !s.requiresSegmentWatch(&h)); err != nil {
				return nil, 409, err
			}
			return s.findLocked(ctx, pin, &h, status, *find)
		}
		if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
			return nil, 409, err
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
	// A step has always meant one chunk. Continuous clients may request
	// several at once. Bound bytes and lock time as well as chunk count,
	// and preserve the last checked chunk if the request is cancelled.
	count := 1
	if req != nil && req.MaxChunks != nil {
		count = *req.MaxChunks
		if count < 1 || count > tableResumeMaxChunks {
			return nil, 400, fmt.Errorf("max_chunks must be between 1 and %d", tableResumeMaxChunks)
		}
	}
	end := min(status.Segments, chunk+count)
	started := time.Now()
	left := int64(tableResumeMaxBytes)
	var reader tableChunkReader
	var fields *bitcoinFieldSet
	var ref tableSegmentRef
	for ; chunk < end; chunk++ {
		if err = ctx.Err(); err != nil {
			return nil, 503, err
		}
		ref, err = reader.ref(&h, pin, chunk)
		if err == nil {
			if ref.Bytes > left {
				break
			}
			fields, _, err = h.openChunkRef(ctx, pin, ref)
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, 503, ctx.Err()
			}
			// The immutable object passed its digest check, but its snapshot
			// belongs to another header selection. Do not report disk damage.
			if errors.Is(err, errTableReceiptChain) {
				delete(s.checks, id)
				if req == nil {
					return nil, 409, err
				}
				status.State, status.Message = "stale", err.Error()
				status.Checked, status.VerifiedThrough = 0, h.Plan.From-1
				return status, 200, nil
			}
			if chunk < mark.checked {
				mark.checked, mark.through, mark.bytes = 0, h.Plan.From-1, 0
				mark.trace = h.headerSeed()
				mark.seal = segmentSeal{}
				if pin.live {
					mark.live = h.liveSeed()
				}
			}
			mark.damaged = fmt.Sprintf("Cannot verify saved chunk %d. Restore its original file and recheck.", chunk)
			s.checks[id] = mark
			if req != nil {
				return s.status(pin, &h), 200, nil
			}
			return nil, 409, errors.New(mark.damaged)
		}
		if _, err = fields.verifyLocked(ctx, s.app); err != nil {
			if ctx.Err() != nil {
				return nil, 503, ctx.Err()
			}
			delete(s.checks, id)
			if req != nil {
				status.State, status.Message = "stale", err.Error()
				status.Checked, status.VerifiedThrough = 0, h.Plan.From-1
				return status, 200, nil
			}
			return nil, 409, err
		}
		if req == nil {
			break
		}
		if ref.From != mark.through+1 {
			return nil, 409, errTableSegmentDamage
		}
		s.transactions.remember(ref, fields)
		mark.note(ref, fields)
		mark.checked++
		mark.bytes += ref.Bytes
		mark.through = ref.To
		mark.damaged = ""
		s.checks[id] = mark
		left -= ref.Bytes
		if left == 0 || time.Since(started) >= tableResumeMaxTime {
			break
		}
	}
	if req != nil {
		status = s.progress(ctx, pin, &h)
		if !verifyOnly && !pin.live && status.Checked == status.Segments {
			s.refreshFiniteSecondaries(ctx, pin, &h, status)
		}
		return status, 200, nil
	}
	if scan.bundle {
		return scan.blocks(ctx, fields, status, chunk, q.height)
	}
	result := emptyBitcoinResult()
	result.Bytes, result.Revision = int(ref.Bytes), h.revision()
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
	pin.space = s.space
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

// A full disk can interrupt any stage, including a directory sync after
// replacement. Only report a resumable position if the previous head is
// still the authoritative revision on disk. Never publish a tentative tip.
func (s *tableSegments) spacePauseLocked(ctx context.Context, req tableSegmentRequest, cause error) (any, int, error) {
	if ctx.Err() != nil || !tableStorageFull(cause) {
		return nil, 503, cause
	}
	pin, head, _, err := s.currentLocked(req)
	if err != nil {
		return nil, http.StatusInsufficientStorage, fmt.Errorf("disk space ran out during save. Free space and refresh the range before continuing: %w", err)
	}
	mark := s.checks[req.ID]
	mark.blockedReason = "space"
	mark.blocked = fmt.Sprintf("Not enough disk space. Free space in the index folder and continue from block %d.", head.Through+1)
	s.checks[req.ID] = mark
	return s.status(pin, &head), 200, nil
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
	if err == nil {
		err = checkFieldPin(ctx, pin)
		if err != nil {
			code = 409
		}
	}
	if err == nil {
		// Avoid even the first peer request when there is no room to
		// publish. The exact size is checked again at each file write.
		if spaceErr := pin.checkSpace(pin.path, 1); spaceErr != nil {
			paused, status, issue := s.spacePauseLocked(ctx, req, spaceErr)
			gatewayIndexFolderMu.RUnlock()
			s.app.headerChainMu.RUnlock()
			return paused, status, issue
		}
	}
	gatewayIndexFolderMu.RUnlock()
	s.app.headerChainMu.RUnlock()
	if err != nil {
		return nil, code, err
	}
	maxBlocks := bitcoinFieldMaxBlocks
	if req.MaxBlocks != nil {
		maxBlocks = *req.MaxBlocks
	}
	peers, maxBlocks, err := s.requestBudget(pin, h, maxBlocks, req)
	if err != nil {
		return nil, 400, err
	}
	fields, reason, err := s.app.collectSegment(ctx, h, s.budget, maxBlocks, peers)
	if errors.Is(err, errBitcoinFieldSize) {
		return nil, 413, err
	}
	if err != nil {
		return nil, 409, err
	}
	var data []byte
	if fields != nil {
		if fields.meta.Fields.has("expanded") {
			if err = pin.reflowBlocks(ctx, fields.meta.From, fields.meta.To, fields.meta.Fields, false); err != nil {
				return nil, 409, err
			}
		}
		data, err = fields.encodeLiveSegment()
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
		if err = peers.check(ctx, pin); err != nil {
			return nil, 409, err
		}
		if _, err = fields.verifyLocked(ctx, s.app); err != nil {
			return nil, 409, err
		}
		if err = h.append(ctx, pin, fields, data); err != nil {
			return s.spacePauseLocked(ctx, req, err)
		}
		ref, err := h.ref(pin, h.segments()-1)
		if err != nil {
			return nil, 409, err
		}
		if !pin.legacyTransactions && h.rangeColumns() {
			if err = s.checkWrittenTx(pin, ref, &mark); err != nil {
				return nil, 409, err
			}
		} else {
			mark.seal = segmentSeal{}
		}
		s.transactions.remember(ref, fields)
		mark.note(ref, fields)
		mark.revision, mark.through, mark.bytes, mark.checked = h.Checksum, h.Through, h.Bytes, h.segments()
	}
	mark.blocked = reason
	mark.blockedReason = ""
	if reason != "" {
		mark.blockedReason = "missing"
		if peers != nil && peers.retry {
			mark.blockedReason = "peer"
		}
	}
	s.checks[req.ID] = mark
	status := s.progress(ctx, pin, &h)
	peers.published(ctx, pin, status)
	if fields != nil {
		s.refreshFiniteSecondaries(ctx, pin, &h, status)
	}
	return status, 200, nil
}
func (s *tableSegments) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	live := r.URL.Path == tableLiveRoute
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
		if live && r.ContentLength > 4096 {
			jsonError(w, 413, fmt.Errorf("Live requests must fit in 4096 bytes"))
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
		if keys["keep"] != nil || keys["owner"] != nil {
			if !live || req.Action != "append" || string(keys["keep"]) == "null" ||
				!req.validWindow() || req.Keep == 0 && keys["owner"] != nil {
				jsonError(w, 400, fmt.Errorf("Live append requires keep from 1 to %d with a 64-character lowercase hexadecimal owner, or 0 without an owner", tableWindowMax))
				return
			}
			delete(keys, "keep")
			delete(keys, "owner")
		}
		if keys["share_id"] != nil || keys["share_from"] != nil || keys["share_to"] != nil {
			if !req.validShare() {
				jsonError(w, 400, fmt.Errorf("supply a 32-character lowercase hexadecimal sharing ID and up to 16 heights on a peer-enabled advance or Live append"))
				return
			}
			delete(keys, "share_id")
			delete(keys, "share_from")
			delete(keys, "share_to")
		}
		if flag, ok := keys["allow_peers"]; ok {
			if req.Action != "advance" && req.Action != "append" || string(flag) != "true" && string(flag) != "false" {
				jsonError(w, 400, fmt.Errorf("allow_peers must be a boolean on advance or Live append"))
				return
			}
			delete(keys, "allow_peers")
		}
		if live && req.Action != "append" && req.Action != "resume" && req.Action != "verify" {
			jsonError(w, 400, fmt.Errorf("choose append, resume or verify"))
			return
		}
		if keys["max_chunks"] != nil {
			if req.Action != "resume" && req.Action != "verify" || req.MaxChunks == nil || *req.MaxChunks < 1 || *req.MaxChunks > tableResumeMaxChunks {
				jsonError(w, 400, fmt.Errorf("resume and verify accept max_chunks from 1 to %d", tableResumeMaxChunks))
				return
			}
			delete(keys, "max_chunks")
		}
		switch req.Action {
		case "append":
			previous, err := tableRunString(keys["previous"])
			if !live || len(keys) != 7 || keys["id"] != nil || keys["max_blocks"] != nil || err != nil ||
				previous != "" && !recipeStoreHashValid(previous) {
				jsonError(w, 400, fmt.Errorf("supply Live heights, hashes, fields and the previous revision"))
				return
			}
		case "create":
			if keys["id"] != nil || keys["previous"] != nil || keys["max_blocks"] != nil {
				jsonError(w, 400, fmt.Errorf("create takes a range and fields"))
				return
			}
		case "advance", "resume", "verify":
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
			jsonError(w, 400, fmt.Errorf("choose create, resume, verify or advance"))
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
	case "append":
		output, code, err = s.appendLive(ctx, req)
	case "create":
		output, code, err = s.create(ctx, req)
	case "advance":
		output, code, err = s.advance(ctx, req)
	case "verify":
		output, code, err = s.readSegment(ctx, "", &req, live)
	case "resume":
		output, code, err = s.readSegment(ctx, "", &req, live)
		if status, ok := output.(tableSegmentStatus); err == nil && ok && status.Keep > 0 && status.State == "ready" {
			output, code, err = s.resumeWindow(ctx, status)
		}
	default:
		if live {
			if r.URL.RawQuery != "" {
				jsonError(w, 400, fmt.Errorf("open the Live catalogue without a query"))
				return
			}
			output, code, err = s.readLive(ctx, "", "")
		} else {
			output, code, err = s.read(ctx, r.URL.RawQuery, nil)
		}
	}
	if err != nil {
		jsonError(w, code, err)
		return
	}
	if live {
		writeTableRunJSON(w, output)
	} else {
		writeJSON(w, output)
	}
}
