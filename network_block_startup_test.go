package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A legitimate first archival connection is no guarantee that it will
// serve this block. The managed pool adds at most one address per second.
// A request during that gap must be able to use the next connection.
func TestTablePeersStartupFallback(t *testing.T) {
	for _, action := range []string{"notfound", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			a, remote, blocks, _ := tablePeerFixture(t)
			n := a.network
			n.add(ordinaryFixture051(t, blocks[1], ""), "manual_bitcoin", 0)
			n.mu.Lock()
			n.nextDial = time.Now().Add(2 * time.Second)
			n.mu.Unlock()
			n.start()
			first := make(chan error, 1)
			go func() {
				req, err := readMessage(remote)
				if err == nil && (req.command != "getdata" || !bytes.Equal(req.payload, sessionRepairBlockRequest(blocks[1]))) {
					err = fmt.Errorf("unexpected peer request %s", req.command)
				}
				if err == nil {
					if action == "disconnect" {
						err = remote.Close()
					} else {
						err = writeMessage(remote, "notfound", req.payload)
					}
				}
				first <- err
			}()
			testTablePeerBlockOne(t, a)
			if err := <-first; err != nil {
				t.Fatal(err)
			}
			if got := a.bSourceStatus()["download_requests"]; got != uint64(2) {
				t.Fatal("expected one declined attempt and one delivery", got)
			}
		})
	}
}

func TestBlockStartupWaitHonoursCancellation(t *testing.T) {
	a := independentTestApp(t)
	raw, _ := installBlockOneHeader063(t, a)
	target, err := a.localBlockTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	n := a.network
	n.add(ordinaryFixture051(t, raw, ""), "manual_bitcoin", 0)
	n.mu.Lock()
	n.nextDial = time.Now().Add(2 * time.Second)
	n.mu.Unlock()
	n.start()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, _, err := n.fetchTargetBlockContext(ctx, target); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected cancellation during first connection, got %v", err)
	}
	d := n.blockDownloader()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.jobs) != 0 || d.reserved != 0 || d.requests != 0 {
		t.Fatal("cancelled startup job remained queued")
	}
}

func TestHeaderRotationKeepsCurrentBlock(t *testing.T) {
	a, s, _ := sessionRepairRaw(t)
	n := a.network
	n.mu.Lock()
	s.headerUnavailable = true
	s.blockWork.active = 1
	n.mu.Unlock()
	n.maintain()
	requireSessionOpen(t, s)
	n.finishBlockSession(s, 0, false, false)
	n.maintain()
	select {
	case <-s.done:
	default:
		t.Fatal("idle connection was not retired")
	}
}

func TestCoreBlockPendingPeerWindowBound(t *testing.T) {
	for _, action := range []string{"timeout", "offline", "mount"} {
		t.Run(action, func(t *testing.T) { testPendingPeerWindow(t, action) })
	}
}

func testPendingPeerWindow(t *testing.T, action string) {
	t.Helper()
	a := independentTestApp(t)
	a.settings.Onboarded = true
	n := a.network
	start := time.Now()
	var elapsed atomic.Int64
	n.clock = func() time.Time { return start.Add(time.Duration(elapsed.Load())) }
	// A pending handshake is a reason to wait, never authority to serve
	// a block. Leave it in flight while advancing the manager clock.
	const pending = "127.0.0.1:60510"
	n.dialing[pending] = networkPeerView{Address: pending, State: "connecting"}
	n.start()
	target, _ := coreDownloadFixture(1)
	if n.hasUntriedBlockProvider(nil, target) {
		t.Fatal("pending handshake counted as an eligible block provider")
	}
	d := n.blockDownloader()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, _, err := n.fetchTargetBlockContext(ctx, target)
		result <- err
	}()
	coreDownloadWait(t, func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		j := d.jobs[target.HashRaw]
		return j != nil && j.waiters == 1 && !j.running && !j.finished
	})
	want := "WAITING_FOR_PEERS:"
	switch action {
	case "timeout":
		elapsed.Store(int64(blockConnectionWait))
	case "offline":
		a.settingsMu.Lock()
		a.settings.NetworkDisabled = true
		a.settingsMu.Unlock()
	case "mount":
		a.settingsMu.Lock()
		a.settings.CoreMountDisabled = false
		a.settingsMu.Unlock()
		want = "the selected block source changed"
	}
	d.signal()
	if err := <-result; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("startup window did not stop on %s: %v", action, err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.jobs) != 0 || d.reserved != 0 || d.requests != 0 {
		t.Fatal("a pending peer consumed a request or a block reservation")
	}
}

func TestCoreBlockReplyFollowedByEOF(t *testing.T) {
	a, s, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	s.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	target, body := coreDownloadFixture(1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		req, err := readMessage(remote)
		if err == nil && (req.command != "getdata" || !bytes.Equal(req.payload, sessionRepairBlockRequest(body))) {
			err = fmt.Errorf("unexpected peer request %s", req.command)
		}
		if err == nil {
			err = writeMessage(remote, "block", body)
		}
		remote.Close()
		done <- err
	}()
	// Force both the correlated reply and peer closure to be observable
	// before the request goroutine chooses which event to consume.
	m, err := s.requestBlock(ctx, target, func(time.Time) {
		select {
		case <-s.done:
		case <-ctx.Done():
		}
	})
	if wireErr := <-done; wireErr != nil {
		t.Fatal(wireErr)
	}
	if err != nil || m.command != "block" || !bytes.Equal(m.payload, body) {
		t.Fatal("a complete block reply was lost at disconnect", err)
	}
}
