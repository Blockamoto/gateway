package main

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"time"
)

const (
	tableSharedLifetime = 10 * time.Minute
	tableSharedBytes    = 64_000_000
	tableSharedRounds   = 64
)

var tableShareID = regexp.MustCompile("^[0-9a-f]{32}$")

// A random ID groups only explicitly approved readers in this Table
// service. No body from a round enters the legacy MRU or any Raw store.
// The owner on tablePeerHandoff binds every round to the folder and settings.
type tableSharedRound struct {
	from, to int64
	until    time.Time
	bodies   map[int64]tablePeerPayload
}

func (p *tablePeerBudget) sharedActive() bool { return p != nil && p.round != nil }

func (p *tablePeerBudget) cachedShared(target blockTarget) []byte {
	if !p.sharedActive() {
		return nil
	}
	r := p.source
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rounds[p.shareID] != p.round || !r.owner.same(p.owner) || !time.Now().Before(p.round.until) {
		return nil
	}
	body := p.round.bodies[target.Height]
	if body.hash != target.HashRaw {
		return nil
	}
	return body.raw
}

func (req tableSegmentRequest) validShare() bool {
	return req.AllowPeers && (req.Action == "advance" || req.Action == "append") &&
		tableShareID.MatchString(req.ShareID) && req.ShareFrom != nil && req.ShareTo != nil &&
		tableSegmentRange(*req.ShareFrom, *req.ShareTo) && *req.ShareTo-*req.ShareFrom < 16
}

func (s *tableSegments) requestBudget(pin tableStorePin, h tableSegmentHead, maxBlocks int, req tableSegmentRequest) (*tablePeerBudget, int, error) {
	if req.ShareID == "" && req.ShareFrom == nil && req.ShareTo == nil {
		return s.peerBudget(pin, h, maxBlocks, req.AllowPeers), maxBlocks, nil
	}
	if !req.validShare() || h.Through+1 < *req.ShareFrom || h.Through >= *req.ShareTo {
		return nil, 0, fmt.Errorf("next block must be inside the approved sharing range")
	}
	maxBlocks = min(maxBlocks, int(*req.ShareTo-h.Through))
	p := s.peerBudget(pin, h, maxBlocks, req.AllowPeers)
	if p == nil {
		return nil, 0, fmt.Errorf("only block-backed fields can share peer downloads")
	}
	r := p.source
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.pruneShared(now)
	if r.rounds == nil {
		r.rounds = make(map[string]*tableSharedRound)
	}
	round := r.rounds[req.ShareID]
	if round == nil {
		if len(r.rounds) >= tableSharedRounds {
			return nil, 0, fmt.Errorf("too many active Table sharing ranges")
		}
		round = &tableSharedRound{from: *req.ShareFrom, to: *req.ShareTo, bodies: make(map[int64]tablePeerPayload)}
		r.rounds[req.ShareID] = round
	} else if round.from != *req.ShareFrom || round.to != *req.ShareTo {
		return nil, 0, fmt.Errorf("Table sharing range changed")
	}
	round.until = now.Add(tableSharedLifetime)
	if r.sharedTimer == nil {
		r.sharedTimer = time.AfterFunc(tableSharedLifetime, r.expireShared)
	}
	p.round, p.shareID = round, req.ShareID
	return p, maxBlocks, nil
}

// Called with the handoff lock held. Expiry never touches the filesystem.
func (r *tablePeerHandoff) pruneShared(now time.Time) {
	for id, round := range r.rounds {
		if !now.Before(round.until) {
			delete(r.rounds, id)
		}
	}
}

func (r *tablePeerHandoff) expireShared() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.pruneShared(now)
	r.sharedTimer = nil
	if len(r.rounds) == 0 {
		return
	}
	next := now.Add(tableSharedLifetime)
	for _, round := range r.rounds {
		if round.until.Before(next) {
			next = round.until
		}
	}
	r.sharedTimer = time.AfterFunc(time.Until(next), r.expireShared)
}

// The Table request slot serializes admissions. Count unpublished copies in
// this request too. Older legacy entries yield before any active round.
func (p *tablePeerBudget) spaceForCopy(size int) bool {
	r := p.source
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, body := range p.pending {
		size += len(body.raw)
	}
	for _, round := range r.rounds {
		for _, body := range round.bodies {
			size += len(body.raw)
		}
	}
	if size > tableSharedBytes {
		return false
	}
	for i, body := range r.recent {
		size += len(body.raw)
		if size > tableSharedBytes {
			clear(r.recent[i:])
			break
		}
	}
	return true
}

func (s *tableSegments) releaseShared(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, 256) {
		return
	}
	var fields map[string]string
	if r.URL.RawQuery != "" || recipeValidateJSON(raw) != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 1 || !tableShareID.MatchString(fields["share_id"]) {
		jsonError(w, 400, fmt.Errorf("supply one sharing ID"))
		return
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-r.Context().Done():
		jsonError(w, 503, r.Context().Err())
		return
	}
	if handoff := s.peerBodies; handoff != nil {
		handoff.mu.Lock()
		delete(handoff.rounds, fields["share_id"])
		handoff.mu.Unlock()
	}
	writeJSON(w, map[string]bool{"released": true})
}
