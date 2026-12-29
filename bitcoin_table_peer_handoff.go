package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"
)

// Share only recently verified payloads between explicitly approved field
// requests. The downloader coalesces simultaneous readers, then releases the
// job. A different column of the same block may arrive after that release.
// This handoff never registers a block as retained, cached or available to
// other readers. Even another Table service starts empty.
const tablePeerLifetime = time.Minute

type tablePeerPayload struct {
	hash   [32]byte
	height int64
	raw    []byte
	until  time.Time
}

type tablePeerOwner struct {
	path, settings, namespace string
	folder                    os.FileInfo
}

func (o tablePeerOwner) same(other tablePeerOwner) bool {
	return o.settings == other.settings && o.sameStore(other)
}

func (o tablePeerOwner) sameStore(other tablePeerOwner) bool {
	return o.path == other.path && o.namespace == other.namespace && o.folder != nil && other.folder != nil && os.SameFile(o.folder, other.folder)
}

func tablePeersOwner(pin tableStorePin) tablePeerOwner {
	return tablePeerOwner{pin.path, pin.app.blockSourceSettingsKey(), pin.namespace, pin.info}
}

type tablePeerHandoff struct {
	rounds      map[string]*tableSharedRound
	sharedTimer *time.Timer
	mu          sync.Mutex
	owner       tablePeerOwner
	recent      [tablePeerMaxBlocks]tablePeerPayload
	timer       *time.Timer
}

func (r *tablePeerHandoff) lookup(owner tablePeerOwner, target blockTarget) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.owner.same(owner) {
		return nil
	}
	now := time.Now()
	for _, body := range r.recent {
		if body.height == target.Height && body.hash == target.HashRaw && now.Before(body.until) {
			return body.raw
		}
	}
	return nil
}

// One timer only. Expiry releases the payload even when the profile goes
// idle. Timer work neither opens files nor touches the network or app.
func (r *tablePeerHandoff) expire() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.timer = nil
	now := time.Now()
	for i := len(r.recent) - 1; i >= 0; i-- {
		if now.Before(r.recent[i].until) {
			r.timer = time.AfterFunc(time.Until(r.recent[i].until), r.expire)
			return
		}
		r.recent[i] = tablePeerPayload{}
	}
}

func (s *tableSegments) peerBudget(pin tableStorePin, h tableSegmentHead, maxBlocks int, allowed bool) *tablePeerBudget {
	if !allowed || !h.Plan.Fields.body() || h.Plan.Fields.has("expanded") {
		return nil
	}
	if s.peerBodies == nil {
		s.peerBodies = &tablePeerHandoff{}
	}
	owner := tablePeersOwner(pin)
	r := s.peerBodies
	r.mu.Lock()
	if !r.owner.same(owner) {
		clear(r.recent[:])
		clear(r.rounds)
		r.owner = owner
	}
	r.mu.Unlock()
	// Cap total peer wait at 60 of the handler's 90 seconds. Single
	// heights can wait longer for a slow full block.
	slots := min(tablePeerMaxBlocks, maxBlocks, int(h.Plan.To-h.Through))
	wait := min(30*time.Second, 60*time.Second/time.Duration(max(1, slots)))
	return &tablePeerBudget{source: r, owner: owner, wait: wait}
}

func (p *tablePeerBudget) check(ctx context.Context, pin tableStorePin) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p != nil && p.blocks > 0 {
		current := tablePeersOwner(pin)
		if !p.owner.sameStore(current) {
			return fmt.Errorf("the selected folder changed. Review and start again")
		}
		if p.owner.settings != current.settings {
			return errTablePeerSettings
		}
	}
	return nil
}

// Bytes only enter the handoff after the exact segment revision was
// published and verified. A late cancellation, changed folder or failing
// final check must not make discarded work reusable.
func (p *tablePeerBudget) published(ctx context.Context, pin tableStorePin, status tableSegmentStatus) {
	if p == nil || len(p.pending) == 0 || p.check(ctx, pin) != nil ||
		(status.State != "ready" && status.State != "active" && status.State != "blocked") || status.VerifiedThrough != status.Through {
		return
	}
	r := p.source
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil || !r.owner.same(p.owner) {
		return
	}
	now := time.Now()
	for _, body := range p.pending {
		if body.height > status.Through {
			continue
		}
		if p.sharedActive() {
			if r.rounds[p.shareID] == p.round && now.Before(p.round.until) && body.height >= p.round.from && body.height <= p.round.to {
				p.round.bodies[body.height] = body
				p.round.until = now.Add(tableSharedLifetime)
			}
			continue
		}
		if !now.Before(body.until) {
			continue
		}
		copy(r.recent[1:], r.recent[:len(r.recent)-1])
		r.recent[0] = body
		if r.timer == nil {
			r.timer = time.AfterFunc(time.Until(body.until), r.expire)
		}
	}
}
