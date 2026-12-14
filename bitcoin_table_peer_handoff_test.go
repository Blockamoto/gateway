package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func tablePeerRoutes(a *app) (*tableSegments, *http.ServeMux) {
	s := newTableSegments(a)
	h := http.NewServeMux()
	h.HandleFunc(tableSegmentsRoute, s.handle)
	h.HandleFunc(tableLiveRoute, s.handle)
	return s, h
}

func TestTablePeersSameBlockDifferentFields(t *testing.T) {
	a, peer, blocks, headers := tablePeerFixture(t)
	s, h := tablePeerRoutes(a)
	start := createSegment(t, h, 1, 1, []string{"header", "transactions", "outputs", "value_sats"})
	done := tablePeerReplies(peer, blocks[1])
	finite := segmentCall(t, h, tableAllowPeers(start.step("advance")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if finite.State != "ready" || s.peerBodies == nil {
		t.Fatal("first field not published", finite)
	}
	// Make a second download impossible without changing the app settings.
	for _, session := range a.network.listSessions() {
		session.close("test peer disconnected")
	}
	request := liveAppendBody(headers, 1, 1, []string{"header", "transactions", "outputs", "script_pubkey"}, "")
	liveCall(t, h, request, 409)
	liveCall(t, h, strings.Replace(tableAllowPeers(request), "true", "false", 1), 409)
	liveCall(t, h, strings.Replace(tableAllowPeers(request), "\"previous\":\"\"", "\"previous\":\""+finite.Revision+"\"", 1), 409)
	if len(liveList(t, h).Sources) != 0 {
		t.Fatal("an unapproved or stale request reused temporary bytes")
	}
	live := liveCall(t, h, tableAllowPeers(request), 200)
	if live.State != "ready" || live.Through != 1 {
		t.Fatal("verified body could not serve another field", live)
	}
	page := scanRequest(t, h, live, "&scope=scan&height=1&parts=outputs", 200)
	if script, ok := page.Parts["outputs"][0]["script_pubkey"].(string); !ok || !strings.HasPrefix(script, "4104") {
		t.Fatal(page)
	}
	tablePeerNoRaw(t, a, 1)
	if a.bSourceStatus()["download_requests"] != uint64(1) {
		t.Fatal("duplicate download for the same selected block")
	}

	// A new service and changed source settings cannot use the handoff.
	third := tableAllowPeers(liveAppendBody(headers, 1, 1, []string{"header", "transactions", "inputs"}, ""))
	_, fresh := tablePeerRoutes(a)
	liveCall(t, fresh, third, 409)
	a.settingsMu.Lock()
	a.settings.PrivacyMode = !a.settings.PrivacyMode
	a.settingsMu.Unlock()
	liveCall(t, h, third, 409)
}

func TestTablePeersHandoffGuards(t *testing.T) {
	a := independentTestApp(t)
	raw, _ := installBlockOneHeader063(t, a)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	target, err := a.localBlockTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	owner := tablePeersOwner(pin)
	r := &tablePeerHandoff{owner: owner}
	p := &tablePeerBudget{owner: owner, source: r, blocks: 1, pending: []tablePeerPayload{{target.HashRaw, 1, raw, time.Now().Add(tablePeerLifetime)}}}
	status := tableSegmentStatus{State: "ready", Through: 1, VerifiedThrough: 1}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.published(ctx, pin, status)
	ctx = context.Background()
	p.published(ctx, pin, tableSegmentStatus{State: "stale", Through: 1, VerifiedThrough: 1})
	p.published(ctx, pin, tableSegmentStatus{State: "ready", Through: 0, VerifiedThrough: 0})
	if r.lookup(owner, target) != nil {
		t.Fatal("cancelled, stale or incomplete data entered the handoff")
	}
	p.published(ctx, pin, status)
	if r.lookup(owner, target) == nil {
		t.Fatal("expected approved bytes")
	}
	wrong := target
	wrong.HashRaw[0] ^= 1
	if r.lookup(owner, wrong) != nil {
		t.Fatal("reused another hash")
	}
	wrong = target
	wrong.Height++
	if r.lookup(owner, wrong) != nil {
		t.Fatal("reused another height")
	}
	replaced := owner
	replaced.folder, err = os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r.lookup(replaced, target) != nil {
		t.Fatal("reused bytes from a replaced folder")
	}

	// Expiry runs independently of the request slot and releases data even
	// without another request. Run readers concurrently with that cleanup.
	soon := &tablePeerHandoff{owner: owner}
	p.source = soon
	p.pending[0].until = time.Now().Add(100 * time.Millisecond)
	p.published(ctx, pin, status)
	if soon.lookup(owner, target) == nil {
		t.Fatal("temporary bytes not staged")
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_ = soon.lookup(owner, target)
			}
		}
	}()
	defer func() { close(stop); <-done }()
	eventually051(t, func() bool {
		soon.mu.Lock()
		defer soon.mu.Unlock()
		return soon.timer == nil && soon.recent[0].raw == nil
	})
	if soon.lookup(owner, target) != nil {
		t.Fatal("expired handoff served bytes")
	}
}

func TestTablePeersTimeoutBudget(t *testing.T) {
	a, peer, _, _ := tablePeerFixture(t)
	s, _ := tablePeerRoutes(a)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	fields, err := parseBitcoinFields([]string{"header", "transactions"})
	if err != nil {
		t.Fatal(err)
	}
	base := tableSegmentHead{Plan: tableSegmentPlan{Fields: fields, To: 512}, Through: 0}
	for i, want := range []int{30, 30, 20, 15, 15} {
		p := s.peerBudget(pin, base, i+1, true)
		if p.wait != time.Duration(want)*time.Second || p.wait*time.Duration(min(i+1, 4)) > 60*time.Second {
			t.Fatal("peer read exceeded request time budget", i, p.wait)
		}
	}
	target, err := a.localBlockTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	p := s.peerBudget(pin, base, 1, true)
	p.wait = 150 * time.Millisecond
	go func() { _, _ = readMessage(peer) }()
	_, err = p.open(context.Background(), a, target)
	if !errors.Is(err, errTableMissing) || !strings.Contains(p.issue, "Review and start again") || len(p.pending) != 0 {
		t.Fatal("slow peer did not stop with a retryable gap", p.issue, err)
	}
}

func TestTableLiveLateWatchNotification(t *testing.T) {
	for _, damage := range []bool{false, true} {
		a, headers := tableBodyFixture(t, 0)
		s, h := tablePeerRoutes(a)
		status := liveCall(t, h, liveAppendBody(headers, 0, 0, []string{"header"}, ""), 200)
		pin, err := a.pinTableStoreLocked()
		if err != nil {
			t.Fatal(err)
		}
		pin.live = true
		head, err := pin.readHead(status.ID)
		if err != nil {
			t.Fatal(err)
		}
		original := s.checks[status.ID].seal
		if original.data == nil || original.headers == nil {
			t.Skip("file notifications unavailable")
		}
		one, two := original, original
		one.headers, two.headers = &segmentWatch{}, &segmentWatch{}
		n := 0
		probe := func(tableStorePin) segmentSeal {
			n++
			if n == 1 {
				return one
			}
			if n == 2 && damage {
				rewriteSegmentSameTime(t, pin.segmentBlobPath(head.Tail[0].Hash), 30)
			}
			return two
		}
		err = s.confirmWithProbe(context.Background(), pin, &head, probe)
		if damage && err == nil || !damage && (err != nil || n != 3) {
			t.Fatal("late notification changed trust", damage, n, err)
		}
	}
}
