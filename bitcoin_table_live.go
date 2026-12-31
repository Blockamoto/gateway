package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	tableLiveRoute     = "/api/v1/table/live"
	tableLiveRunsRoute = tableLiveRoute + "/calculations"
)

// An unlimited Live series has a fixed origin and an open upper bound. Domain
// separation leaves every pre-existing finite plan and file unchanged.
func (p tableSegmentPlan) liveID() string {
	p.To, p.ToHash = p.From, p.FromHash
	return recipeStoreHash([]byte("gateway.table-live/1\x00" + p.id()))
}

func (h *tableSegmentHead) id() string {
	if h.Window != nil {
		return h.Plan.windowID(h.Window.Owner, h.Window.Keep)
	}
	if h.Live != "" {
		return h.Plan.liveID()
	}
	return h.Plan.id()
}

func (h *tableSegmentHead) revision() string {
	if h.Live != "" {
		return h.Live
	}
	return h.Checksum
}

// A receipt commits to an exact ordered prefix. The ref includes a hash
// of the actual block data, the height bounds and the encoded byte count.
// Start from the series ID so an identical chunk in another track cannot
// be substituted. Cold resume recomputes the chain from verified objects.
func tableLiveNext(previous string, ref tableSegmentRef) string {
	b, _ := json.Marshal(ref)
	return recipeStoreHash(append([]byte(previous), b...))
}

// Called before collecting data and again at publication. The saved head
// always ends on the last complete height, even after an interrupted fetch.
func (s *tableSegments) liveHeadLocked(ctx context.Context, pin tableStorePin, plan tableSegmentPlan, req tableSegmentRequest) (tableSegmentHead, int, error) {
	if err := checkFieldPin(ctx, pin); err != nil {
		return tableSegmentHead{}, 409, err
	}
	id := plan.liveID()
	if req.Keep > 0 {
		id = plan.windowID(req.Owner, req.Keep)
	}
	h, err := pin.readHead(id)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if req.Previous != "" {
			return h, 409, fmt.Errorf("the Live source is missing. Reopen Live data")
		}
		ids, e := pin.listHeads()
		if e != nil {
			return h, 503, e
		}
		if len(ids) >= tableSegmentMaxHeads {
			return h, 409, fmt.Errorf("this profile has reached its %d Live source limit", tableSegmentMaxHeads)
		}
		h = tableSegmentHead{Plan: plan, Through: plan.From - 1, Live: id}
		if req.Keep > 0 {
			h.Window = &tableLiveWindow{Owner: req.Owner, Keep: req.Keep, Seed: id}
		}
		// Failed first appends must leave neither a saved head nor a cursor.
		defer delete(s.checks, id)
	case err != nil:
		return h, 503, err
	case req.Previous != h.Live || plan.To <= h.Through:
		return h, 409, fmt.Errorf("saved Live progress changed. Reopen this source")
	}
	if req.Keep > 0 && (h.Window == nil || h.Window.Owner != req.Owner || h.Window.Keep != req.Keep ||
		plan.From != h.Plan.From || plan.FromHash != h.Plan.FromHash || plan.To != h.Through+1) {
		return h, 409, fmt.Errorf("continue the same rolling window at its next selected height")
	}
	if h.Window != nil && h.Window.Pending != nil {
		return h, 409, fmt.Errorf("resume the rolling window to finish checking its previous release")
	}
	status := s.progress(ctx, pin, &h)
	if status.State != "ready" && !(h.segments() == 0 && status.State == "active") {
		return h, 409, errors.New(status.Message)
	}
	target, err := s.app.blockHashTargetLocked(plan.To)
	if err != nil || !target.LocalHeader || target.HashDisplay != plan.ToHash {
		return h, 409, fmt.Errorf("the selected Live end header is missing or has changed")
	}
	h.Plan = plan
	return h, 200, nil
}

func (s *tableSegments) appendLive(ctx context.Context, req tableSegmentRequest) (any, int, error) {
	if !req.validWindow() {
		return nil, 400, fmt.Errorf("invalid Live window or owner")
	}
	fields, err := parseBitcoinFields(req.Fields)
	if fields.has("expanded") {
		return nil, 400, errLegacyExpansion
	}
	if err != nil {
		return nil, 400, err
	}
	if req.From == nil || req.To == nil || !tableSegmentRange(*req.From, *req.To) ||
		!recipeStoreHashValid(req.FromHash) || !recipeStoreHashValid(req.ToHash) {
		return nil, 400, fmt.Errorf("supply a Live origin and end height with both selected header hashes, up to %d heights", tableSegmentMaxPages*tableSegmentPageSize)
	}
	select {
	case bitcoinFieldWriter <- struct{}{}:
		defer func() { <-bitcoinFieldWriter }()
	default:
		return nil, 409, fmt.Errorf("another Bitcoin field save is in progress")
	}
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, *req.From, *req.To, req.FromHash, req.ToHash, fields}
	s.app.headerChainMu.RLock()
	gatewayIndexFolderMu.RLock()
	pin, err := s.app.pinTableStoreLocked()
	pin.space = s.space
	pin.live = true
	var h tableSegmentHead
	code := 503
	if err == nil {
		h, code, err = s.liveHeadLocked(ctx, pin, plan, req)
	}
	gatewayIndexFolderMu.RUnlock()
	s.app.headerChainMu.RUnlock()
	if err != nil {
		return nil, code, err
	}

	peers, maxBlocks, err := s.requestBudget(pin, h, bitcoinFieldMaxBlocks, req)
	if err != nil {
		return nil, 400, err
	}
	part, blocked, err := s.app.collectSegment(ctx, h, s.budget, maxBlocks, peers)
	if errors.Is(err, errBitcoinFieldSize) {
		return nil, 413, err
	}
	if err != nil {
		return nil, 409, err
	}
	if part == nil {
		return nil, 409, errors.New(blocked)
	}
	if part.meta.Fields.has("expanded") {
		if err = pin.reflowBlocks(ctx, part.meta.From, part.meta.To, part.meta.Fields, false); err != nil {
			return nil, 409, err
		}
	}
	data, err := part.encodeLiveSegment()
	if err != nil {
		return nil, 500, err
	}

	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err = pin.check(); err != nil {
		return nil, 503, err
	}
	h, code, err = s.liveHeadLocked(ctx, pin, plan, req)
	if err != nil {
		return nil, code, err
	}
	if err = peers.check(ctx, pin); err != nil {
		return nil, 409, err
	}
	if _, err = part.verifyLocked(ctx, s.app); err != nil {
		return nil, 409, err
	}
	id := h.id()
	mark := s.checks[id]
	proof := s.beginLiveAppend(pin, &h, mark)
	if proof != nil {
		defer proof.watch.close()
		pin.observeTemp = proof.record
	}
	if h.Window != nil {
		if err = s.appendWindow(ctx, pin, &h, &mark, part, data); err != nil {
			return nil, 503, err
		}
	} else if err = h.append(ctx, pin, part, data); err != nil {
		return nil, 503, err
	}
	ref, err := h.ref(pin, h.segments()-1)
	if err != nil {
		return nil, 409, err
	}
	if h.Window == nil {
		s.transactions.remember(ref, part)
	}
	if req.Previous == "" {
		s.status(pin, &h)
		mark = s.checks[id]
	}
	// Force a fresh check of the written bucket even on a delayed event
	// or an already present object left by an interrupted publication.
	pin.observeTemp = nil
	if !pin.legacyTransactions && h.rangeColumns() {
		if err = s.checkWrittenTx(pin, ref, &mark); err != nil {
			return nil, 409, err
		}
	} else if proof != nil && proof.confirm(ctx, &h, ref, data) {
		mark.seal = proof.after
	} else {
		s.invalidateLiveBucket(&mark, ref.Hash, len(h.Tail) == 0)
		if ref.Shape != "" {
			s.invalidateLiveBucket(&mark, ref.Shape, false)
		}
	}
	mark.note(ref, part)
	mark.revision, mark.through, mark.bytes, mark.checked = h.Checksum, h.Through, h.Bytes, h.segments()
	mark.blocked = blocked
	s.checks[id] = mark
	status := s.progress(ctx, pin, &h)
	if h.Window != nil && h.Window.Pending != nil {
		if status.State == "ready" {
			status, err = s.finishWindow(ctx, pin, &h)
			if err != nil {
				return nil, 503, err
			}
		} else {
			// A cancellation or unavailable watch just after publication must
			// leave an explicit resume step, even in the same process.
			delete(s.checks, id)
			status.Checked, status.VerifiedThrough = 0, status.From-1
		}
	}
	peers.published(ctx, pin, status)
	if status.State == "ready" {
		s.refreshLiveSecondaries(ctx, pin, &h)
	}
	return status, 200, nil
}

func (s *tableSegments) invalidateLiveBucket(mark *tableSegmentCheck, hash string, sealedPage bool) {
	bucket := tableLiveBucket(hash)
	if prior := s.liveWatches.live[bucket]; prior != nil {
		prior.close()
	}
	if s.liveWatches.data != nil && (s.liveWatches.live[bucket] == nil || sealedPage) {
		// An unseen bucket needs its own guard before a warm read can
		// trust the new chunk. Do not wait for a parent directory event.
		s.liveWatches.data.close()
	}
	mark.seal.data = nil
	mark.seal.live[bucket] = nil
}

const tableLiveDigits = "0123456789abcdef"

func tableLiveBucket(hash string) int {
	return strings.IndexByte(tableLiveDigits, hash[0])
}

// A tip changes the data tree by design. Keep independent guards on its
// sixteen direct buckets so writing one cannot invalidate every earlier
// chunk. The parent watches bucket creation, replacement and removal.
// A missing guard for any existing directory disables the whole shortcut.
func (s *tableSegments) liveSegmentWatches(pin tableStorePin) segmentSeal {
	w := &s.liveWatches
	dir := filepath.Join(pin.segmentsDir(), "data")
	w.headers = w.headers.refresh(filepath.Dir(s.app.headersPath), false)
	prior := w.data
	w.data = prior.refresh(dir, false)
	if w.data == nil {
		return segmentSeal{headers: w.headers}
	}
	for i, old := range w.live {
		if prior == w.data {
			if old == nil || !old.closed && old.event.clean() {
				continue
			}
			// A Linux signal may have drained its queue. A second probe
			// must never resurrect the generation that just changed.
			old.close()
		}
		path := filepath.Join(dir, tableLiveDigits[i:i+1])
		w.live[i] = old.refresh(path, false)
		if w.live[i] == nil {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				w.data.close()
				w.data = nil
				return segmentSeal{headers: w.headers}
			}
		}
	}
	return *w
}
