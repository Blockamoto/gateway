package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Current Timeline fields use the Table runner. Preparing source policy or
// reviewing a field range must never start one of the old index workers.
func TestTimelineRunPreparationAndPrefixHaveNoImplicitWork(t *testing.T) {
	a, _, _, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	one := int64(1)
	req := indexRunRequest{In: &one, Out: &one, Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}
	d, err := a.prepareIndexRun(req)
	if err != nil || !d.Configured || d.Run != nil {
		t.Fatal(d, err)
	}
	plan, err := a.planIndexRun(t.Context(), req)
	if err != nil || !plan.Ready || len(plan.Consumers) != 1 || plan.Consumers[0].From != one {
		t.Fatal("review silently widened the selection", plan, err)
	}
	for _, id := range []string{"utxo-state", "address-state", "sat-state", "txo-spender", "tx-locator", "inscriptions"} {
		if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: id, Armed: true}}}); err == nil {
			t.Fatal("retired source request accepted", id)
		}
		if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", id, "head.json")); !os.IsNotExist(err) {
			t.Fatal("review created a retired store", id, err)
		}
	}
	if got := a.indexRunSnapshot(); got.Run != nil || got.Revision != d.Revision {
		t.Fatal("rejected selection changed saved intent", got)
	}
	x := fieldSelect(t, a, locatorTransactions, 1, 1, false)
	pin, err := a.fieldRunPin([]fieldRunProgress{{fieldRunTrack: x}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if v := currentReply(t, h, ""); !v.Derived || v.State != "empty" {
		t.Fatal("checking Chain State started work", v)
	}
	if got := a.fieldRun.snapshot(); got.State != "idle" || len(got.Tracks) != 0 {
		t.Fatal(got)
	}
	for _, file := range []string{statePath(pin), pin.transactionsPath(), fieldIntentPath(a.dataDir)} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("a review wrote results", file, err)
		}
	}
	rawWindowReceipt(t, a, 1, nil)
}

func TestTimelineRunSharesBlocksWithIndependentStateAndNoRawTrack(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	ids := []string{locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript}
	f := projectionRunner(t, a, 6, ids...)
	list, err := f.readSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	selected := f.choose(list)
	if selected == nil || len(selected.projections) != 4 || !selected.need.has(transactionsValue) || !selected.need.has(transactionsScript) || selected.at != 0 || selected.end != 6 {
		t.Fatal("expected a shared pass for four lookups and both columns", selected)
	}
	if more, err := f.turn(t.Context()); !more || err != nil {
		t.Fatal("joint projection failed", err, f.view)
	}
	f.closeCoins()
	if tip := checkedTipTest(t, a).tip(); tip.Height != 6 || tip.Rows != 6 || tip.Total != 30000000000 {
		t.Fatal("joint projection did not publish Chain State", tip)
	}
	for _, id := range locatorIDs {
		timelineLocatorRanges(t, a, id, bitcoinSpan{0, 6})
	}
	for n := range bodies {
		rawWindowReceipt(t, a, int64(n), nil)
	}
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	fieldRestart(t, a)
	report := currentReply(t, h, "")
	if !report.Derived || report.Height != 6 || report.Rows != 6 || report.Depth != 6 {
		t.Fatal(report)
	}
	for n := int64(1); n <= 6; n++ {
		out, err := a.savedOutput(t.Context(), n, 0, 0)
		want := stateViewTest(t, bodies, n).Transactions[0]
		if err != nil || out.State != "unspent" || out.TxID != want.TxID || out.Value == nil || *out.Value != want.Outputs[0].ValueSats || out.Script == nil || *out.Script != want.Outputs[0].ScriptPubKey {
			t.Fatal("offline output differs from source", n, out, err)
		}
	}
}

func TestTimelineRunOffPreservesFrozenTransactionFacts(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	fieldHeaders(t, a, headers, 4)
	cmd := fieldRunRequest{Action: "start"}
	for _, id := range []string{locatorSpenders, transactionsValue, transactionsScript} {
		cmd.Tracks = append(cmd.Tracks, fieldSelect(t, a, id, 0, 4, true))
	}
	fieldPost(t, h, cmd, 200)
	v := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && currentReply(t, h, "").Height == 4
	})
	fieldPost(t, h, fieldRunRequest{Action: "remove", Previous: v.ID, Track: transactionsScript}, 200)
	fieldHeaders(t, a, headers, 5)
	after := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && len(v.Tracks) == 2 && v.Tracks[0].Through == 5 && v.Tracks[1].Through == 5
	})
	fieldPost(t, h, fieldRunRequest{Action: "cancel", Previous: after.ID}, 200)
	fieldRestart(t, a)
	if r := currentReply(t, h, ""); r.Height != 4 || r.Current || r.Rows != 4 {
		t.Fatal("Chain State advanced past a disabled history column", r)
	}
	old, err := a.savedOutput(t.Context(), 4, 0, 0)
	if err != nil || old.Script == nil || *old.Script != stateViewTest(t, bodies, 4).Transactions[0].Outputs[0].ScriptPubKey {
		t.Fatal("removing the track erased earlier facts", old, err)
	}
	next, err := a.savedOutput(t.Context(), 5, 0, 0)
	if err != nil || next.Script != nil || next.Value == nil || next.Mask != outputSpend|outputValue {
		t.Fatal("a disabled track kept writing or stopped its sibling", next, err)
	}
}

func TestTimelineRunPauseResumeMissingBodyAndCancellationIntent(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldHeaders(t, a, headers, 3)
	fieldTestBlocks(t, a, bodies, 1, 3)
	x := fieldSelect(t, a, locatorOutputs, 1, 3, true)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	waiting := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "waiting" && v.Tracks[0].Through == 1
	})
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: waiting.ID}, 200)
	timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 1})
	// Reusing the committed prefix is required because block 1 is now offline.
	if err := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", x.FromHash+".block")); err != nil {
		t.Fatal(err)
	}
	fieldTestBlocks(t, a, bodies, 2)
	paused := a.fieldRun.snapshot()
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: paused.ID}, 200)
	done := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 3 })
	timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 3})
	fieldPost(t, h, fieldRunRequest{Action: "cancel", Previous: done.ID}, 200)
	fieldHeaders(t, a, headers, 4)
	fieldTestBlocks(t, a, bodies, 4)
	fieldRestart(t, a)
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: paused.ID}, 409)
	if v := a.fieldRun.snapshot(); v.State != "stopped" || v.active() {
		t.Fatal("saved cancellation revived after restart", v)
	}
	timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 3})
}

func TestTimelineRunLiveFairnessIdleNewTipAndSameHeightReorg(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldHeaders(t, a, headers, 3)
	fieldTestBlocks(t, a, bodies, 2, 3)
	live := fieldSelect(t, a, locatorTransactions, 2, 3, true)
	finite := fieldSelect(t, a, locatorInputs, 1, 3, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{live}}, 200)
	started := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" })
	fieldPost(t, h, fieldRunRequest{Action: "start", Previous: started.ID, Tracks: []fieldRunTrack{finite}}, 200)
	stalled := func(at int64) func(*fieldRunView) bool {
		return func(v *fieldRunView) bool {
			return v.Tracks[0].Through == at && v.Tracks[1].Through == 0 && v.Tracks[1].State == "waiting"
		}
	}
	fieldWait(t, a, stalled(3))
	installTableBody(t, a, bodies[4])
	fieldHeaders(t, a, headers, 4)
	fieldWait(t, a, stalled(4))
	liveHead := timelineLocatorRanges(t, a, live.ID, bitcoinSpan{2, 4})
	timelineLocatorRanges(t, a, finite.ID)
	fieldTestBlocks(t, a, bodies, 1)
	fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && v.Tracks[1].State == "complete"
	})
	fixed := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{1, 3})
	if got := timelineLocatorRanges(t, a, live.ID, bitcoinSpan{2, 4}); got.Revision != liveHead.Revision {
		t.Fatal("backfill rewrote an idle Live range")
	}
	// Replacing the tip in place must block the locator pending review.
	// A finite sibling ends below the replacement and remains readable.
	headers[4*80+76] ^= 1
	fieldHeaders(t, a, headers, 4)
	failed := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "error" })
	if !strings.Contains(failed.Message, "changed") {
		t.Fatal("replacement did not report an anchor change", failed)
	}
	if got := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{1, 3}); got.Revision != fixed.Revision {
		t.Fatal("tip replacement rewrote earlier inputs")
	}
}

func TestTimelineRunMixedLiveStopsNonLiveAtAdmittedTarget(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldHeaders(t, a, headers, 3)
	fieldTestBlocks(t, a, bodies, 1, 2, 3)
	live := fieldSelect(t, a, locatorTransactions, 1, 3, true)
	finite := fieldSelect(t, a, locatorOutputs, 1, 3, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{finite, live}}, 200)
	first := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && v.Tracks[0].State == "complete" && v.Tracks[1].Through == 3
	})
	before := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{1, 3})
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: first.ID}, 200)
	fieldRestart(t, a)
	paused := a.fieldRun.snapshot()
	if paused.State != "paused" || paused.Tracks[0].Follow || !paused.Tracks[1].Follow {
		t.Fatal("restart changed the per-track choices", paused)
	}
	fieldHeaders(t, a, headers, 5)
	fieldTestBlocks(t, a, bodies, 4, 5)
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: paused.ID}, 200)
	v := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[1].Through == 5 })
	if v.Tracks[0].Target != 3 || v.Tracks[0].Through != 3 || v.Tracks[0].Follow || !v.Tracks[1].Follow {
		t.Fatal("finite range inherited Live", v)
	}
	if after := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{1, 3}); after.Revision != before.Revision {
		t.Fatal("resuming the group changed an already complete track")
	}
	timelineLocatorRanges(t, a, live.ID, bitcoinSpan{1, 5})
}

func TestTimelineRunPublicationGuardPreservesPriorHead(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 1, 2, 3, 4)
	f, first := stageTimelineLocators(t, a, 1, 2, locatorInputs, locatorOutputs)
	if err := f.publishGroup(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	f, next := stageTimelineLocators(t, a, 3, 4, locatorInputs, locatorOutputs)
	before := map[string]string{}
	for _, x := range f.view.Tracks {
		before[x.ID] = timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 2}).Revision
	}
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	if err := f.publishGroup(cancelled, next); !errors.Is(err, context.Canceled) {
		t.Fatal("stopped projection advanced a saved prefix", err)
	}
	fieldRestart(t, a)
	for _, x := range f.view.Tracks {
		after := timelineLocatorRanges(t, a, x.ID, bitcoinSpan{1, 2})
		if after.Revision != before[x.ID] {
			t.Fatal("interrupted joint write changed previous revision", x.ID)
		}
	}
}

func TestTimelineRunFrozenTransactionFactsSurviveUndoExpiry(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	resizeUndoTest(t, h, currentReply(t, h, ""), 1, 0, 200)
	cmd := fieldRunRequest{Action: "start"}
	for _, id := range []string{locatorSpenders, transactionsValue, transactionsScript} {
		cmd.Tracks = append(cmd.Tracks, fieldSelect(t, a, id, 0, 170, true))
	}
	fieldPost(t, h, cmd, 200)
	running := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && currentReply(t, h, "").Height == 170
	})
	fieldPost(t, h, fieldRunRequest{Action: "cancel", Previous: running.ID}, 200)
	state := currentReply(t, h, "")
	if state.Earliest != 169 || state.Depth != 1 || state.Rows != 171 {
		t.Fatal(state)
	}
	resizeUndoTest(t, h, state, 0, 1, 200)
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	fieldRestart(t, a)
	if v := currentReply(t, h, ""); v.Depth != 0 || v.Rows != state.Rows || v.Total == nil || state.Total == nil || *v.Total != *state.Total {
		t.Fatal("expiring Undo changed unspent outputs", v)
	}
	// An expired undo record alone grants no permission to prune the original.
	want := stateViewTest(t, bodies, 9).Transactions[0].Outputs[0]
	row, err := a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || row.State != "spent" || row.Pruned != 0 || row.Spend == nil || row.Spend.Height != 170 ||
		row.Value == nil || *row.Value != want.ValueSats || row.Script == nil || *row.Script != want.ScriptPubKey {
		t.Fatal("stopped or expired recovery erased historical fields", row, err)
	}
}

func TestTimelineRunSharedProjectionRequiresLocatorEvidence(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	p := buildOutputTracks(t, a, 170, locatorTransactions, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript)
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	id := stateViewTest(t, bodies, 9).Transactions[0].TxID
	check := func() {
		t.Helper()
		row, err := a.savedOutput(t.Context(), 9, 0, 0)
		if err != nil || row.TxID != id || row.State != "spent" || row.Spend == nil || row.Spend.Height != 170 ||
			row.Spend.Tx != 1 || row.Spend.Input == nil || *row.Spend.Input != 0 {
			t.Fatal("verified locator did not resolve the spend", row, err)
		}
	}
	check()
	folder, detached := locatorPath(p, locatorTransactions, ""), filepath.Join(a.dataDir, "detached")
	if err := os.Rename(folder, detached); err != nil {
		t.Fatal(err)
	}
	fieldRestart(t, a)
	row, err := a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || row.State != "unknown" || row.Spend != nil || row.TxID != "" || row.Value == nil || row.Script == nil {
		t.Fatal("missing evidence invented spend status or hid independent fields", row, err)
	}
	if err := os.Rename(detached, folder); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestTimelineRunOffAtChainStatePublication(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	ids := []string{locatorSpenders, transactionsValue, transactionsScript}
	p := buildOutputTracks(t, a, 6, ids...)
	original := currentReply(t, h, "")
	// Simulate an interrupted catch-up. The primary tracks have committed,
	// and the derived membership needs to replay without any raw bodies.
	if err := os.Rename(statePath(p), filepath.Join(a.dataDir, "saved-state")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	f := projectionRunner(t, a, 6, ids...)
	if _, err := f.readSources(t.Context()); err != nil || f.source == nil || f.coinHead.tip().Height != -1 {
		t.Fatal("expected replay from the saved fields", err)
	}
	b, err := f.beginCoins(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = f.replayTransactions(t.Context(), b, 0, 6); err != nil || b.head.tip().Height != 6 {
		t.Fatal("missing staged state", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a.headerChainMu.RLock()
	gatewayIndexFolderMu.Lock()
	err = f.publishSecondary(ctx, b)
	gatewayIndexFolderMu.Unlock()
	a.headerChainMu.RUnlock()
	f.closeCoins()
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled Chain State publication was accepted", err)
	}
	if got := checkedTipTest(t, a).tip(); got.Height != -1 || got.Rows != 0 {
		t.Fatal("cancelled membership became visible", got)
	}
	fieldRestart(t, a)
	buildOutputTracks(t, a, 6, ids...)
	if got := currentReply(t, h, ""); got.Height != original.Height || got.Hash != original.Hash || got.Rows != original.Rows ||
		got.Total == nil || original.Total == nil || *got.Total != *original.Total || got.Depth != original.Depth {
		t.Fatal("offline retry did not restore membership", got)
	}
}
