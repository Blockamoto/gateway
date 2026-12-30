package main

import (
	"context"
	"fmt"
)

// An anchor refers to the selected headers, never the presence of optional
// retained block bodies. A gap or an unavailable header cannot prove a fork.
func (h stateHead) common(v blockHashLookup) (int64, error) {
	if len(h.Frames) == 0 {
		return -1, nil
	}
	if v.headerCount < 1 {
		return -1, fmt.Errorf("waiting for checked block headers")
	}
	for i := len(h.Frames) - 1; i >= 0; i-- {
		item := h.Frames[i]
		if item.Height >= v.headerCount {
			continue
		}
		x, e := v.at(item.Height)
		if e != nil || !x.LocalHeader {
			return -1, fmt.Errorf("cannot verify the state checkpoint at block %d", item.Height)
		}
		if x.HashDisplay == item.Hash {
			return item.Height, nil
		}
	}
	return -1, errStateBranch
}
func (f *fieldRunner) readCoinSource(ctx context.Context, v blockHashLookup, t *fieldRunProgress) error {
	return f.pin.readCoins(ctx, func(_ *tableStateDB, h stateHead) error {
		policy, err := f.pin.statePolicyFor(h, t.fieldRunTrack)
		if err != nil {
			return err
		}
		if t.Recipe != "" {
			t.NoUndo = policy.Depth == 0
			t.UndoLimit = &policy.Depth
		}
		common, e := h.common(v)
		if e != nil {
			return e
		}
		f.coinHead, f.coinFork = h, common
		t.Through = common
		return nil
	})
}

func (f *fieldRunner) coinCandidate(index int, end int64) (fieldCandidate, error) {
	t := &f.view.Tracks[index]
	if t.Follow {
		end = f.tip
	}
	t.First, t.Target = 0, end
	tip := f.coinHead.tip()
	c := fieldCandidate{index: index, at: tip.Height + 1, end: end, planEnd: end, peers: t.AllowPeers, need: 3, live: t.Follow}
	if f.coinFork < tip.Height {
		if end < f.coinFork {
			return c, fmt.Errorf("the index will recover to block %d. Choose that height or a later target", f.coinFork)
		}
		c.at, c.end, c.rewindState, c.ahead = 0, 0, true, true
		t.State = "indexing"
		t.Message = fmt.Sprintf("Restoring the selected chain at block %d.", f.coinFork)
		return c, nil
	}
	if end < tip.Height {
		return c, fmt.Errorf("the index already represents block %d. Choose that height or a later target", tip.Height)
	}
	t.Through = tip.Height
	if c.at > end {
		t.State = "complete"
		if t.Follow {
			t.State = "following"
			f.phase[t.ID] = true
		}
		t.Message = fmt.Sprintf("%d %s at block %d.", tip.Rows, t.rowLabel(), tip.Height)
		return c, nil
	}
	c.projections = []int{index}
	c.ahead = t.Follow && (f.phase[t.ID] || c.at > t.To)
	t.State = "indexing"
	t.Message = fmt.Sprintf("Applying blocks in order from %d.", c.at)
	return f.waitForBody(c, t), nil
}

// Rewind only on Play or during an approved run. Discover the common point
// before touching any row. Work backwards in bounded chunks; intermediate
// old-branch checkpoints remain unavailable to the lookup API.
func (f *fieldRunner) rewindCoins(ctx context.Context, c fieldCandidate) error {
	a := f.service.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return e
	}
	defer v.close()
	through, e := f.coinHead.common(v)
	if e != nil {
		return e
	}
	if through == f.coinHead.tip().Height {
		return nil
	}
	b, e := f.openCoins(ctx)
	if e != nil {
		return e
	}
	for b.head.tip().Height > through && b.charge < 16<<20 {
		if e = b.rewind(ctx); e != nil {
			return e
		}
	}
	if e = f.publishCoins(ctx, b); e != nil {
		return e
	}
	t := &f.view.Tracks[c.index]
	t.Through = min(through, b.head.tip().Height)
	t.Message = fmt.Sprintf("Recovery saved through block %d. Checking the selected branch.", b.head.tip().Height)
	return nil
}

func (f *fieldRunner) beginCoins(ctx context.Context) (*stateBatch, error) {
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if e := checkFieldPin(ctx, f.pin); e != nil {
		return nil, e
	}
	return f.openCoins(ctx)
}
