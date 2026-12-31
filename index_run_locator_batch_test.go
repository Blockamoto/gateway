package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Use the real Table collector, stopping between projection and publication.
// Tests can change the selected headers or cancel a job in this interval
// without relying on a race against the background worker.
func stageTimelineLocators(t *testing.T, a *app, from, to int64, ids ...string) (*fieldRunner, *fieldProjectionGroup) {
	t.Helper()
	f := projectionRunner(t, a, to, ids...)
	g := &fieldProjectionGroup{from: from, end: to, only: true, stateIndex: -1}
	for i, id := range ids {
		f.view.Tracks[i].fieldRunTrack = fieldSelect(t, a, id, from, to, false)
		f.view.Tracks[i].Through = from - 1
		g.indices = append(g.indices, i)
		g.batches = append(g.batches, &locatorBatch{ID: id, From: from, program: f.pin.program(id)})
	}
	if _, err := f.readSources(t.Context()); err != nil {
		t.Fatal(err)
	}
	work := fieldWorkBoundary{pin: f.pin, deadline: time.Now().Add(time.Minute), group: g}
	ctx := context.WithValue(t.Context(), fieldWorkKey{}, work)
	plan := tableSegmentHead{Plan: tableSegmentPlan{Fields: 3, From: from, To: to}, Through: from - 1}
	part, blocked, err := a.collectSegment(ctx, plan, bitcoinFieldMaxBytes, int(to-from+1), nil)
	if err != nil || blocked != "" || part == nil || !g.used || len(g.display) != int(to-from+1)*32 {
		t.Fatalf("could not stage %d through %d: %s %v", from, to, blocked, err)
	}
	for _, b := range g.batches {
		if int64(len(b.Blocks)) != to-from+1 {
			t.Fatal("incomplete projection", b.ID, len(b.Blocks))
		}
	}
	return f, g
}

func TestTimelineRunLocatorBatchDurableFinishWithoutSparseDuplicate(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2, 3)
	x := fieldSelect(t, a, locatorTransactions, 1, 3, false)
	run := func(previous string) *fieldRunView {
		t.Helper()
		fieldPost(t, h, fieldRunRequest{Action: "start", Previous: previous, Tracks: []fieldRunTrack{x}}, 200)
		return fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	}
	done := run("")
	saved := timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 3})
	if len(saved.Pieces) != 1 || done.Tracks[0].Through != 3 {
		t.Fatal("partial or duplicated locator batch", saved, done)
	}
	for n := 1; n <= 3; n++ {
		if err := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", stateViewTest(t, bodies, int64(n)).Hash+".block")); err != nil {
			t.Fatal(err)
		}
	}
	fieldRestart(t, a)
	again := run(done.ID)
	after := timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 3})
	if again.Tracks[0].Through != 3 || after.Revision != saved.Revision || len(after.Pieces) != 1 {
		t.Fatal("repeat selection did not reuse the durable batch", after, again)
	}
	for n := int64(1); n <= 3; n++ {
		tx := stateViewTest(t, bodies, n).Transactions[0]
		hits, _, err := a.locatorSearch(t.Context(), x.ID, tx.TxID, nil)
		if err != nil || len(hits) != 1 || hits[0].Height != n {
			t.Fatal("duplicate or missing saved transaction", n, hits, err)
		}
	}
}

func TestTimelineRunLocatorBatchPauseDiscardsOnlyStagedPrefix(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2, 3, 4)
	f, g := stageTimelineLocators(t, a, 1, 2, locatorTransactions)
	if err := f.publishGroup(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	saved := timelineLocatorRanges(t, a, locatorTransactions, bitcoinSpan{1, 2})
	release := holdTimelineWriter(t, a)
	x := fieldSelect(t, a, locatorTransactions, 1, 4, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	job := a.fieldRun.snapshot()
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: job.ID}, 200)
	release()
	paused := a.fieldRun.snapshot()
	if paused.State != "paused" || paused.Tracks[0].Through > 2 {
		t.Fatal("paused run advertised unpublished progress", paused)
	}
	if got := timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 2}); got.Revision != saved.Revision {
		t.Fatal("pause changed the earlier committed batch")
	}
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: paused.ID}, 200)
	done := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	after := timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 4})
	if done.Tracks[0].Through != 4 || len(after.Pieces) != 2 || after.Pieces[1].From != 3 {
		t.Fatal("resume did not start at the first uncovered block", after, done)
	}
}

func TestTimelineRunLogicalBatchWindowsAreGenesisAligned(t *testing.T) {
	for _, test := range []struct{ from, height, start, end int64 }{{0, 0, 0, 335}, {0, 335, 0, 335}, {0, 336, 336, 671}, {792435, 792435, 792435, 792623}, {792435, 792623, 792435, 792623}, {792435, 792624, 792624, 792959}} {
		from, to := indexRunLogicalBatchWindow(test.from, test.height)
		if from != test.start || to != test.end {
			t.Fatal(test, from, to)
		}
	}
}

func TestTimelineRunLocatorRestartDropsVolatileStagingMetadata(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2)
	x := fieldSelect(t, a, locatorOutputs, 1, 4, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	waiting := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.Tracks[0].State == "waiting" && v.Tracks[0].Through == 2
	})
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: waiting.ID}, 200)
	saved := a.fieldRun.snapshot()
	// Simulate a process that had displayed the whole range but had only
	// published the first two blocks. UI progress cannot authorize skipping.
	saved.Tracks[0].Through = 4
	if err := saveFieldIntent(a.dataDir, *saved); err != nil {
		t.Fatal(err)
	}
	fieldRestart(t, a)
	paused := a.fieldRun.snapshot()
	if paused.State != "paused" || paused.Tracks[0].Through != x.From-1 {
		t.Fatal("restart trusted volatile progress", paused)
	}
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: paused.ID}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool {
		return v.Tracks[0].State == "waiting" && v.Tracks[0].Through == 2
	})
	timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 2})
}

func TestTimelineRunLocatorAuthorityChangeDropsUnselectedStaging(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2, 3)
	f, g := stageTimelineLocators(t, a, 1, 3, locatorTransactions, locatorInputs)
	// Keep the range endpoints identical to exercise the interior check.
	replaced := append([]byte(nil), headers...)
	replaced[2*80+76] ^= 1
	fieldHeaders(t, a, replaced, 6)
	if err := f.publishGroup(t.Context(), g); err == nil {
		t.Fatal("staged locators from a different header selection were published")
	}
	for _, track := range f.view.Tracks {
		timelineLocatorRanges(t, a, track.ID)
		if track.Through != 0 {
			t.Fatal("rejection advanced the durable cursor", track)
		}
	}
	fieldHeaders(t, a, headers, 6)
	f, g = stageTimelineLocators(t, a, 1, 3, locatorTransactions, locatorInputs)
	if err := f.publishGroup(t.Context(), g); err != nil {
		t.Fatal("valid re-selection failed", err)
	}
	for _, track := range f.view.Tracks {
		timelineLocatorRanges(t, a, track.ID, bitcoinSpan{1, 3})
	}
}

func TestTimelineRunLocatorStageGuardReleasesPreparedBody(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	fieldTest(t, a)
	f := projectionRunner(t, a, 1, locatorTransactions)
	if _, err := f.readSources(t.Context()); err != nil {
		t.Fatal(err)
	}
	g := &fieldProjectionGroup{from: 0, end: 1, only: true, used: true, stateIndex: -1,
		indices: []int{0}, batches: []*locatorBatch{{ID: locatorTransactions, program: f.pin.program(locatorTransactions)}}}
	collected := make(chan struct{})
	func() {
		b := stateViewTest(t, [][]byte{append([]byte(nil), bodies[0]...)}, 0)
		runtime.SetFinalizer(b, func(*blockView) { close(collected) })
		if err := g.project(t.Context(), b); err != nil {
			t.Fatal(err)
		}
		// The next source turn may reuse its input buffer immediately.
		clear(b.verifiedRaw)
	}()
	deadline := time.After(5 * time.Second)
	for {
		runtime.GC()
		select {
		case <-collected:
			if err := g.project(t.Context(), stateViewTest(t, bodies, 1)); err != nil {
				t.Fatal(err)
			}
			if err := f.publishGroup(t.Context(), g); err != nil {
				t.Fatal(err)
			}
			h := timelineLocatorRanges(t, a, locatorTransactions, bitcoinSpan{0, 1})
			target := columnTarget(0, bodies[0][:80])
			position, err := h.position(t.Context(), f.pin, target)
			if err != nil || position.matches(target, bodies[0]) != nil {
				t.Fatal("staged positions depended on the released source", err)
			}
			return
		case <-deadline:
			t.Fatal("staged projection retained the complete block")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestTimelineRunLocatorStageGuardRechecksCompactFences(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2)
	f, g := stageTimelineLocators(t, a, 1, 2, locatorTransactions)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.publishGroup(cancelled, g); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled job published a locator batch", err)
	}
	timelineLocatorRanges(t, a, locatorTransactions)
	other := f.pin
	other.namespace += "-other"
	wrongStore := context.WithValue(t.Context(), fieldWorkKey{}, fieldWorkBoundary{pin: other})
	if err := f.publishGroup(wrongStore, g); err == nil {
		t.Fatal("a different Table store accepted staged locators")
	}
	timelineLocatorRanges(t, a, locatorTransactions)
	sameStore := context.WithValue(t.Context(), fieldWorkKey{}, fieldWorkBoundary{pin: f.pin})
	if err := f.publishGroup(sameStore, g); err != nil {
		t.Fatal("valid publication rejected", err)
	}
	timelineLocatorRanges(t, a, locatorTransactions, bitcoinSpan{1, 2})
}

func TestResolvedCoordinatorOwnershipPreservesAdmittedScopeAndDependencyBodies(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	owned := stateViewTest(t, bodies, 2)
	ctx := context.WithValue(t.Context(), indexRunCoordinatorSourceKey{}, true)
	ctx = context.WithValue(ctx, indexRunSourceOwnershipKey{}, indexRunSourceOwnership{"owned-source", owned.Height, owned.Hash})
	if results := a.ingestResolvedVerifiedBlock(ctx, *owned); len(results) != 0 {
		t.Fatal("an owned source was saved twice", results)
	}
	rawWindowReceipt(t, a, 2, nil)
	if results := a.ingestResolvedVerifiedBlock(ctx, *stateViewTest(t, bodies, 1)); len(results) != 1 || results[0].Index != "blocks" || results[0].State != "indexed" {
		t.Fatal("dependency lost its own Raw Blocks consent", results)
	}
	rawWindowReceipt(t, a, 1, bodies[1])
	rawWindowReceipt(t, a, 2, nil)
}
