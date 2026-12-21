package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fieldTest(t *testing.T, a *app) *http.ServeMux {
	t.Helper()
	h := http.NewServeMux()
	a.registerIndexRoutes(h)
	t.Cleanup(func() { a.closeFieldRun(); a.closeRawRange() })
	return h
}
func fieldSelect(t *testing.T, a *app, id string, from, to int64, live bool) fieldRunTrack {
	t.Helper()
	first, e := a.blockHashTarget(from)
	if e != nil {
		t.Fatal(e)
	}
	last, e := a.blockHashTarget(to)
	if e != nil {
		t.Fatal(e)
	}
	return fieldRunTrack{ID: id, Fields: fieldRunFields(id), From: from, To: to, FromHash: first.HashDisplay, ToHash: last.HashDisplay, Follow: live}
}
func fieldWait(t *testing.T, a *app, ok func(*fieldRunView) bool) *fieldRunView {
	t.Helper()
	until := time.Now().Add(14 * time.Second)
	for time.Now().Before(until) {
		s := a.fieldRun.snapshot()
		if ok(s) {
			return s
		}
		if s.State == "error" {
			t.Fatal(s)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("field timeout", a.fieldRun.snapshot())
	return nil
}
func fieldTestBlocks(t *testing.T, a *app, bodies [][]byte, ns ...int) {
	t.Helper()
	dir := filepath.Join(a.dataDir, "indexes", "sources")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for _, n := range ns {
		v, e := a.blockHashTarget(int64(n))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, v.HashDisplay+".block"), bodies[n], 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func fieldHeaders(t *testing.T, a *app, headers []byte, tip int) {
	t.Helper()
	a.headerChainMu.Lock()
	defer a.headerChainMu.Unlock()
	if e := os.WriteFile(a.headersPath, headers[:80*(tip+1)], 0600); e != nil {
		t.Fatal(e)
	}
}
func fieldPost(t *testing.T, h http.Handler, r fieldRunRequest, status int) {
	t.Helper()
	raw, _ := json.Marshal(r)
	w := indexInterfaceCall(h, "POST", "/api/v1/table/field-run", string(raw))
	if w.Code != status {
		t.Fatalf("wanted %d got %d %s", status, w.Code, w.Body.String())
	}
}
func fieldRestart(t *testing.T, a *app) {
	t.Helper()
	a.closeFieldRun()
	a.fieldRun = fieldRunController{service: newTableSegments(a)}
	if a.fieldRun.snapshot().State != "idle" {
		t.Fatal("status started work")
	}
	a.restoreFieldRun()
}
func TestFieldRunLiveRecheckAfterCommit(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	a.fieldRun.service.verifyBudget = 1
	fieldHeaders(t, a, h, 4)
	fieldTestBlocks(t, a, b, 1, 2, 3, 4)
	x := fieldSelect(t, a, "blocks.transaction_count", 1, 4, true)
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	follow := func(at int64) func(*fieldRunView) bool {
		return func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == at }
	}
	old := fieldWait(t, a, follow(4))
	for i := int64(1); i <= 4; i++ {
		v, err := a.blockHashTarget(i)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(filepath.Join(a.dataDir, "indexes", "sources", v.HashDisplay+".block")); err != nil {
			t.Fatal(err)
		}
	}
	installTableBody(t, a, b[5])
	fieldHeaders(t, a, h, 5)
	if got := fieldWait(t, a, follow(5)); got.ID != old.ID {
		t.Fatal("live run changed during bounded recheck")
	}
}
func TestFieldRunColdResumeAndControls(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldHeaders(t, a, h, 4)
	fieldTestBlocks(t, a, b, 1, 2, 3, 4)
	x := fieldSelect(t, a, "blocks.transaction_count", 1, 4, true)
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	following := func(height int64) func(*fieldRunView) bool {
		return func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == height }
	}
	old := fieldWait(t, a, following(4))
	fieldPost(t, m, fieldRunRequest{Action: "pause", Previous: old.ID}, 200)
	fieldHeaders(t, a, h, 5)
	fieldTestBlocks(t, a, b, 5)
	fieldRestart(t, a)
	p := a.fieldRun.snapshot()
	if p.State != "paused" || a.fieldRun.cancel != nil {
		t.Fatal(p)
	}
	fieldPost(t, m, fieldRunRequest{Action: "resume", Previous: old.ID}, 409)
	// No older block is available for another fetch. Continuing requires
	// checking and reusing the four original columnar records.
	for i := 1; i <= 4; i++ {
		v, _ := a.blockHashTarget(int64(i))
		if e := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", v.HashDisplay+".block")); e != nil {
			t.Fatal(e)
		}
	}
	if e := a.changeFieldRun(fieldRunRequest{Action: "resume", Previous: p.ID}); e != nil {
		t.Fatal(e)
	}
	fieldWait(t, a, following(5))
	fieldRestart(t, a)
	fieldWait(t, a, following(5))
	fieldHeaders(t, a, h, 6)
	fieldTestBlocks(t, a, b, 6)
	after := fieldWait(t, a, following(6))
	if e := a.changeFieldRun(fieldRunRequest{Action: "cancel", Previous: after.ID}); e != nil {
		t.Fatal(e)
	}
	fieldRestart(t, a)
	if a.fieldRun.snapshot().State != "stopped" || a.fieldRun.cancel != nil {
		t.Fatal("cancel lost")
	}
	data, _, e := a.fieldRun.service.readLive(context.Background(), "", "")
	if e != nil {
		t.Fatal(e)
	}
	ls := data.(tableLiveCatalogue)
	if len(ls.Sources) != 1 || ls.Sources[0].Segments != 3 || ls.Sources[0].Through != 6 {
		t.Fatal(ls.Sources)
	}
}
func TestFieldRunAddWhileRawLive(t *testing.T) {
	a, peer, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldHeaders(t, a, h, 3)
	req := rawRunRequest(t, a, 2, 3)
	req.Follow = true
	done := sharedReplies(peer, b[2], b[3], b[4])
	// A Live job at the tip. Its peer permission is moot because Raw leads.
	fast := fieldSelect(t, a, "outputs.value_sats", 2, 3, true)
	fast.AllowPeers = true
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{fast}, Raw: &req}, 200)
	v := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == 3 })
	rawID := a.rawRange.snapshot().ID
	// Block 1 missing on purpose. The backfill cannot catch up yet. A new
	// block must nevertheless get through both already-live consumers.
	backfill := fieldSelect(t, a, "inputs.script_sig", 1, 3, true)
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{backfill}, Previous: v.ID, RawID: rawID}, 200)
	fieldWait(t, a, func(r *fieldRunView) bool { return r.Tracks[1].State == "waiting" })
	fieldHeaders(t, a, h, 4)
	s := fieldWait(t, a, func(r *fieldRunView) bool { return r.Tracks[0].Through == 4 && r.Tracks[1].Through == 0 })
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if x := a.rawRange.snapshot(); x.ID != rawID || !x.active() || x.Through != 4 {
		t.Fatal(x)
	}
	rawWindowReceipt(t, a, 4, b[4])
	fieldTestBlocks(t, a, b, 1)
	fieldWait(t, a, func(r *fieldRunView) bool { return r.State == "following" && r.Tracks[1].Through == 4 })
	fieldPost(t, m, fieldRunRequest{Action: "pause", Previous: s.ID, RawID: rawID}, 200)
	if a.rawRange.snapshot().State != "paused" || a.fieldRun.snapshot().State != "paused" {
		t.Fatal("pause failed")
	}
	fieldPost(t, m, fieldRunRequest{Action: "resume", Previous: a.fieldRun.snapshot().ID, RawID: rawID}, 200)
	fieldWait(t, a, func(r *fieldRunView) bool { return r.State == "following" })
	fieldPost(t, m, fieldRunRequest{Action: "cancel", Previous: a.fieldRun.snapshot().ID, RawID: rawID}, 200)
	if a.rawRange.snapshot().State != "cancelled" || a.fieldRun.snapshot().State != "stopped" {
		t.Fatal("stop failed")
	}
}
func TestFieldRunIndependentPeerSharing(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(fmt.Sprintf("live_%t", live), func(t *testing.T) {
			a, peer, b, h := tablePeerFixture(t)
			m := fieldTest(t, a)
			fieldHeaders(t, a, h, 5)
			done := sharedReplies(peer, b[1], b[2], b[3], b[4], b[5])
			want := "complete"
			if live {
				want = "following"
			}
			x := fieldSelect(t, a, "outputs.value_sats", 1, 5, live)
			y := fieldSelect(t, a, "inputs.script_sig", 1, 5, live)
			x.AllowPeers = true
			y.AllowPeers = true
			fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x, y}}, 200)
			fieldWait(t, a, func(r *fieldRunView) bool {
				return r.State == want && r.Tracks[0].Through == 5 && r.Tracks[1].Through == 5
			})
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			for i := 1; i <= 5; i++ {
				rawWindowReceipt(t, a, int64(i), nil)
			}
		})
	}
}
func TestFieldRunLocalArchiveRollAndJoin(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldHeaders(t, a, h, 3)
	raw := rawRunRequest(t, a, 1, 3)
	raw.LocalOnly = true
	raw.Follow = true
	if raw.valid() {
		t.Fatal("ambiguous source accepted")
	}
	raw.AllowPeers = false
	fieldTestBlocks(t, a, b, 1, 2)
	x := fieldSelect(t, a, "blocks.transaction_count", 2, 3, true)
	x.Keep = 2
	x.Owner = indexDigest("qa active latest two")
	fieldPost(t, m, fieldRunRequest{Action: "start", Raw: &raw, Tracks: []fieldRunTrack{x}}, 200)
	held := rawRangeWait(t, a, "waiting")
	if !strings.Contains(held.Message, "local block 3") || held.Through != 2 {
		t.Fatal(held)
	}
	fieldWait(t, a, func(r *fieldRunView) bool { return r.Tracks[0].Through == 2 })
	fieldTestBlocks(t, a, b, 3)
	v := fieldWait(t, a, func(r *fieldRunView) bool { return r.State == "following" && r.Tracks[0].Through == 3 })
	fieldRestart(t, a)
	fieldHeaders(t, a, h, 5)
	fieldTestBlocks(t, a, b, 4, 5)
	w := fieldWait(t, a, func(r *fieldRunView) bool { return r.State == "following" && r.Tracks[0].Through == 5 })
	if w.ID != v.ID || w.Tracks[0].First != 4 {
		t.Fatal(w)
	}
	for n := 1; n <= 5; n++ {
		rawWindowReceipt(t, a, int64(n), b[n])
	}
	fieldPost(t, m, fieldRunRequest{Action: "remove", Track: x.ID, Previous: w.ID}, 200)
	if a.fieldRun.snapshot().State != "stopped" || !a.rawRange.snapshot().active() {
		t.Fatal("did not stop just the field")
	}
}
func TestFieldRunNewTipPriorityOverAvailableBackfill(t *testing.T) {
	f := fieldRunner{tip: 6, raw: rawRangeRun{State: "running", Through: 6, rawRangeRequest: rawRangeRequest{Follow: true}}, phase: map[string]bool{}}
	track := func(id string) fieldRunProgress {
		return fieldRunProgress{fieldRunTrack: fieldRunTrack{ID: id, From: 0, To: 5, Follow: true, AllowPeers: true, Fields: fieldRunFields(id)}}
	}
	f.view.Tracks = []fieldRunProgress{track("inputs.script_sig"), track("outputs.value_sats"), track("transactions.locktime")}
	ls := []tableSegmentStatus{{State: "ready", From: 0, To: 5, Through: 5, VerifiedThrough: 5, Fields: fieldRunFields("outputs.value_sats"), Live: true}}
	want := f.choose(ls)
	if want == nil || want.at != 6 || want.index != 1 || want.peers {
		t.Fatalf("tip lost priority %+v", want)
	}
	ls[0].To = 6
	ls[0].VerifiedThrough = 6
	ls[0].Through = 6
	want = f.choose(ls)
	if want == nil || want.at != 0 || want.index != 0 || want.peers {
		t.Fatalf("backfill not resumed %+v", want)
	}
}
func TestFieldRunAnchorsAndCorruption(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldTestBlocks(t, a, b, 1, 2)
	x := fieldSelect(t, a, "blocks.transaction_count", 1, 2, false)
	for _, mutate := range []func(*fieldRunTrack){
		func(v *fieldRunTrack) { v.Fields = []string{"header", "block"} },
		func(v *fieldRunTrack) { v.ID = "blocks.height" },
		func(v *fieldRunTrack) { v.ID = "custom:blocks:formula" },
		func(v *fieldRunTrack) { v.FromHash = strings.Repeat("f", 64) },
		func(v *fieldRunTrack) { v.ToHash = strings.Repeat("f", 64) },
		func(v *fieldRunTrack) { v.Keep = 5 },
	} {
		bad := x
		mutate(&bad)
		fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{bad}}, 409)
	}
	if a.fieldRun.cancel != nil {
		t.Fatal("invalid admission")
	}
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	r := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	old := r.ID
	fieldHeaders(t, a, h, 2)
	x.Follow = true
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}, Previous: old}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" })
	h[160] ^= 1
	fieldHeaders(t, a, h, 2)
	failed := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "error" })
	if !strings.Contains(failed.Message, "changed") {
		t.Fatal(failed)
	}
	a.closeFieldRun()
	if e := os.WriteFile(fieldIntentPath(a.dataDir), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	fieldRestart(t, a)
	if got := a.fieldRun.snapshot(); got.State != "error" || a.fieldRun.cancel != nil {
		t.Fatal(fmt.Sprint(got))
	}
}

func TestFieldRunLiveLookupAcrossRestart(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldTestBlocks(t, a, b, 1, 2, 3, 4)
	fieldHeaders(t, a, h, 2)
	x := fieldSelect(t, a, "outputs.value_sats", 1, 2, true)
	x.Secondary = true
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x}}, 200)
	for end := 2; end <= 4; end++ {
		if end == 3 {
			fieldRestart(t, a)
		}
		fieldHeaders(t, a, h, end)
		fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[0].Through == int64(end) })
		s := a.fieldRun.service
		ctx := context.Background()
		// Select the public catalogue, holding its normal serialization token.
		s.slot <- struct{}{}
		data, _, err := s.readLive(ctx, "", "")
		<-s.slot
		if err != nil {
			t.Fatal(err)
		}
		rows := data.(tableLiveCatalogue).Sources
		if len(rows) != 1 {
			t.Fatal(rows)
		}
		p := secondarySource{Kind: "live", ID: rows[0].ID, Revision: rows[0].Revision}
		amount := &secondaryValue{"integer", "5000000000"}
		result, err := s.secondary(ctx, secondaryRequest{Action: "filter", Source: p, Table: "outputs", Field: "value_sats", Lower: amount, Upper: amount})
		if err != nil {
			t.Fatal(err)
		}
		page := result.(secondaryPage)
		if page.Mode != "index" || page.Total != int64(end) || len(page.Rows) != end {
			t.Fatal(page)
		}
	}
}
