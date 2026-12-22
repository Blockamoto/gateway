package main

import (
	"./internal/updateapply"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

// The existing field-run controller owns Play, pause, restart, Live, permission
// to fetch and retention. There is no autonomous locator crawler. Input bytes
// are shared by the tracks that actually approved this range and source.
func (h locatorHead) checkCoverage(ctx context.Context, p tableStorePin, v blockHashLookup) error {
	for _, part := range slices.Concat(h.Pieces, h.Runs) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !part.Search {
			t, err := v.at(part.To)
			if err != nil || !t.LocalHeader || t.HashDisplay != part.Tip {
				return errLocatorStale
			}
		}
		path := locatorPath(p, h.ID, part.Name+".loc")
		if err := updateapply.CheckPath(path); err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != part.bytes(h.ID) {
			return errLocatorDamage
		}
	}
	return nil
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
	c := fieldCandidate{index: index, need: 3, peers: t.AllowPeers, live: t.Follow || t.Keep > 0, locatorTracks: []int{index}}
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
	return c, nil
}

func (f *fieldRunner) advanceLocators(ctx context.Context, c fieldCandidate) error {
	a := f.service.app
	n := int(min(int64(bitcoinFieldMaxBlocks), c.end-c.at+1))
	if n <= 0 {
		return fmt.Errorf("locator range changed. Review the selected fields")
	}
	req := tableSegmentRequest{Action: "advance", AllowPeers: c.peers}
	for _, share := range f.shares {
		if c.peers && c.at >= share.first && c.at <= share.last {
			req.ShareID, req.ShareFrom, req.ShareTo = share.id, &share.first, &share.last
			break
		}
	}
	plan := tableSegmentHead{Plan: tableSegmentPlan{Fields: 3, From: c.at, To: c.end}, Through: c.at - 1}
	peers, n, err := f.service.requestBudget(f.pin, plan, n, req)
	if err != nil {
		return err
	}
	headers, err := a.tableHeaderBatch(ctx, c.at, c.at+int64(n)-1)
	if err != nil {
		return err
	}
	batches := make([]*locatorBatch, len(c.locatorTracks))
	for j, i := range c.locatorTracks {
		batches[j] = &locatorBatch{ID: f.view.Tracks[i].ID, From: c.at}
	}
	deadline := time.Now().Add(1200 * time.Millisecond)
	rawBytes := 0
	for j := 0; j < n; j++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		if j > 0 && (rawBytes >= 64<<20 || time.Now().After(deadline) || peers.full()) {
			break
		}
		height := c.at + int64(j)
		target := columnTarget(height, headers[j*80:(j+1)*80])
		body, e := a.tableOpenBlock(ctx, target, false)
		if errors.Is(e, errTableMissing) {
			body, e = a.openSavedBitcoinTableBlock(ctx, target, new(nativeTableHint))
		}
		if errors.Is(e, errTableMissing) && peers != nil {
			body, e = peers.open(ctx, a, target)
		}
		if errors.Is(e, errTableMissing) {
			if j > 0 {
				break
			}
			message := "Supply it locally or stop and allow peer retrieval."
			if peers != nil && peers.issue != "" {
				message = peers.issue
			}
			return fmt.Errorf("Missing local block %d. %s", height, message)
		}
		if e != nil {
			return fmt.Errorf("block %d: %w", height, e)
		}
		if !bytes.Equal(body.view.verifiedRaw[:min(80, len(body.view.verifiedRaw))], target.ExpectedHeader) {
			return errLocatorStale
		}
		rawBytes += len(body.view.verifiedRaw)
		if e = appendLocatorBlock(&body.view, batches...); e != nil {
			return fmt.Errorf("block %d: %w", height, e)
		}
	}
	count := len(batches[0].Blocks)
	if count == 0 {
		return errLocatorDamage
	}
	last := c.at + int64(count) - 1
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err = checkFieldPin(ctx, f.pin); err != nil {
		return err
	}
	if err = peers.check(ctx, f.pin); err != nil {
		return err
	}
	// Compare every height with the checked chain at publication time.
	display := make([]byte, 0, count*32)
	for _, data := range batches[0].Blocks {
		for i := 31; i >= 0; i-- {
			display = append(display, data[i])
		}
	}
	span := tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: c.at, To: last}
	if _, err = a.verifyTableHashesLocked(ctx, span, display); err != nil {
		return err
	}
	for j, i := range c.locatorTracks {
		t := &f.view.Tracks[i]
		h := f.locators[t.ID]
		if err = h.append(ctx, f.pin, t.fieldRunTrack, batches[j]); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if tableStorageFull(err) {
				return err
			}
			t.State = "error"
			t.Message = err.Error()
			continue
		}
		t.Through = last
		t.Message = fmt.Sprintf("Saved positions through block %d.", last)
		delete(f.retry, t.ID)
	}
	peers.published(ctx, f.pin, tableSegmentStatus{State: "active", Through: last, VerifiedThrough: last})
	return nil
}
