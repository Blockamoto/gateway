package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func chooseHeaderMode(t *testing.T, a *app, action string) headerFieldStatus {
	t.Helper()
	w := httptest.NewRecorder()
	a.handleHeaderControl(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"`+action+`"}`)))
	var reply struct {
		Policy headerFieldStatus `json:"header_fields"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
		t.Fatal(action, w.Code, w.Body.String())
	}
	if saved := mustLoadSettings(t, a).headerTrackStatus(); saved != reply.Policy {
		t.Fatalf("header choice not durable: %+v vs %+v", saved, reply.Policy)
	}
	return reply.Policy
}

func TestHeaderTrackIntentIndependentOfCoverage(t *testing.T) {
	a := independentTestApp(t)
	a.settings.NetworkDisabled = true
	if p := chooseHeaderMode(t, a, "once"); !p.Armed || p.Live || p.Paused || !p.Offline {
		t.Fatal(p)
	}
	if !mustLoadSettings(t, a).HeadersOnce {
		t.Fatal("one-shot intent did not survive reopen")
	}
	if p := chooseHeaderMode(t, a, "resume"); !p.Live || !p.Armed || p.Paused || !p.Offline {
		t.Fatal(p)
	}
	if p := chooseHeaderMode(t, a, "pause"); p.Live || p.Armed || !p.Paused || !p.Offline {
		t.Fatal(p)
	}
	var status indexStatusView
	a.refreshIndexStatusProgress(&status)
	if status.HeaderFields.Armed || status.HeaderFields.Live || !status.HeaderFields.Paused ||
		!status.HeaderFields.Offline || a.getStatus().HeaderCount != 1 || status.RawTrack.Armed || status.RawRun != nil {
		t.Fatal("header action changed saved coverage or raw retention", status.HeaderFields, status.RawTrack)
	}
}

func TestHeaderTrackOnceRequiresSelectedTip(t *testing.T) {
	a := independentTestApp(t)
	a.setStatus(func(s *appStatus) { s.HeaderCatchupPending = true })
	chooseHeaderMode(t, a, "once")
	if err := a.finishHeaderResponse(context.Background(), "waiting", "unresolved fork"); err != nil {
		t.Fatal(err)
	}
	if !a.getStatus().HeaderCatchupPending || mustLoadSettings(t, a).HeadersPaused {
		t.Fatal("unresolved fork released Raw Blocks or finished the one-shot")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.finishHeaderResponse(ctx, "current", "cancelled attempt"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !a.getStatus().HeaderCatchupPending || mustLoadSettings(t, a).HeadersPaused {
		t.Fatal("stale reply released Raw Blocks or finished the one-shot")
	}
	a.network.add(ordinaryFixture051(t, mainnetBlockOne(t), ""), "manual_bitcoin", 0)
	a.network.start()
	eventually051(t, func() bool { return len(a.network.listSessions()) == 1 })
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.syncIndependentHeaders(ctx); err != nil {
		t.Fatal(err)
	}
	saved, st := mustLoadSettings(t, a), a.getStatus()
	if st.HeaderCatchupPending || st.HeaderHeight != 1 || st.HeaderState != "paused" || !saved.HeadersPaused || saved.HeadersOnce {
		t.Fatalf("single pass did not stop at the peer tip: %+v", st)
	}
	chooseHeaderMode(t, a, "resume")
	if err := a.syncIndependentHeaders(ctx); err != nil || !mustLoadSettings(t, a).headerTrackStatus().Live || a.getStatus().HeaderCatchupPending {
		t.Fatal("Live did not stay on after another tip check", err)
	}
}

func TestHeaderTrackAutoStartsBeforeSetup(t *testing.T) {
	a := independentTestApp(t)
	settings, err := a.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	// Only the loopback fixture may supply the first header.
	settings.CoreDisabled, settings.CoreMountDisabled = true, true
	settings.BitcoinDataDir, settings.BitcoinBlocksDir = "", ""
	a.settings = settings
	a.network.add(ordinaryFixture051(t, mainnetBlockOne(t), ""), "manual_bitcoin", 0)
	a.network.start()
	defer func() {
		a.network.cancel()
		a.updateBackgroundWork.Wait()
	}()
	a.startHeaderTrack()
	eventually051(t, func() bool {
		st := a.getStatus()
		return st.HeaderHeight == 1 && st.HeaderState == "current" && !st.HeaderCatchupPending
	})
	if p := a.settings.headerTrackStatus(); !p.Armed || !p.Live || p.Offline || !a.settings.AwaitingFirstRecipe {
		t.Fatalf("initial sync consumed setup or changed Live: %+v", p)
	}
	var status indexStatusView
	a.refreshIndexStatusProgress(&status)
	if status.RawTrack.Armed || status.RawRun != nil || status.Run.Run != nil {
		t.Fatal("starting headers admitted an unrequested Raw Blocks run")
	}
}

func TestHeaderTrackSetupRawWaitsForCatchup(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	a.settings.NetworkDisabled = false
	a.settings.AwaitingFirstRecipe, a.settings.MaintainHeaderMirror = true, true
	a.setStatus(func(st *appStatus) {
		st.HeaderState, st.Syncing, st.HeaderCatchupPending = "bootstrap", true, true
	})
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	var reads atomic.Int64
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		reads.Add(1)
		return blocks[target.Height], nil
	}
	for _, payload := range []string{`{"action":"save","first_recipe":{"headers":true,"blocks":true,"fullHistory":true}}`, `{"action":"complete"}`} {
		w := httptest.NewRecorder()
		a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(payload)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	run := a.indexRunSnapshot().Run
	if run == nil {
		t.Fatal("setup lost Raw Blocks selection")
	}
	defer func() { _, _ = a.controlIndexRun(context.Background(), run.ID, "pause"); waitRun(t, a) }()
	waitRunCondition(t, a, func(d indexRunDocument) bool {
		return d.Run.State == "waiting" && strings.Contains(d.Run.Reason, "Block Headers")
	})
	installBlockOneHeader063(t, a)
	if n := reads.Load(); n != 0 {
		t.Fatal("raw download during header sync", n)
	}
	if err := a.finishHeaderResponse(context.Background(), "current", "test peer tip"); err != nil {
		t.Fatal(err)
	}
	waitRunCondition(t, a, func(d indexRunDocument) bool {
		return d.Run.Consumers[0].Height == 1 && d.Run.Consumers[0].AddedBlocks == 2
	})
}

func TestHeaderTrackTimelineRawWaitAndCancel(t *testing.T) {
	a, peer, blocks, _ := tablePeerFixture(t)
	defer a.closeRawRange()
	a.setStatus(func(st *appStatus) { st.HeaderCatchupPending = true })
	q := rawRunRequest(t, a, 1, 1)
	run := rawRangePost(t, a, "run", q, 200)
	if pending := rawRangeWait(t, a, "waiting"); !strings.Contains(pending.Message, "Block Headers") {
		t.Fatal(pending)
	}
	rawRangePost(t, a, "control", map[string]any{"id": run.ID, "action": "pause"}, 200)
	if a.rawRange.snapshot().State != "paused" {
		t.Fatal("header wait ignored pause")
	}
	rawRangePost(t, a, "control", map[string]any{"id": run.ID, "action": "resume"}, 200)
	rawRangeWait(t, a, "waiting")
	replies := tablePeerReplies(peer, blocks[1])
	if err := a.finishHeaderResponse(context.Background(), "current", "test peer tip"); err != nil {
		t.Fatal(err)
	}
	if done := rawRangeWait(t, a, "complete"); done.Through != 1 {
		t.Fatal(done)
	}
	if err := <-replies; err != nil {
		t.Fatal(err)
	}
}

func TestHeaderTrackLocalOnlyDoesNotRequireNetwork(t *testing.T) {
	a := independentTestApp(t)
	a.settings.NetworkDisabled = true
	a.setStatus(func(st *appStatus) { st.HeaderCatchupPending = true })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := a.waitRawHeaders(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.waitRawHeaders(ctx, false, func(msg string) error {
		if !strings.Contains(msg, "outbound networking") {
			t.Fatal(msg)
		}
		cancel()
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("offline peer job escaped header wait", err)
	}
}
