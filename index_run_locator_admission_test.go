package main

import (
	"slices"
	"sync"
	"testing"
)

// Hold the same slot that a competing Table job would use. This lets the
// controller accept, amend and drain requests before a worker can publish.
func holdTimelineWriter(t *testing.T, a *app) func() {
	t.Helper()
	slot := a.fieldRun.service.slot
	select {
	case slot <- struct{}{}:
	default:
		t.Fatal("expected an idle Table writer")
	}
	release := sync.OnceFunc(func() { <-slot })
	t.Cleanup(release)
	return release
}

func timelineLocatorRanges(t *testing.T, a *app, id string, want ...bitcoinSpan) locatorHead {
	t.Helper()
	p := windowPin(t, a)
	p.live = false
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	h, err := readLocatorHead(p, id)
	if err != nil || !slices.Equal(h.coverage(), want) {
		t.Fatalf("%s coverage %v, want %v, read error %v", id, h.coverage(), want, err)
	}
	return h
}

func TestTimelineRunLocatorPendingFlushAcceptsLegalLiveAmendment(t *testing.T) {
	for _, initialLive := range []bool{false, true} {
		t.Run(map[bool]string{true: "live-first", false: "finite-first"}[initialLive], func(t *testing.T) {
			a, _, bodies, headers := tablePeerFixture(t)
			handler := fieldTest(t, a)
			fieldHeaders(t, a, headers, 3)
			fieldTestBlocks(t, a, bodies, 1, 2, 3)
			release := holdTimelineWriter(t, a)
			first := fieldSelect(t, a, locatorTransactions, 1, 3, initialLive)
			second := fieldSelect(t, a, locatorOutputs, 2, 3, !initialLive)
			fieldPost(t, handler, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{first}}, 200)
			original := a.fieldRun.snapshot()
			fieldPost(t, handler, fieldRunRequest{Action: "start", Previous: original.ID, Tracks: []fieldRunTrack{second}}, 200)
			joined := a.fieldRun.snapshot()
			if joined.ID == original.ID || len(joined.Tracks) != 2 || joined.Tracks[0].Follow != initialLive || joined.Tracks[1].Follow == initialLive {
				t.Fatal("join changed the reviewed choices", joined)
			}
			timelineLocatorRanges(t, a, first.ID)
			timelineLocatorRanges(t, a, second.ID)
			release()
			fieldWait(t, a, func(v *fieldRunView) bool {
				return v.State == "following" && v.Tracks[0].Through == 3 && v.Tracks[1].Through == 3
			})
			live, finite := first, second
			if !initialLive {
				live, finite = second, first
			}
			fixed := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{finite.From, 3})
			installTableBody(t, a, bodies[4])
			fieldHeaders(t, a, headers, 4)
			fieldWait(t, a, func(v *fieldRunView) bool {
				for _, x := range v.Tracks {
					if x.ID == live.ID && x.Through == 4 {
						return true
					}
				}
				return false
			})
			timelineLocatorRanges(t, a, live.ID, bitcoinSpan{live.From, 4})
			if got := timelineLocatorRanges(t, a, finite.ID, bitcoinSpan{finite.From, 3}); got.Revision != fixed.Revision {
				t.Fatal("Live publication rewrote the finite track")
			}
		})
	}
}

func TestTimelineRunLocatorPendingFlushRetainsAdmissionFences(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	handler := fieldTest(t, a)
	fieldTestBlocks(t, a, bodies, 2, 3, 4)
	release := holdTimelineWriter(t, a)
	first := fieldSelect(t, a, locatorInputs, 2, 4, false)
	second := fieldSelect(t, a, locatorOutputs, 3, 4, false)
	fieldPost(t, handler, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{first, second}}, 200)
	old := a.fieldRun.snapshot()
	changed := first
	changed.AllowPeers, changed.Follow = true, true
	wrongHash := fieldSelect(t, a, locatorTransactions, 1, 4, false)
	wrongHash.ToHash = wrongHash.FromHash
	for _, q := range []fieldRunRequest{
		{Action: "start", Previous: old.ID, Tracks: []fieldRunTrack{changed}},
		{Action: "start", Previous: old.ID, Tracks: []fieldRunTrack{wrongHash}},
		{Action: "pause", Previous: old.ID, Tracks: []fieldRunTrack{changed}},
		{Action: "remove", Previous: old.ID, Track: locatorTransactions},
		{Action: "cancel", Previous: "stale"},
	} {
		fieldPost(t, handler, q, 409)
		got := a.fieldRun.snapshot()
		if got.ID != old.ID || len(got.Tracks) != 2 || got.Tracks[0].AllowPeers || got.Tracks[0].Follow {
			t.Fatal("failed review changed an admitted request", got)
		}
	}
	fieldPost(t, handler, fieldRunRequest{Action: "remove", Track: first.ID, Previous: old.ID}, 200)
	fieldPost(t, handler, fieldRunRequest{Action: "cancel", Previous: old.ID}, 409)
	release()
	done := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	if len(done.Tracks) != 1 || done.Tracks[0].ID != second.ID || done.Tracks[0].Through != second.To {
		t.Fatal("removing one locator disrupted its sibling", done)
	}
	timelineLocatorRanges(t, a, first.ID)
	timelineLocatorRanges(t, a, second.ID, bitcoinSpan{3, 4})
}
