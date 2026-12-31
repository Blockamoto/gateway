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
// One examination of the selected tracks holds both read locks. The
// catalogue, header anchors and file directories are common to that
// examination. Every owner still has to prove its own tips and sections.
// Drop this object before releasing either lock.
type locatorChecks struct {
	pin     tableStorePin
	chain   blockHashLookup
	anchors map[int64]string
	volumes map[int]*txFileDirectory
}

func (c *locatorChecks) read(ctx context.Context, id string) (locatorHead, error) {
	if c.pin.packedLocator(id) {
		if e := c.pin.pinTransactions(); e != nil {
			return locatorHead{}, e
		}
	}
	h, e := readLocatorHead(c.pin, id)
	if e == nil {
		e = c.coverage(ctx, h)
	}
	return h, e
}

func (h locatorHead) checkCoverage(ctx context.Context, p tableStorePin, v blockHashLookup) error {
	c := locatorChecks{pin: p, chain: v}
	return c.coverage(ctx, h)
}

func (c *locatorChecks) coverage(ctx context.Context, h locatorHead) error {
	for _, part := range h.Pieces {
		if err := ctx.Err(); err != nil {
			return err
		}
		anchor, ok := c.anchors[part.To]
		if !ok {
			t, err := c.chain.at(part.To)
			if err != nil || !t.LocalHeader {
				return errLocatorStale
			}
			anchor = t.HashDisplay
			if c.anchors == nil {
				c.anchors = make(map[int64]string)
			}
			c.anchors[part.To] = anchor
		}
		if anchor != part.Tip {
			return errLocatorStale
		}
	}
	return c.files(ctx, h)
}

// The actual piece reader still checks its own path and verifies its bytes.
func (h locatorHead) checkFiles(ctx context.Context, p tableStorePin) error {
	c := locatorChecks{pin: p}
	return c.files(ctx, h)
}

func (c *locatorChecks) files(ctx context.Context, h locatorHead) error {
	p := c.pin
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
			if c.volumes == nil {
				c.volumes = make(map[int]*txFileDirectory)
			}
			return p.checkLocatorRanges(ctx, h, c.volumes)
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
	checks := locatorChecks{pin: f.pin, chain: v}
	for i := range f.view.Tracks {
		t := &f.view.Tracks[i]
		if !isLocator(t.ID) || t.State == "error" {
			continue
		}
		if f.restored && trackRole(t.fieldRunTrack) == outputSpend && t.Owner == "" && !t.Secondary {
			continue
		}
		h, err := checks.read(ctx, t.ID)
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
