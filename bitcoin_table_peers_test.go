package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tableAllowPeers(body string) string {
	return strings.TrimSuffix(body, "}") + `,"allow_peers":true}`
}

// The independent test app has a temporary root, no Core or mount and no
// bootstrap. Install only the selected headers. The other side of the pipe
// must observe the exact hashes and nothing outside the approved interval.
func tablePeerFixture(t *testing.T) (*app, net.Conn, [][]byte, []byte) {
	t.Helper()
	a, s, peer := sessionRepairRaw(t)
	a.settingsMu.Lock()
	a.settings.Onboarded, a.settings.CoreDisabled, a.settings.CoreMountDisabled = true, true, true
	a.settingsMu.Unlock()
	a.network.mu.Lock()
	s.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	raw, err := os.ReadFile("testdata/table-0-170.bin")
	if err != nil {
		t.Fatal(err)
	}
	var bodies [][]byte
	var headers []byte
	for i := 0; i <= 6; i++ {
		if len(raw) < 8 || binary.LittleEndian.Uint32(raw) != 0xd9b4bef9 {
			t.Fatal("invalid test block frame")
		}
		n := int(binary.LittleEndian.Uint32(raw[4:]))
		if n < 81 || n > len(raw)-8 {
			t.Fatal("invalid test block size")
		}
		bodies = append(bodies, raw[8:8+n])
		headers = append(headers, raw[8:88]...)
		raw = raw[8+n:]
	}
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	a.primeHeaderStatus()
	if err := peer.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return a, peer, bodies, headers
}

func tablePeerReplies(peer net.Conn, blocks ...[]byte) <-chan error {
	done := make(chan error, 1)
	go func() {
		for _, raw := range blocks {
			m, err := readMessage(peer)
			if err == nil && (m.command != "getdata" || !bytes.Equal(m.payload, sessionRepairBlockRequest(raw))) {
				err = fmt.Errorf("unexpected peer request %s %x", m.command, m.payload)
			}
			if err == nil {
				err = writeMessage(peer, "block", raw)
			}
			if err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	return done
}

func tablePeerNoRaw(t *testing.T, a *app, height int64) {
	t.Helper()
	target, err := a.localBlockTarget(height)
	if err != nil {
		t.Fatal(err)
	}
	if _, where, err := a.bRetainedBlock(context.Background(), target); err != nil || where != "" {
		t.Fatal("published peer body", where, err)
	}
	if body := a.tableBlockCache.lookup(target); body.view.Hash != "" {
		t.Fatal("Table peer read populated the explorer cache")
	}
	if _, err := os.Stat(rawSegmentDir(a.dataDir)); !os.IsNotExist(err) {
		t.Fatal("Table peer read created Raw storage", err)
	}
}

func TestTablePeersExplicitOnlyAndBounded(t *testing.T) {
	a, peer, blocks, headers := tablePeerFixture(t)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	start := createSegment(t, h, 1, 5, fields)
	if got := segmentCall(t, h, start.step("advance"), 200); got.State != "blocked" || got.Revision != start.Revision {
		t.Fatal(got)
	}
	falseBody := strings.Replace(tableAllowPeers(start.step("advance")), "true", "false", 1)
	if got := segmentCall(t, h, falseBody, 200); got.State != "blocked" || got.Revision != start.Revision {
		t.Fatal(got)
	}
	liveCall(t, h, liveAppendBody(headers, 1, 5, fields, ""), 409)
	liveList(t, h)
	for _, bad := range []string{
		tableAllowPeers(`{"action":"create","from":1,"to":1,"fields":["header"]}`),
		tableAllowPeers(start.step("resume")),
		strings.Replace(tableAllowPeers(start.step("advance")), "true", "null", 1),
		strings.Replace(tableAllowPeers(start.step("advance")), "true", `"true"`, 1),
		tableAllowPeers(tableAllowPeers(start.step("advance"))),
	} {
		segmentCall(t, h, bad, 400)
	}
	liveCall(t, h, tableAllowPeers(start.step("resume")), 400)
	headersOnly := createSegment(t, h, 1, 5, []string{"header"})
	headersOnly = segmentCall(t, h, tableAllowPeers(headersOnly.step("advance")), 200)
	scanRequest(t, h, headersOnly, "&scope=scan&height=3", 200)
	a.network.mu.Lock()
	downloader := a.network.blockDownloads
	a.network.mu.Unlock()
	if downloader != nil {
		t.Fatal("passive or local-only request started peer work")
	}

	done := tablePeerReplies(peer, blocks[1:5]...)
	first := segmentCall(t, h, tableAllowPeers(start.step("advance")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if first.State != "active" || first.Through != 4 || first.Checked != 1 || first.Next != 5 {
		t.Fatal("wrong peer budget frontier", first)
	}
	segmentCall(t, h, tableAllowPeers(start.step("advance")), 409)
	if got := segmentCall(t, h, first.step("advance"), 200); got.State != "blocked" || got.Revision != first.Revision {
		t.Fatal("consent persisted", got)
	}
	done = tablePeerReplies(peer, blocks[5])
	last := segmentCall(t, h, tableAllowPeers(first.step("advance")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if last.State != "ready" || last.Through != 5 || last.Segments != 2 {
		t.Fatal("wrong final frontier", last)
	}
	for i := int64(1); i <= 5; i++ {
		tablePeerNoRaw(t, a, i)
	}
	if page := scanRequest(t, h, last, "&scope=scan&height=1&parts=outputs", 200); page.Parts["outputs"][0]["value_sats"] != float64(5000000000) {
		t.Fatal("missing verified output", page)
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(last.ID)
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := head.openChunk(context.Background(), pin, 0)
	if err != nil || saved.meta.Fields.has("block") || len(saved.blobs) != 0 {
		t.Fatal("saved more than the selected vectors", err)
	}
	h = indexInterfaceHandler(a)
	for i := 0; i < last.Segments; i++ {
		last = segmentCall(t, h, last.step("resume"), 200)
	}
	if last.State != "ready" || a.bSourceStatus()["download_requests"] != uint64(5) {
		t.Fatal("recheck fetched a block", last)
	}
}

func TestTablePeersLiveGapAndSelection(t *testing.T) {
	a, peer, blocks, headers := tablePeerFixture(t)
	h := indexInterfaceHandler(a)
	installTableBody(t, a, blocks[1])
	fields := []string{"header", "transactions"}
	bad := bytes.Clone(blocks[3])
	bad[len(bad)-1] ^= 0x80
	done := tablePeerReplies(peer, blocks[2], bad)
	head := liveCall(t, h, tableAllowPeers(liveAppendBody(headers, 1, 4, fields, "")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !head.Blocked || head.State != "ready" || head.Through != 2 || head.Next != 3 || !strings.HasPrefix(head.Message, "Missing local block 3.") {
		t.Fatal("bad peer body advanced coverage", head)
	}
	tablePeerNoRaw(t, a, 2)
	tablePeerNoRaw(t, a, 3)
	scanRequest(t, h, head, "&scope=scan&height=2", 200)
	scanRequest(t, h, head, "&scope=scan&height=3", 400)
	w := indexInterfaceCall(h, "POST", tableLiveRoute, tableAllowPeers(liveAppendBody(headers, 1, 4, fields, head.Revision)))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Missing local block 3.") {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].Revision != head.Revision {
		t.Fatal("peer unavailable changed saved coverage", got)
	}
}

func TestTablePeersCancelOrReorg(t *testing.T) {
	for _, test := range []string{"cancel", "reorg", "settings"} {
		t.Run(test, func(t *testing.T) {
			a, peer, blocks, headers := tablePeerFixture(t)
			s, h := tablePeerRoutes(a)
			body := tableAllowPeers(liveAppendBody(headers, 1, 1, []string{"header", "transactions"}, ""))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9090"+tableLiveRoute, strings.NewReader(body)).WithContext(ctx)
			r.RemoteAddr = "127.0.0.1:50000"
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "http://127.0.0.1:9090")
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { h.ServeHTTP(w, r); close(done) }()
			m, err := readMessage(peer)
			if err != nil || m.command != "getdata" || !bytes.Equal(m.payload, sessionRepairBlockRequest(blocks[1])) {
				t.Fatal("missing selected request", err)
			}
			if test == "cancel" {
				cancel()
			} else {
				if test == "settings" {
					a.settingsMu.Lock()
					a.settings.PrivacyMode = !a.settings.PrivacyMode
					a.settingsMu.Unlock()
				} else {
					a.headerChainMu.Lock()
					err = os.WriteFile(a.headersPath, headers[:80], 0600)
					a.headerChainMu.Unlock()
				}
				if err != nil {
					t.Fatal(err)
				}
				if err := writeMessage(peer, "block", blocks[1]); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("peer cancellation did not unwind")
			}
			if w.Code == 200 || len(liveList(t, h).Sources) != 0 {
				t.Fatal("cancelled or stale source saved coverage", w.Code)
			}
			if s.peerBodies != nil {
				s.peerBodies.mu.Lock()
				empty := s.peerBodies.recent[0].raw == nil
				s.peerBodies.mu.Unlock()
				if !empty {
					t.Fatal("unpublished data entered temporary handoff")
				}
			}
			if _, err := os.Stat(filepath.Join(a.dataDir, timelineNamespace, tableFieldDirectory, "live")); !os.IsNotExist(err) {
				t.Fatal("cancelled peer call wrote files", err)
			}
		})
	}
}

func TestTablePeersDisabledOrUnavailable(t *testing.T) {
	a := independentTestApp(t)
	installBlockOneHeader063(t, a)
	h := indexInterfaceHandler(a)
	head := createSegment(t, h, 1, 1, []string{"header", "transactions"})
	for _, disabled := range []bool{false, true} {
		a.settingsMu.Lock()
		a.settings.NetworkDisabled = disabled
		a.settingsMu.Unlock()
		got := segmentCall(t, h, tableAllowPeers(head.step("advance")), 200)
		if got.State != "blocked" || got.Revision != head.Revision || got.Through != 0 || !strings.HasPrefix(got.Message, "Missing local block 1.") || a.network.enabled() == disabled {
			t.Fatal("unavailable peer or preference bypassed", got)
		}
	}
}

func TestTablePeersRejectDisconnectedHeader(t *testing.T) {
	a, _, _, headers := tablePeerFixture(t)
	// A locally stored hash alone does not authorize an arbitrary getdata.
	headers[84] ^= 1
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	request := liveAppendBody(headers, 1, 1, []string{"header", "transactions"}, "")
	liveCall(t, h, tableAllowPeers(request), 409)
	a.network.mu.Lock()
	downloader := a.network.blockDownloads
	a.network.mu.Unlock()
	if downloader != nil || len(liveList(t, h).Sources) != 0 {
		t.Fatal("disconnected local header led to a peer request or saved result")
	}
	budget := tablePeerBudget{bytes: tablePeerMaxBytes - coreBlockMessageBytes + 1}
	if !budget.full() {
		t.Fatal("peer budget left no room for a full-size response")
	}
}

// Exercise protocol negotiation and the normal managed downloader over TCP,
// even on offline builds. The production opt-in also uses a throwaway profile
// with no retained bodies, Core, mounts or previous peer configuration.
func TestTablePeersManagedTCP(t *testing.T) {
	a := independentTestApp(t)
	raw, _ := installBlockOneHeader063(t, a)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	a.network.add(ordinaryFixture051(t, raw, ""), "manual_bitcoin", 0)
	a.network.start()
	eventually051(t, func() bool { return len(a.network.listSessions()) == 1 })
	testTablePeerBlockOne(t, a)
}

func TestTablePeersProductionOptIn(t *testing.T) {
	if os.Getenv("GATEWAY_TABLE_TEST_PEERS") != "1" {
		t.Skip("set GATEWAY_TABLE_TEST_PEERS=1 to request public mainnet block one from Bitcoin peers")
	}
	a := independentTestApp(t)
	installBlockOneHeader063(t, a)
	a.network.noBootstrap = false
	a.network.allowPrivate = false
	a.network.start()
	target, err := a.localBlockTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(45 * time.Second)
	for !a.network.hasUntriedBlockProvider(nil, target) {
		if time.Now().After(deadline) {
			t.Fatal("no connected archival Bitcoin peers within 45 seconds")
		}
		time.Sleep(250 * time.Millisecond)
	}
	testTablePeerBlockOne(t, a)
}

func testTablePeerBlockOne(t *testing.T, a *app) {
	t.Helper()
	a.settingsMu.Lock()
	a.settings.Onboarded, a.settings.CoreDisabled, a.settings.CoreMountDisabled = true, true, true
	a.settingsMu.Unlock()
	h := indexInterfaceHandler(a)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	request := liveAppendBody(headers, 1, 1, []string{"header", "transactions", "outputs", "value_sats"}, "")
	liveCall(t, h, request, 409)
	head := liveCall(t, h, tableAllowPeers(request), 200)
	if head.State != "ready" || head.Through != 1 || head.Blocked {
		t.Fatal("selected block not verified", head)
	}
	if page := scanRequest(t, h, head, "&scope=scan&height=1&parts=outputs", 200); page.Parts["outputs"][0]["value_sats"] != float64(5000000000) {
		t.Fatal("unexpected block one output", page)
	}
	tablePeerNoRaw(t, a, 1)
	status := a.bSourceStatus()
	if status["download_responses"] != uint64(1) || status["download_bytes"] != uint64(len(mainnetBlockOne(t))) {
		t.Fatal("expected one selected peer response", status)
	}
}
