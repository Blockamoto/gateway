package main

import (
	"bytes"
	"context"
	"fmt"
	"net"

	"strings"
	"testing"
	"time"
)

const testShareID = "0123456789abcdef0123456789abcdef"
const testShareRoute = "/api/v1/table/raw-track/release"

func sharedStep(body string, from, to int) string {
	return fmt.Sprintf(`{"share_id":%q,"share_from":%d,"share_to":%d,%s`, testShareID, from, to, tableAllowPeers(body)[1:])
}

// Answer by requested hash, independent of the order in which the downloader
// schedules this advance. Reject repeats and requests outside the advance.
func sharedReplies(peer net.Conn, blocks ...[]byte) <-chan error {
	done := make(chan error, 1)
	go func() {
		remaining := map[string][]byte{}
		for _, b := range blocks {
			remaining[string(sessionRepairBlockRequest(b))] = b
		}
		for len(remaining) > 0 {
			m, err := readMessage(peer)
			if err != nil {
				done <- err
				return
			}
			key := string(m.payload)
			body := remaining[key]
			if m.command != "getdata" || body == nil {
				done <- fmt.Errorf("unexpected %s %x", m.command, m.payload)
				return
			}
			delete(remaining, key)
			if err := writeMessage(peer, "block", body); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	return done
}

func TestTableSharedPublishedRanges(t *testing.T) {
	a, peer, blocks, headers := tablePeerFixture(t)
	s, h := tablePeerRoutes(a)
	h.HandleFunc(testShareRoute, s.releaseShared)
	run := createSegment(t, h, 1, 5, []string{"header", "transactions", "outputs", "value_sats"})
	for _, key := range []string{"share_id", "share_from", "share_to"} {
		bad := strings.Replace(sharedStep(run.step("advance"), 1, 5), key, "unknown", 1)
		segmentCall(t, h, bad, 400)
	}
	request := sharedStep(run.step("advance"), 1, 5)
	for _, bad := range []string{
		strings.Replace(request, "true", "false", 1), strings.Replace(request, testShareID, strings.ToUpper(testShareID), 1),
		sharedStep(run.step("advance"), 1, 17), sharedStep(run.step("advance"), 2, 5),
		sharedStep(run.step("advance"), 2, 1), sharedStep(run.step("resume"), 1, 5),
	} {
		segmentCall(t, h, bad, 400)
	}
	done := sharedReplies(peer, blocks[1:5]...)
	first := segmentCall(t, h, request, 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if first.Through != 4 || first.State != "active" {
		t.Fatal(first)
	}
	segmentCall(t, h, request, 409)
	segmentCall(t, h, sharedStep(first.step("advance"), 1, 6), 400)
	done = sharedReplies(peer, blocks[5])
	last := segmentCall(t, h, sharedStep(first.step("advance"), 1, 5), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if last.Through != 5 || last.Blocked || last.Segments != 2 {
		t.Fatal(last)
	}
	liveCall(t, h, sharedStep(liveAppendBody(headers, 1, 6, []string{"header", "transactions"}, ""), 2, 5), 400)
	for _, session := range a.network.listSessions() {
		session.close("reuse must work offline")
	}
	r := s.peerBodies
	r.mu.Lock()
	n := len(r.rounds[testShareID].bodies)
	legacy := r.recent[0].raw
	r.mu.Unlock()
	if n != 5 || legacy != nil {
		t.Fatal("unexpected shared or legacy retention", n)
	}
	fields := []string{"header", "transactions", "outputs", "script_pubkey"}
	body := liveAppendBody(headers, 1, 6, fields, "")
	liveCall(t, h, body, 409)
	liveCall(t, h, tableAllowPeers(body), 409)
	liveCall(t, h, strings.Replace(sharedStep(body, 1, 5), testShareID, strings.Repeat("1", 32), 1), 409)
	live := liveCall(t, h, sharedStep(body, 1, 5), 200)
	if live.Through != 4 {
		t.Fatal(live)
	}
	live = liveCall(t, h, sharedStep(liveAppendBody(headers, 1, 6, fields, live.Revision), 1, 5), 200)
	if live.Through != 5 || live.Blocked {
		t.Fatal(live)
	}
	for i := 1; i <= 5; i++ {
		query := fmt.Sprintf("&scope=scan&height=%d&parts=outputs", i)
		values := scanRequest(t, h, last, query, 200)
		scripts := scanRequest(t, h, live, query, 200)
		if values.Parts["outputs"][0]["value_sats"] != float64(5000000000) || scripts.Parts["outputs"][0]["script_pubkey"] == nil {
			t.Fatalf("missing output at %d", i)
		}
		tablePeerNoRaw(t, a, int64(i))
	}
	if a.bSourceStatus()["download_requests"] != uint64(5) {
		t.Fatal("downloaded a shared block again", a.bSourceStatus())
	}
	release := fmt.Sprintf(`{"share_id":%q}`, testShareID)
	for _, bad := range []string{strings.ToUpper(release), strings.Replace(release, "}", `,"share_id":"x"}`, 1)} {
		if resp := indexInterfaceCall(h, "POST", testShareRoute, bad); resp.Code != 400 {
			t.Fatal(resp.Code)
		}
	}
	for i := 0; i < 2; i++ {
		resp := indexInterfaceCall(h, "POST", testShareRoute, release)
		if resp.Code != 200 || !bytes.Contains(resp.Body.Bytes(), []byte(`"released":true`)) {
			t.Fatal(resp.Code, resp.Body.String())
		}
	}
	r.mu.Lock()
	_, present := r.rounds[testShareID]
	r.mu.Unlock()
	if present {
		t.Fatal("released round still present")
	}
	next := liveAppendBody(headers, 1, 1, []string{"header", "transactions", "inputs"}, "")
	liveCall(t, h, sharedStep(next, 1, 5), 409)
}

func TestTableSharedExpiryAndSettings(t *testing.T) {
	for _, kind := range []string{"expiry", "settings"} {
		t.Run(kind, func(t *testing.T) {
			a, peer, blocks, headers := tablePeerFixture(t)
			s, h := tablePeerRoutes(a)
			run := createSegment(t, h, 1, 1, []string{"header", "transactions"})
			done := sharedReplies(peer, blocks[1])
			segmentCall(t, h, sharedStep(run.step("advance"), 1, 1), 200)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			for _, session := range a.network.listSessions() {
				session.close("no redownload")
			}
			r := s.peerBodies
			if kind == "expiry" {
				r.mu.Lock()
				r.rounds[testShareID].until = time.Now().Add(-time.Second)
				r.sharedTimer.Stop()
				r.mu.Unlock()
				r.expireShared()
			} else {
				a.settingsMu.Lock()
				a.settings.PrivacyMode = !a.settings.PrivacyMode
				a.settingsMu.Unlock()
			}
			next := liveAppendBody(headers, 1, 1, []string{"header", "transactions", "inputs"}, "")
			liveCall(t, h, sharedStep(next, 1, 1), 409)
			tablePeerNoRaw(t, a, 1)
		})
	}
}

func TestTableSharedPublicationGuards(t *testing.T) {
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
	round := &tableSharedRound{from: 1, to: 1, until: time.Now().Add(tableSharedLifetime), bodies: map[int64]tablePeerPayload{}}
	source := &tablePeerHandoff{owner: owner, rounds: map[string]*tableSharedRound{testShareID: round}}
	p := &tablePeerBudget{source: source, owner: owner, shareID: testShareID, round: round, blocks: 1, pending: []tablePeerPayload{{target.HashRaw, 1, raw, time.Now().Add(-time.Minute)}}}
	status := tableSegmentStatus{State: "active", Through: 1, VerifiedThrough: 1}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.published(ctx, pin, status)
	p.published(context.Background(), pin, tableSegmentStatus{State: "active", Through: 1, VerifiedThrough: 0})
	if p.cachedShared(target) != nil {
		t.Fatal("unpublished bytes were shared")
	}
	p.published(context.Background(), pin, status)
	p.pending = nil
	if !bytes.Equal(p.cachedShared(target), raw) {
		t.Fatal("round incorrectly used legacy expiry")
	}
	if p.spaceForCopy(tableSharedBytes-len(raw)+1) || !p.spaceForCopy(tableSharedBytes-len(raw)) {
		t.Fatal("invalid global capacity")
	}
	wrong := target
	wrong.HashRaw[0] ^= 1
	if p.cachedShared(wrong) != nil {
		t.Fatal("wrong hash reused")
	}
}
