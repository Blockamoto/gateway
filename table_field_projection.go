package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// A group exists for one bounded scheduler turn. Its byte budget and first
// missing height cap every participant, regardless of storage representation.
// Only the field worker constructs this object. Ordinary requests cannot add
// a sink to another user's range or change an existing peer permission.
type fieldProjectionGroup struct {
	from, end           int64
	only, used, spilled bool
	bulkState           bool
	peers               *tablePeerBudget
	batches             []*locatorBatch
	indices             []int
	state               *stateBatch
	stateIndex          int
	stateErr            error
	display             []byte
	rawBytes            int
}

func (g *fieldProjectionGroup) full() bool {
	if g == nil {
		return false
	}
	limit := int64(12 << 20)
	if g.bulkState {
		limit = 24 << 20
	}
	return g.rawBytes >= 64<<20 || g.state != nil && g.state.charge >= limit
}
func (g *fieldProjectionGroup) project(ctx context.Context, b *blockView, columns ...tableProjection) error {
	if b.Height != g.from+int64(len(g.display)/32) || b.Height > g.end {
		return errStateChanged
	}
	if g.state != nil {
		rule, err := g.state.stateProjection(ctx, b)
		if err != nil {
			g.stateErr = err
			return err
		}
		rule.failure = &g.stateErr
		columns = append(columns, rule)
	}
	if e := projectCheckedBlock(ctx, b, g.batches, columns...); e != nil {
		return e
	}
	var err error
	g.display, err = hex.AppendDecode(g.display, []byte(b.Hash))
	g.rawBytes += len(b.verifiedRaw)
	return err
}

// A storage boundary or a missing input is retriable. Errors from one rule
// cannot mark the column or a different lookup as successfully written.
func (f *fieldRunner) projectionFailure(i int, e error) error {
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return e
	}
	t := &f.view.Tracks[i]
	if tableStorageFull(e) {
		t.State = "waiting"
		t.Message = "Storage paused. " + e.Error()
		f.retry[t.ID] = time.Now().Add(10 * time.Second)
		return nil
	}
	t.State = "error"
	t.Message = e.Error()
	return nil
}

func (f *fieldRunner) advanceProjections(ctx context.Context, c fieldCandidate) error {
	n := int(min(int64(bitcoinFieldMaxBlocks), c.end-c.at+1))
	if n <= 0 {
		return fmt.Errorf("the reviewed field range changed")
	}
	g := &fieldProjectionGroup{from: c.at, end: c.end, only: !c.need.columnar(), stateIndex: -1, display: make([]byte, 0, 32*n)}
	for _, i := range c.projections {
		id := f.view.Tracks[i].ID
		if statefulID(id) {
			state, err := f.beginCoins(ctx)
			if err != nil {
				return f.projectionFailure(i, err)
			}
			state.program = f.pin.program(id)
			g.state, g.stateIndex = state, i
			continue
		}
		g.indices = append(g.indices, i)
		batch := &locatorBatch{ID: id, From: c.at, program: f.pin.program(id)}
		if id == locatorSpenders && f.pin.programs[id] == nil {
			batch.outputs = outputSpend | outputColumnRoles(c.need)
		}
		g.batches = append(g.batches, batch)
	}
	if f.canDerive(g, c) {
		state, err := f.beginCoins(ctx)
		if err != nil {
			return err
		}
		g.state = state
	}
	task, _ := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary)
	// Amortize synchronous state and locator publishes during local catch-up.
	// Leave peer, live-edge and column scheduling at their usual limits.
	// The per-block cancellation checks and staging ceiling still apply.
	if g.state != nil && g.only && !c.peers && !c.live && !c.ahead && !task.deadline.IsZero() {
		g.bulkState = true
		task.deadline = task.deadline.Add(550 * time.Millisecond)
	}
	task.group = g
	ctx = context.WithValue(ctx, fieldWorkKey{}, task)
	var err error
	if g.only {
		// Same collector as native Table columns. Only headers describe this
		// ephemeral batch. No extra source, block or calculation is published.
		req := tableSegmentRequest{Action: "advance", AllowPeers: c.peers}
		for _, share := range f.shares {
			if c.peers && c.at >= share.first && c.at <= share.last {
				req.ShareID, req.ShareFrom, req.ShareTo = share.id, &share.first, &share.last
				break
			}
		}
		plan := tableSegmentHead{Plan: tableSegmentPlan{Fields: 3, From: c.at, To: c.end}, Through: c.at - 1}
		peers, count, e := f.service.requestBudget(f.pin, plan, n, req)
		if e != nil {
			return e
		}
		var blocked string
		var part *bitcoinFieldSet
		part, blocked, err = f.service.app.collectSegment(ctx, plan, bitcoinFieldMaxBytes, count, peers)
		if err == nil && part == nil {
			return errors.New(blocked)
		}
	} else {
		err = g.state.withAmountFiles(func() error { return f.stepColumn(ctx, c) })
	}
	if g.stateErr != nil {
		if g.stateIndex < 0 {
			return fmt.Errorf("Chain State at block %d: %w", g.from+int64(len(g.display)/32), g.stateErr)
		}
		return f.projectionFailure(g.stateIndex, fmt.Errorf("block %d: %w", g.from+int64(len(g.display)/32), g.stateErr))
	}
	if err != nil || g.spilled || len(g.display) == 0 {
		return err
	}
	return f.publishGroup(ctx, g)
}

func (f *fieldRunner) publishGroup(ctx context.Context, g *fieldProjectionGroup) error {
	a := f.service.app
	last := g.from + int64(len(g.display)/32) - 1
	if !g.used || last < g.from || last > g.end || len(g.display)%32 != 0 {
		return errStateChanged
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err := checkFieldPin(ctx, f.pin); err != nil {
		return err
	}
	if err := g.peers.check(ctx, f.pin); err != nil {
		return err
	}
	span := tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: g.from, To: last}
	if _, err := a.verifyTableHashesLocked(ctx, span, g.display); err != nil {
		return err
	}
	published := false
	if g.state != nil && g.stateIndex >= 0 {
		if g.state.head.tip().Height != last {
			return errStateChanged
		}
		if err := f.publishCoins(ctx, g.state); err != nil {
			if e := f.projectionFailure(g.stateIndex, err); e != nil {
				return e
			}
		} else {
			t := &f.view.Tracks[g.stateIndex]
			t.Through = last
			t.Message = fmt.Sprintf("%d %s through block %d.", g.state.head.tip().Rows, t.rowLabel(), last)
			delete(f.retry, t.ID)
			published = true
		}
	}
	// Commit the shared boundaries before using references to them. UI order
	// must not change the representation, or make an uncommitted source live.
	for j, batch := range g.batches {
		if batch.outputs != 0 && j != len(g.batches)-1 {
			k := len(g.batches) - 1
			g.batches[j], g.batches[k] = g.batches[k], g.batches[j]
			g.indices[j], g.indices[k] = g.indices[k], g.indices[j]
			break
		}
	}
	for j, i := range g.indices {
		t := &f.view.Tracks[i]
		h := f.locators[t.ID]
		if g.batches[j].outputs != 0 && t.Keep == 0 {
			if err := g.batches[j].shareOutputKeys(ctx, f.pin); err != nil {
				if e := f.projectionFailure(i, err); e != nil {
					return e
				}
				continue
			}
		}
		if err := h.append(ctx, f.pin, t.fieldRunTrack, g.batches[j]); err != nil {
			if e := f.projectionFailure(i, err); e != nil {
				return e
			}
			continue
		}
		t.Through = last
		t.Message = fmt.Sprintf("Saved positions through block %d.", last)
		delete(f.retry, t.ID)
		published = true
	}
	if g.state != nil && g.stateIndex < 0 {
		if g.state.head.tip().Height != last {
			return errStateChanged
		}
		// A failed sparse publish leaves a retriable gap. Do not commit
		// any derived entries until all three parents are durable.
		for j, i := range g.indices {
			if g.batches[j].ID == locatorSpenders && f.view.Tracks[i].Through < last {
				return nil
			}
		}
		if err := f.publishSecondary(ctx, g.state); err != nil {
			return err
		}
	}
	if g.only && published {
		g.peers.published(ctx, f.pin, tableSegmentStatus{State: "active", Through: last, VerifiedThrough: last})
	}
	return nil
}
