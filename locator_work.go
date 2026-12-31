package main

import (
	"./internal/updateapply"
	"context"
	"fmt"
	"io"
	"os"
)

// The existing field-run controller owns Play, pause, restart, Live, permission
// to fetch and retention. There is no autonomous locator crawler. Input bytes
// are shared by the tracks that actually approved this range and source.
func (h locatorHead) checkCoverage(ctx context.Context, p tableStorePin, v blockHashLookup) error {
	for _, part := range h.Pieces {
		if err := ctx.Err(); err != nil {
			return err
		}
		t, err := v.at(part.To)
		if err != nil || !t.LocalHeader || t.HashDisplay != part.Tip {
			return errLocatorStale
		}
	}
	return h.checkFiles(ctx, p)
}

// Validate one directory snapshot per track. Rewalking every parent of
// every piece on each turn gets progressively more expensive during catch-up.
// The actual piece reader still checks its own path and verifies its bytes.
func (h locatorHead) checkFiles(ctx context.Context, p tableStorePin) error {
	if len(h.Pieces)+len(h.Runs) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.packedLocator(h.ID) {
		if e := p.pinTransactions(); e != nil {
			return e
		}
		if p.book.Format == transactionsFormat {
			return p.checkLocatorRanges(ctx, h)
		}
	}
	path := locatorPath(p, h.ID, "")
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	dir, err := os.Open(path)
	if err != nil {
		return errLocatorDamage
	}
	defer dir.Close()
	opened, err := dir.Stat()
	if err != nil || !opened.IsDir() {
		return errLocatorDamage
	}
	want := make(map[string]int64, len(h.Pieces)+len(h.Runs))
	for _, parts := range [][]locatorPiece{h.Pieces, h.Runs} {
		for _, part := range parts {
			want[part.Name+".loc"] = part.bytes(h.ID)
		}
	}
	for len(want) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, e := dir.ReadDir(256)
		for _, entry := range entries {
			size, ok := want[entry.Name()]
			if !ok {
				continue
			}
			info, err := entry.Info()
			if err != nil || !windowRegularFile(info) || info.Size() != size {
				return errLocatorDamage
			}
			delete(want, entry.Name())
		}
		if e != nil && (e != io.EOF || len(want) > 0) {
			return errLocatorDamage
		}
	}
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(opened, current) {
		return errLocatorDamage
	}
	return ctx.Err()
}

func (f *fieldRunner) readLocatorSources(ctx context.Context, v blockHashLookup) error {
	if f.locators == nil {
		f.locators = make(map[string]locatorHead)
	}
	for i := range f.view.Tracks {
		t := &f.view.Tracks[i]
		if !isLocator(t.ID) || t.State == "error" {
			continue
		}
		if f.restored && trackRole(t.fieldRunTrack) == outputSpend && t.Owner == "" && !t.Secondary {
			continue
		}
		h, err := readLocatorHead(f.pin, t.ID)
		if err == nil {
			err = h.checkCoverage(ctx, f.pin, v)
		}
		if err != nil {
			t.State = "error"
			t.Message = err.Error()
			continue
		}
		f.locators[t.ID] = h
	}
	return ctx.Err()
}

func (f *fieldRunner) locatorCandidate(index int, first, end int64) (fieldCandidate, error) {
	t := &f.view.Tracks[index]
	h, ok := f.locators[t.ID]
	c := fieldCandidate{index: index, need: 3, peers: t.AllowPeers, live: t.Follow || t.Keep > 0, projections: []int{index}}
	if !ok {
		return c, errLocatorDamage
	}
	spans := h.spans(t.Owner)
	c.at, c.end = fieldFirstGap(spans, first, end)
	c.planEnd = c.end
	t.Through = c.at - 1
	c.ahead = t.Follow && (f.phase[t.ID] || c.at > t.To)
	if c.at > end {
		t.State = "complete"
		t.Message = fmt.Sprintf("Locator coverage through block %d.", end)
		if t.Follow {
			t.State = "following"
			f.phase[t.ID] = true
		}
		return c, nil
	}
	t.State = "indexing"
	t.Message = fmt.Sprintf("Locating records at block %d.", c.at)
	if t.Keep > 0 && len(spans) > 0 && spans[len(spans)-1].To >= c.at {
		return c, fmt.Errorf("the rolling locator window has already passed this range. Choose a permanent range or review the saved window")
	}
	return f.waitForBody(c, t), nil
}

func (f *fieldRunner) waitForBody(c fieldCandidate, t *fieldRunProgress) fieldCandidate {
	raw := f.raw
	if raw.locked() && (raw.Follow || c.at <= raw.To) {
		if c.at < raw.From {
			c.end = min(c.end, raw.From-1)
		} else {
			c.peers = false
			if c.at > raw.Through {
				t.State = "waiting"
				t.Message = fmt.Sprintf("Waiting for Raw blocks at %d.", c.at)
			} else {
				c.end = min(c.end, raw.Through)
			}
		}
	}
	// A live rolling block job owns acquisition for its own window too.
	for i := range f.view.Tracks {
		src := &f.view.Tracks[i]
		if src.ID != "source.block" || src.Keep == 0 || src.State == "error" || c.at < src.From || !src.Follow && c.at > src.To {
			continue
		}
		last := src.To
		if src.Follow {
			last = max(last, f.tip)
		}
		if c.at < last-int64(src.Keep)+1 {
			c.end = min(c.end, last-int64(src.Keep))
			continue
		}
		c.peers = false
		if src.Through < c.at {
			t.State = "waiting"
			t.Message = fmt.Sprintf("Waiting for retained block %d.", c.at)
		} else {
			c.end = min(c.end, src.Through)
		}
	}
	return c
}
