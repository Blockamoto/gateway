package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Use the same settings handler as the desktop. The fixture only allows
// in-process peers and has automatic discovery and dialing disabled.
func timelineNetworkSetting(t *testing.T, a *app, offline bool) {
	t.Helper()
	changed := a.tableSourceChanges()
	body := strings.NewReader(fmt.Sprintf(`{"network_disabled":%t}`, offline))
	w := httptest.NewRecorder()
	a.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/v1/settings", body))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	select {
	case <-changed:
	default:
		t.Fatal("settings did not notify the active workers")
	}
}

func timelinePeerRequests(a *app) uint64 {
	d := a.network.blockDownloader()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.requests
}

func TestTablePeerPolicyReview(t *testing.T) {
	s := appSettings{Onboarded: true, CoreDisabled: true, CoreMountDisabled: true, NetworkDisabled: true}
	if !s.tablePeerSelected() || s.tablePeerSource() {
		t.Fatal("a temporarily offline direct source must wait for network access")
	}
	for _, local := range []appSettings{
		{Onboarded: true, CoreDisabled: true},
		{Onboarded: true, CoreMountDisabled: true},
		{Onboarded: true, CoreDisabled: true, CoreMountDisabled: true, NetworkDisabledByCore: true},
		{CoreDisabled: true, CoreMountDisabled: true},
	} {
		if local.tablePeerSelected() || local.tablePeerSource() {
			t.Fatal("an unconfigured or local provider was treated as a direct peer selection")
		}
	}
}

func reconnectTimelinePeer(t *testing.T, a *app, block []byte) <-chan error {
	t.Helper()
	local, remote := net.Pipe()
	t.Cleanup(func() { remote.Close() })
	session := sessionRepairManaged(t, a, local, "127.0.0.1:60201")
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	return sharedReplies(remote, block)
}

func TestTablePeerPolicyInterruptedFetch(t *testing.T) {
	a, peer, b, _ := tablePeerFixture(t)
	defer a.closeRawRange()
	req := rawRunRequest(t, a, 2, 2)
	initial := rawRangePost(t, a, "run", req, 200)
	msg, err := readMessage(peer)
	if err != nil || msg.command != "getdata" || !bytes.Equal(msg.payload, sessionRepairBlockRequest(b[2])) {
		t.Fatal("missing initial request", msg.command, err)
	}
	// Disconnect while the response is outstanding. No partial body may
	// advance coverage, and a subsequent retry must check the same block.
	timelineNetworkSetting(t, a, true)
	pause := rawRangeWait(t, a, "waiting")
	if pause.Through != 1 || pause.ID != initial.ID {
		t.Fatal(pause)
	}
	rawWindowReceipt(t, a, 2, nil)
	done := reconnectTimelinePeer(t, a, b[2])
	timelineNetworkSetting(t, a, false)
	final := rawRangeWait(t, a, "complete")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if final.ID != initial.ID || final.Through != 2 || timelinePeerRequests(a) != 2 {
		t.Fatal(final)
	}
	rawWindowReceipt(t, a, 2, b[2])
}

func TestTablePeerPolicyOfflineLiveCatchup(t *testing.T) {
	a, peer, b, headers := tablePeerFixture(t)
	mux := fieldTest(t, a)
	fieldHeaders(t, a, headers, 2)
	fieldTestBlocks(t, a, b, 0, 1)
	rawRangeOffline(a, true)
	a.setStatus(func(st *appStatus) { st.HeaderCatchupPending = true })
	raw := rawRunRequest(t, a, 0, 2)
	raw.Follow = true
	var tracks []fieldRunTrack
	// Chain State follows the three Transactions fields. Let the
	// controller derive it from their common continuous checkpoint.
	for _, id := range append([]string{transactionsValue, transactionsScript}, locatorIDs[:]...) {
		x := fieldSelect(t, a, id, 0, 2, true)
		x.AllowPeers = true
		tracks = append(tracks, x)
	}
	fieldPost(t, mux, fieldRunRequest{Action: "start", Raw: &raw, Tracks: tracks}, 200)
	at := func(height int64, state string) func(*fieldRunView) bool {
		return func(v *fieldRunView) bool {
			if v.State != state || len(v.Tracks) != len(tracks) {
				return false
			}
			for _, row := range v.Tracks {
				if row.Through != height || !row.AllowPeers || row.State != state {
					return false
				}
			}
			return true
		}
	}
	waiting := rawRangeWait(t, a, "waiting")
	if waiting.Through != 1 || !strings.Contains(waiting.Message, "Offline") {
		t.Fatal(waiting)
	}
	initial := fieldWait(t, a, at(1, "waiting"))
	timelineNetworkSetting(t, a, false)
	fieldWait(t, a, func(v *fieldRunView) bool {
		return strings.Contains(a.rawRange.snapshot().Message, "Block Headers")
	})
	if n := timelinePeerRequests(a); n != 0 {
		t.Fatal("request before initial sync", n)
	}
	done := sharedReplies(peer, b[2])
	if err := a.finishHeaderResponse(context.Background(), "current", "checked"); err != nil {
		t.Fatal(err)
	}
	fieldWait(t, a, at(2, "following"))
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	timelineNetworkSetting(t, a, true)
	fieldHeaders(t, a, headers, 3)
	missing := rawRangeWait(t, a, "waiting")
	if missing.Through != 2 || timelinePeerRequests(a) != 1 {
		t.Fatal("Live fetched while offline", missing)
	}
	// Saving offline closes the first transport. Attach a new peer for Live.
	done = reconnectTimelinePeer(t, a, b[3])
	timelineNetworkSetting(t, a, false)
	last := fieldWait(t, a, at(3, "following"))
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	saved := a.rawRange.snapshot()
	if saved.ID != waiting.ID || last.ID != initial.ID || saved.Through != 3 || timelinePeerRequests(a) != 2 {
		t.Fatal("wrong admission or duplicate download", saved, last)
	}
	if tip := checkedTipTest(t, a).tip(); tip.Height != 3 {
		t.Fatal("Chain State did not follow the reconnected tracks", tip)
	}
}

func TestTablePeerPolicyFieldReconnect(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(fmt.Sprintf("live=%t", live), func(t *testing.T) {
			a, peer, blocks, _ := tablePeerFixture(t)
			mux := fieldTest(t, a)
			rawRangeOffline(a, true)
			track := fieldSelect(t, a, "outputs.value_sats", 1, 6, live)
			track.AllowPeers = true
			fieldTestBlocks(t, a, blocks, 1, 2, 3, 5, 6)
			fieldPost(t, mux, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{track}}, 200)
			blocked := func(v *fieldRunView) bool {
				return v.State == "waiting" && v.Tracks[0].Through == 3 && strings.Contains(v.Tracks[0].Message, "Offline")
			}
			initial := fieldWait(t, a, blocked)
			fieldRestart(t, a)
			fieldWait(t, a, blocked)
			if n := timelinePeerRequests(a); n != 0 {
				t.Fatal("download while offline", n)
			}
			done := tablePeerReplies(peer, blocks[4])
			timelineNetworkSetting(t, a, false)
			want := "complete"
			if live {
				want = "following"
			}
			final := fieldWait(t, a, func(v *fieldRunView) bool {
				return v.State == want && v.Tracks[0].Through == 6
			})
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if initial.ID != final.ID || timelinePeerRequests(a) != 1 {
				t.Fatal("unexpected restart or requests", final)
			}
		})
	}
}

func TestTablePeerPolicyExplicitLocalStaysLocal(t *testing.T) {
	a, _, blocks, _ := tablePeerFixture(t)
	defer a.closeRawRange()
	rawRangeOffline(a, true)
	q := rawRunRequest(t, a, 1, 1)
	q.AllowPeers, q.LocalOnly = false, true
	initial := rawRangePost(t, a, "run", q, 200)
	rawRangeWait(t, a, "waiting")
	rawRangeRestart(t, a)
	timelineNetworkSetting(t, a, false)
	until := time.Now().Add(4 * time.Second)
	for !strings.Contains(a.rawRange.snapshot().Message, "local only") {
		if time.Now().After(until) {
			t.Fatal(a.rawRange.snapshot())
		}
		time.Sleep(10 * time.Millisecond)
	}
	fieldTestBlocks(t, a, blocks, 1)
	a.wakeTableSources()
	final := rawRangeWait(t, a, "complete")
	if final.ID != initial.ID || final.AllowPeers || timelinePeerRequests(a) != 0 {
		t.Fatal("changed explicit local policy", final)
	}
}
