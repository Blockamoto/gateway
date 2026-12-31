package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

type runAdmissionReconcileProbe struct{ calls int }

func (p *runAdmissionReconcileProbe) NextHeight() int64 { return 0 }
func (p *runAdmissionReconcileProbe) Reconcile(context.Context, func(int64) (string, error)) error {
	p.calls++
	return nil
}
func (p *runAdmissionReconcileProbe) Apply(context.Context, blockView, *inscriptionBlockResult) error {
	return nil
}
func (p *runAdmissionReconcileProbe) Checkpoint() *indexCheckpoint { return nil }
func (p *runAdmissionReconcileProbe) Close()                       {}

func TestTimelineRunReconcileCacheIsAdapterAndAuthorityScoped(t *testing.T) {
	a := runTestApp(t)
	probe := &runAdmissionReconcileProbe{}
	c := &indexRunConsumer{external: probe}
	authority := a.currentChainAuthority()
	for i := 0; i < 4; i++ {
		if err := a.reconcileRunConsumer(context.Background(), c, authority); err != nil {
			t.Fatal(err)
		}
	}
	if probe.calls != 1 {
		t.Fatal("same selected authority repeatedly traversed store", probe.calls)
	}
	extension := authority
	extension.Height++
	extension.Hash = indexDigest("new tip")
	if err := a.reconcileRunConsumer(context.Background(), c, extension); err != nil {
		t.Fatal(err)
	}
	reorg := extension
	reorg.Hash = indexDigest("same-height replacement")
	if err := a.reconcileRunConsumer(context.Background(), c, reorg); err != nil {
		t.Fatal(err)
	}
	if probe.calls != 3 {
		t.Fatal("new tip or same-height replacement skipped reconciliation", probe.calls)
	}
	guarded := context.WithValue(context.Background(), indexRunPublicationKey{}, func() error { return errIndexRunConsumerStopped })
	if err := a.reconcileRunConsumer(guarded, c, reorg); !errors.Is(err, errIndexRunConsumerStopped) {
		t.Fatal("cached reconciliation ignored Off", err)
	}
	c.reconciled = false
	if err := a.reconcileRunConsumer(context.Background(), c, reorg); err != nil {
		t.Fatal(err)
	}
	if probe.calls != 4 {
		t.Fatal("reopened adapter reused reconciliation", probe.calls)
	}
}

func TestTimelineRunCurrentBoundaryJoinNoHiddenPrefixAndRawPromotion(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldHeaders(t, a, headers, 4)
	fieldTestBlocks(t, a, bodies, 1, 2, 3, 4)
	original := fieldSelect(t, a, locatorInputs, 1, 4, true)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{original}}, 200)
	before := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 4 })
	saved := timelineLocatorRanges(t, a, original.ID, bitcoinSpan{1, 4})
	raw := rawRunRequest(t, a, 3, 4)
	raw.AllowPeers, raw.LocalOnly = false, true
	join := fieldSelect(t, a, locatorTransactions, 3, 4, false)
	q := fieldRunRequest{Action: "start", Previous: before.ID, Tracks: []fieldRunTrack{join}, Raw: &raw}
	fieldPost(t, h, q, 200)
	fieldPost(t, h, q, 409)
	rawRangeWait(t, a, "complete")
	fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && len(v.Tracks) == 2 && v.Tracks[1].Through == 4
	})
	for _, n := range []int64{1, 2} {
		rawWindowReceipt(t, a, n, nil)
	}
	for _, n := range []int64{3, 4} {
		rawWindowReceipt(t, a, n, bodies[n])
	}
	timelineLocatorRanges(t, a, join.ID, bitcoinSpan{3, 4})
	if got := timelineLocatorRanges(t, a, original.ID, bitcoinSpan{1, 4}); got.Revision != saved.Revision {
		t.Fatal("joining a narrower range rewrote the existing locator")
	}
}

func TestSelectedAuthorityCapturedTipAllowsExtensionButNotReplacement(t *testing.T) {
	a := runTestApp(t)
	old := a.currentChainAuthority()
	hashAt := a.addressSelectedHashes(context.Background(), old)
	b2 := utxoFixtureBlock(2, old.Hash, utxoFixtureCoinbase(99402, 50))
	installRunProtocolHeader(t, a, &b2)
	if hash, err := hashAt(old.Height); err != nil || hash != old.Hash {
		t.Fatal("ordinary tip extension invalidated captured ancestor", hash, err)
	}
	replacement := utxoFixtureBlock(1, "", utxoFixtureCoinbase(99401, 50))
	installRunProtocolHeader(t, a, &replacement)
	_, err := hashAt(old.Height)
	if err == nil || !isSelectedAuthorityRetry(err) {
		t.Fatal("replacement did not cause typed retry", err)
	}
	if isSelectedAuthorityRetry(context.Canceled) || !errors.Is(selectedAuthorityRetry(context.Canceled), context.Canceled) {
		t.Fatal("cancellation converted to authority retry")
	}
}

func TestSelectedCoreCapturedHeightDoesNotQueryNewLatestTip(t *testing.T) {
	var byHeight, latest atomic.Int64
	newHash := indexDigest("later Core tip")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		var result any
		switch request.Method {
		case "getblockhash":
			byHeight.Add(1)
			var height int64
			_ = json.Unmarshal(request.Params[0], &height)
			if height == 0 {
				result = genesisHashDisplay
			} else {
				result = newHash
			}
		case "getblockchaininfo":
			latest.Add(1)
			result = map[string]any{"blocks": int64(1), "headers": int64(1), "bestblockhash": newHash}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "bod", "result": result, "error": nil})
	}))
	defer server.Close()
	port, _ := strconv.Atoi(server.URL[strings.LastIndex(server.URL, ":")+1:])
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".cookie"), []byte("user:pass"), 0600); err != nil {
		t.Fatal(err)
	}
	a := &app{settings: appSettings{BitcoinDataDir: root, RPCAuthMode: "cookie", RPCPort: port}}
	target, err := a.utxoSelectedTarget(context.Background(), chainAuthorityView{Source: "bitcoin_core", Height: 0, Hash: genesisHashDisplay}, 0)
	if err != nil || target.HashDisplay != genesisHashDisplay || byHeight.Load() != 1 || latest.Load() != 0 {
		t.Fatal("captured height was compared to the newer latest tip", target, err, byHeight.Load(), latest.Load())
	}
}

func TestTimelineRunExtensionDuringLocatorPublicationIsNotTerminal(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	fieldTest(t, a)
	fieldHeaders(t, a, headers, 3)
	fieldTestBlocks(t, a, bodies, 1, 2, 3)
	f, g := stageTimelineLocators(t, a, 1, 3, locatorTransactions, locatorOutputs)
	// A plain extension leaves all three staged header commitments valid.
	fieldHeaders(t, a, headers, 4)
	if err := f.publishGroup(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	for _, track := range f.view.Tracks {
		if track.Through != 3 || track.State == "error" {
			t.Fatal("extension changed the finite approval", track)
		}
		timelineLocatorRanges(t, a, track.ID, bitcoinSpan{1, 3})
	}
}

func TestTimelineRunPausedJoinWaitsAndPreservesLiveAndFiniteChoices(t *testing.T) {
	a, _, bodies, headers := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldHeaders(t, a, headers, 3)
	fieldTestBlocks(t, a, bodies, 1, 2, 3)
	live := fieldSelect(t, a, locatorOutputs, 1, 3, true)
	finite := fieldSelect(t, a, locatorInputs, 2, 3, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{live}}, 200)
	v := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" })
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: v.ID}, 200)
	paused := a.fieldRun.snapshot()
	join := fieldRunRequest{Action: "start", Previous: paused.ID, Tracks: []fieldRunTrack{finite}}
	fieldPost(t, h, join, 409)
	fieldRestart(t, a)
	got := a.fieldRun.snapshot()
	if got.State != "paused" || got.ID != paused.ID || len(got.Tracks) != 1 || !got.Tracks[0].Follow {
		t.Fatal("paused selection changed", got)
	}
	timelineLocatorRanges(t, a, finite.ID)
	fieldPost(t, h, fieldRunRequest{Action: "resume", Previous: got.ID}, 200)
	join.Previous = a.fieldRun.snapshot().ID
	fieldPost(t, h, join, 200)
	done := fieldWait(t, a, func(v *fieldRunView) bool {
		return v.State == "following" && len(v.Tracks) == 2 && v.Tracks[1].State == "complete"
	})
	if done.Tracks[1].Follow || done.Tracks[1].Through != 3 || !done.Tracks[0].Follow {
		t.Fatal("the resumed job mixed Live and fixed choices", done)
	}
	timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{2, 3})
}

func TestTimelineRunRequiredOriginIsExplicitAndCannotBeSkipped(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	h := fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 2, 3)
	// Missing genesis is allowed for a range lookup, never for state.
	for _, id := range []string{coinTrack, keyedTrack} {
		state := fieldSelect(t, a, id, 2, 3, true)
		if id == keyedTrack {
			state.Recipe = state.FromHash
		}
		if err := state.valid(); err == nil || !strings.Contains(err.Error(), "continuous chain from genesis") {
			t.Fatal("missing continuous-prefix diagnostic", id, err)
		}
		state.From, state.FromHash = 0, genesisHashDisplay
		if err := state.valid(); err != nil {
			t.Fatal("valid genesis origin rejected", id, err)
		}
	}
	req := fieldRunRequest{Action: "start"}
	for _, id := range []string{locatorSpenders, transactionsValue, transactionsScript} {
		req.Tracks = append(req.Tracks, fieldSelect(t, a, id, 2, 3, false))
	}
	fieldPost(t, h, req, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	timelineLocatorRanges(t, a, locatorSpenders, bitcoinSpan{2, 3})
	if tip := checkedTipTest(t, a).tip(); tip.Height != -1 || tip.Rows != 0 {
		t.Fatal("partial output history invented a Chain State prefix", tip)
	}
}

func TestTimelineRunPublicationFencesNewJoinAndDurableStopBeforeCancel(t *testing.T) {
	a := runTestApp(t)
	zero := int64(0)
	request := indexRunRequest{In: &zero, Out: &zero, Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}
	plan, err := a.planIndexRun(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	p := plan.Consumers[0]
	a.indexRunMu.Lock()
	if err = a.loadIndexRunLocked(); err != nil {
		t.Fatal(err)
	}
	a.indexRunState.Configured = true
	a.indexRunState.Prepared = plan.Request
	a.indexRunState.Run = &indexRunRecord{ID: "guard-test", State: "running", Request: plan.Request, Consumers: []indexRunProgress{p}}
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.amendIndexRun(context.Background(), indexRunAmendment{RunID: "guard-test", AdmissionRevision: 1, Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err == nil || !strings.Contains(err.Error(), "no recorded join boundary") {
		t.Fatal("expected a refusal to guess the processing boundary of an older run", err)
	}
	guarded := a.indexRunBoundConsumerContext(context.Background(), p)
	if err = checkIndexRunPublication(guarded); err != nil {
		t.Fatal(err)
	}
	a.indexRunMu.Lock()
	boundary := int64(1)
	a.indexRunState.Run.Consumers[0].EffectiveFrom = &boundary
	a.indexRunState.Run.Consumers[0].AdmissionState = "pending"
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err = checkIndexRunPublication(guarded); !errors.Is(err, errIndexRunAdmissionChanged) {
		t.Fatal("old cohort published after new effective boundary", err)
	}
	a.indexRunMu.Lock()
	a.indexRunState.Run.State = "cancelled"
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err = checkIndexRunPublication(guarded); !errors.Is(err, errIndexRunConsumerStopped) {
		t.Fatal("durable Stop allowed publication before context cancellation", err)
	}
}
