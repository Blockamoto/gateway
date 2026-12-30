package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// These fixtures exercise the original standalone coin API on an old
// data directory. A new Transactions profile never writes those records.
func legacyCoinFixture(t *testing.T, a *app) {
	t.Helper()
	p := windowPin(t, a)
	if err := os.MkdirAll(filepath.Join(p.programRoot(), tableLiveDirectory), 0700); err != nil {
		t.Fatal(err)
	}
}

func stateFillSources(t *testing.T, a *app, bodies [][]byte, skip int) {
	t.Helper()
	for i := range bodies {
		if i != skip {
			fieldTestBlocks(t, a, bodies, i)
		}
	}
}
func checkedTipTest(t *testing.T, a *app) stateHead {
	t.Helper()
	p := windowPin(t, a)
	p.live = false
	var head stateHead
	if e := p.readCoins(context.Background(), func(d *tableStateDB, h stateHead) error { head = h; return nil }); e != nil {
		t.Fatal(e)
	}
	return head
}
func TestRetentionContinuousCursor(t *testing.T) {
	track := fieldRunTrack{ID: coinTrack, Fields: []string{"header", coinTrack}, FromHash: genesisHashDisplay, ToHash: stateTestID(1 << 20), To: 1 << 20}
	if e := track.valid(); e != nil {
		t.Fatalf("cursor was treated as one giant column: %v", e)
	}
	for _, bad := range []int64{-1, 1 << 31} {
		track.To = bad
		if track.valid() == nil {
			t.Fatal("out-of-range state end accepted")
		}
	}
	track.To = 1 << 20
	track.ID = locatorOutputs
	track.Fields[1] = locatorOutputs
	if track.valid() == nil {
		t.Fatal("changed the range limit for unrelated results")
	}
}

func TestRetentionOnDisk(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	legacyCoinFixture(t, a)
	mux := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	req := fieldRunRequest{Action: "start"}
	for _, id := range append([]string{coinTrack}, locatorIDs[:]...) {
		x := fieldSelect(t, a, id, 0, 170, false)
		if id == coinTrack {
			x.Amounts = true
			x.Scripts = true
		}
		req.Tracks = append(req.Tracks, x)
	}
	fieldPost(t, mux, req, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	h := checkedTipTest(t, a)
	if h.tip().Height != 170 || h.tip().Rows != 171 || h.tip().Total != 850000000000 {
		t.Fatal(h.tip())
	}
	p := windowPin(t, a)
	for _, id := range locatorIDs {
		track, e := readLocatorHead(p, id)
		if e != nil || !slices.Equal(track.coverage(), []bitcoinSpan{{0, 170}}) {
			t.Fatal(id, e, track.coverage())
		}
	}
	if _, e := os.Stat(rawSegmentPath(a.dataDir, 0)); !os.IsNotExist(e) {
		t.Fatal("unexpected raw archive")
	}
	// Exercise rollback without either block body or locator data.
	if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "indexes", "source-test-backup")); e != nil {
		t.Fatal(e)
	}
	var headers []byte
	for _, raw := range bodies {
		headers = append(headers, raw[:80]...)
	}
	if r := currentReply(t, mux, ""); !r.Current || r.Revision != h.Revision || r.RecoverTo != nil {
		t.Fatal("could not preview saved tip", r)
	}
	fieldHeaders(t, a, headers, 169)
	if r := currentReply(t, mux, ""); r.Current || r.State != "recovery" || r.Total != nil || r.RecoverTo == nil || *r.RecoverTo != 169 || len(r.Coverage) != 0 {
		t.Fatal("cached preview did not check the new branch", r)
	}
	runner := &fieldRunner{coinHead: h, coinFork: 169}
	runner.view.Tracks = []fieldRunProgress{{}}
	if _, err := runner.coinCandidate(0, 168); err == nil {
		t.Fatal("approved a rollback below the common ancestor")
	}
	if c, err := runner.coinCandidate(0, 169); err != nil || !c.rewindState {
		t.Fatal("expected a rollback to the common ancestor", c, err)
	}
	lookup := fmt.Sprintf(`{"txid":"%s","vout":1,"height":170,"tx_index":1}`, stateViewTest(t, bodies, 170).Transactions[1].TxID)
	if r := currentReply(t, mux, lookup); r.State != "recovery" || r.Current || r.Total != nil || r.Match.Status != "unknown" || r.Revision != h.Revision || len(r.Coverage) != 0 {
		t.Fatal("served a stale branch during recovery", r)
	}
	state := fieldSelect(t, a, coinTrack, 0, 169, false)
	state.Amounts = true
	state.Scripts = true
	fieldPost(t, mux, fieldRunRequest{Action: "start", Previous: a.fieldRun.snapshot().ID, Tracks: []fieldRunTrack{state}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	restored := checkedTipTest(t, a)
	if restored.tip().Rows != 169 || restored.tip().Total != 845000000000 {
		t.Fatal(restored.tip())
	}
	fieldHeaders(t, a, headers, 170)
	if r := currentReply(t, mux, lookup); r.State != "ready" || r.Current || r.Tip != 170 || r.Height != 169 || r.Match.Status != "unknown" {
		t.Fatal("resolved an output beyond the retained checkpoint", r)
	}
	fieldTestBlocks(t, a, bodies, 170)
	state.To = 170
	state.ToHash = h.tip().Hash
	fieldPost(t, mux, fieldRunRequest{Action: "start", Previous: a.fieldRun.snapshot().ID, Tracks: []fieldRunTrack{state}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	if checkedTipTest(t, a).Revision != h.Revision {
		t.Fatal("replay changed the checkpoint")
	}
}
func TestRetentionNoLocatorsGap(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	legacyCoinFixture(t, a)
	mux := fieldTest(t, a)
	stateFillSources(t, a, bodies, 39)
	x := fieldSelect(t, a, coinTrack, 0, 170, false)
	fieldPost(t, mux, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "waiting" && v.Tracks[0].Through == 38 })
	if h := checkedTipTest(t, a); h.tip().Rows != 38 || h.tip().Total != 0 {
		t.Fatal(h.tip())
	}
	fieldPost(t, mux, fieldRunRequest{Action: "pause", Previous: a.fieldRun.snapshot().ID}, 200)
	fieldRestart(t, a)
	if a.fieldRun.snapshot().State != "paused" {
		t.Fatal("lost pause")
	}
	fieldTestBlocks(t, a, bodies, 39)
	fieldPost(t, mux, fieldRunRequest{Action: "resume", Previous: a.fieldRun.snapshot().ID}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	if h := checkedTipTest(t, a); h.tip().Rows != 171 {
		t.Fatal(h.tip())
	}
	if _, e := os.Stat(filepath.Dir(locatorPath(windowPin(t, a), locatorInputs, "head.json"))); !os.IsNotExist(e) {
		t.Fatal("unexpected locator")
	}
}
func TestRetentionFollowReopen(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	legacyCoinFixture(t, a)
	mux := fieldTest(t, a)
	stateFillSources(t, a, bodies, -1)
	headers := bytes.NewBuffer(nil)
	for _, raw := range bodies {
		headers.Write(raw[:80])
	}
	fieldHeaders(t, a, headers.Bytes(), 169)
	x := fieldSelect(t, a, coinTrack, 0, 169, true)
	x.Amounts = true
	fieldPost(t, mux, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 169 })
	fieldRestart(t, a)
	fieldHeaders(t, a, headers.Bytes(), 170)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 170 })
	fieldHeaders(t, a, headers.Bytes(), 169)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 169 })
	if h := checkedTipTest(t, a); h.tip().Rows != 169 {
		t.Fatal(h.tip())
	}
	t.Log("Live followed, restarted, caught up and disconnected without manual rescan", time.Now().UTC())
}
