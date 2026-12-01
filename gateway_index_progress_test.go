package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGatewayIndexProgressAsset(t *testing.T) {
	a := &app{}
	w := httptest.NewRecorder()
	a.handleShellAsset(w, httptest.NewRequest("GET", "http://127.0.0.1:9090/shell/index-progress.js", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("GatewayIndexProgress")) {
		t.Fatal("compiled index progress model asset unavailable", w.Code)
	}
}

func TestIndexProgressChainObservationChecksCachedTipAndRunAnchors(t *testing.T) {
	a, _, hashes := timelineFixture(t, 4)
	view := indexStatusView{
		Observation: statusObservation("progress", time.Now(), false),
		Timeline:    indexTimelineView{TipKnown: true, TipHeight: 3, TipHash: hashes[3]},
		Run: indexRunDocument{Run: &indexRunRecord{State: "paused", TargetHeight: 3, TargetHash: hashes[3], Consumers: []indexRunProgress{
			{Index: "tx-locator", State: "paused", From: 1, To: 3, Height: 2, BlockHash: hashes[2]},
		}}},
	}
	before, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	a.observeIndexProgressChain(&view)
	if !view.Observation.DetailsChainCurrent || !view.Observation.RunChainCurrent {
		t.Fatal("selected anchors should verify", view.Observation)
	}
	view.Timeline.TipHeight, view.Timeline.TipHash = 2, hashes[2]
	a.observeIndexProgressChain(&view)
	if view.Observation.DetailsChainCurrent || !view.Observation.RunChainCurrent {
		t.Fatal("advancing tip must expire cached coverage while preserving an anchored run", view.Observation)
	}
	view.Timeline.TipHeight, view.Timeline.TipHash = 3, strings.Repeat("0", 64)
	a.observeIndexProgressChain(&view)
	if view.Observation.DetailsChainCurrent {
		t.Fatal("same-height cached fork must expire")
	}
	view.Timeline.TipHash = hashes[3]
	view.Run.Run.Consumers[0].BlockHash = strings.Repeat("0", 64)
	a.observeIndexProgressChain(&view)
	if !view.Observation.DetailsChainCurrent || view.Observation.RunChainCurrent {
		t.Fatal("stale paused commitment must expire separately", view.Observation)
	}
	view.Run.Run.Consumers[0].BlockHash = hashes[2]
	view.Run.Run.TargetHash = strings.Repeat("0", 64)
	a.observeIndexProgressChain(&view)
	if view.Observation.RunChainCurrent {
		t.Fatal("same-height run target fork must expire")
	}
	after, err := os.ReadFile(a.headersPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("observing progress mutated selected headers", err)
	}
}

func TestIndexProgressChainObservationNoWorkAndBoundedUnknowns(t *testing.T) {
	a, _, hashes := timelineFixture(t, 3)
	view := indexStatusView{Observation: &indexStatusObservation{}, Timeline: indexTimelineView{TipKnown: true, TipHeight: 2, TipHash: hashes[2]}}
	a.observeIndexProgressChain(&view)
	if !view.Observation.DetailsChainCurrent || view.Observation.RunChainCurrent {
		t.Fatal("no run is not a verified run", view.Observation)
	}
	view.Run.Run = &indexRunRecord{State: "running", TargetHeight: 2, TargetHash: hashes[2], Consumers: []indexRunProgress{{Index: "tx-locator", State: "ready", From: 0, To: 2, Height: -1}}}
	a.observeIndexProgressChain(&view)
	if !view.Observation.RunChainCurrent {
		t.Fatal("explicit run with no commits should verify its target")
	}
	view.Run.Run.Consumers[0].Height = 0
	a.observeIndexProgressChain(&view)
	if view.Observation.RunChainCurrent {
		t.Fatal("genesis commitment requires its hash")
	}
	view.Run.Run.Consumers[0].BlockHash = hashes[0]
	a.observeIndexProgressChain(&view)
	if !view.Observation.RunChainCurrent {
		t.Fatal("genesis hash should verify")
	}
	view.Run.Run.Consumers = make([]indexRunProgress, 513)
	a.observeIndexProgressChain(&view)
	if view.Observation.RunChainCurrent {
		t.Fatal("observation must retain its bounded consumer budget")
	}
	view.Run.Run.Consumers = nil
	marker := headerAppendMarkerPath051(a.headersPath)
	if err := os.WriteFile(marker, []byte("pending append"), 0600); err != nil {
		t.Fatal(err)
	}
	a.observeIndexProgressChain(&view)
	if view.Observation.DetailsChainCurrent || view.Observation.RunChainCurrent {
		t.Fatal("interrupted append must invalidate both observations", view.Observation)
	}
	if content, err := os.ReadFile(marker); err != nil || string(content) != "pending append" {
		t.Fatal("a progress observation must not repair a pending append", err)
	}
}

func TestIndexProgressChainObservationTruncatedHeadersStayUnknown(t *testing.T) {
	a, _, hashes := timelineFixture(t, 3)
	view := indexStatusView{Observation: &indexStatusObservation{DetailsChainCurrent: true, RunChainCurrent: true}, Timeline: indexTimelineView{TipKnown: true, TipHeight: 2, TipHash: hashes[2]}}
	if err := os.Truncate(a.headersPath, 239); err != nil {
		t.Fatal(err)
	}
	a.observeIndexProgressChain(&view)
	if view.Observation.DetailsChainCurrent || view.Observation.RunChainCurrent {
		t.Fatal("a truncated local header file is unknown", view.Observation)
	}
	info, err := os.Stat(a.headersPath)
	if err != nil || info.Size() != 239 {
		t.Fatal("GET must not repair the header file", err)
	}
}

func TestIndexProgressCachedRefreshErrorIsExplicit(t *testing.T) {
	a := runTestApp(t)
	a.indexStatusPoll.build = func() indexStatusView { return indexStatusView{} }
	a.indexStatusSnapshot()
	a.indexStatusPoll.mu.Lock()
	a.indexStatusPoll.err = fmt.Errorf("detailed refresh unavailable")
	a.indexStatusPoll.mu.Unlock()
	view, err := a.indexProgressStatus(context.Background())
	if err != nil || view.Observation.DetailsError != "detailed refresh unavailable" {
		t.Fatal("cached details must expose failed refresh", view.Observation, err)
	}
}

func TestIndexProgressQueueReadFailureIsExplicit(t *testing.T) {
	a := runTestApp(t)
	a.indexStatusPoll.build = func() indexStatusView { return indexStatusView{} }
	a.indexMu.Lock()
	a.indexQueueLoaded = true
	a.indexQueueError = fmt.Errorf("saved queue unavailable")
	a.indexMu.Unlock()
	view := a.indexStatusSnapshot()
	if view.Observation.ProgressError != "queue: saved queue unavailable" {
		t.Fatal("full observation discarded queue read failure", view.Observation)
	}
	view, err := a.indexProgressStatus(context.Background())
	if err != nil || view.Observation.ProgressError != "queue: saved queue unavailable" {
		t.Fatal("progress observation discarded queue read failure", view.Observation, err)
	}
}
