package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

func rawWindowPeer(t *testing.T, a *app) net.Conn {
	t.Helper()
	local, remote := net.Pipe()
	s := sessionRepairManaged(t, a, local, "127.0.0.1:60519")
	t.Cleanup(func() { remote.Close() })
	a.network.mu.Lock()
	s.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	if err := remote.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return remote
}

func rawWindowReceipt(t *testing.T, a *app, height int64, expected []byte) {
	t.Helper()
	target, err := a.blockHashTarget(height)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := rawSegmentReceiptAt(context.Background(), a.dataDir, target)
	if err != nil {
		t.Fatal(err)
	}
	if expected == nil {
		if receipt != nil {
			t.Fatalf("unexpected saved block %d", height)
		}
		return
	}
	if receipt == nil {
		t.Fatalf("missing receipt %d", height)
	}
	actual, _, err := readRawSegment(a.dataDir, target, receipt)
	if err != nil || !bytes.Equal(actual, expected) {
		t.Fatalf("saved block %d differs: %v", height, err)
	}
}

func TestTableRawWindowParallelOrdered(t *testing.T) {
	a, first, bodies, _ := tablePeerFixture(t)
	second := rawWindowPeer(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	type request struct {
		peer net.Conn
		msg  message
	}
	requests := make(chan request, 16)
	for _, peer := range []net.Conn{first, second} {
		go func(p net.Conn) {
			for {
				m, err := readMessage(p)
				if err != nil {
					return
				}
				select {
				case requests <- request{p, m}:
				case <-ctx.Done():
					return
				}
			}
		}(peer)
	}
	saved := make(chan int64, 7)
	done := make(chan error, 1)
	go func() {
		done <- a.retainRawWindow(ctx, 1, 5, ctx.Err, func(h int64, hash string) error {
			if h < 1 || h > 5 {
				return fmt.Errorf("out-of-range save %d", h)
			}
			want := hash256(bodies[h][:80])
			if hash != reverseHex(want[:]) {
				return fmt.Errorf("wrong hash at %d", h)
			}
			saved <- h
			return nil
		})
	}()
	// Neither peer sends a single byte until every missing height is on the wire.
	pending := map[int]net.Conn{}
	used := map[net.Conn]bool{}
	for len(pending) < 5 {
		select {
		case r := <-requests:
			height := -1
			for i, b := range bodies {
				if bytes.Equal(sessionRepairBlockRequest(b), r.msg.payload) {
					height = i
					break
				}
			}
			if r.msg.command != "getdata" || height < 1 || height > 5 || pending[height] != nil {
				t.Fatalf("unexpected or duplicate request %s height %d", r.msg.command, height)
			}
			pending[height] = r.peer
			used[r.peer] = true
		case err := <-done:
			t.Fatalf("window ended before replies: %v", err)
		case <-ctx.Done():
			t.Fatalf("only %d concurrent requests", len(pending))
		}
	}
	if len(used) != 2 {
		t.Fatal("window did not distribute requests across peers")
	}
	for h := 5; h >= 1; h-- {
		if err := writeMessage(pending[h], "block", bodies[h]); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if len(saved) != 5 || len(requests) != 0 {
		t.Fatalf("saved %d, extra requests %d", len(saved), len(requests))
	}
	for h := int64(1); h <= 5; h++ {
		if got := <-saved; got != h {
			t.Fatalf("saved %d before %d", got, h)
		}
		rawWindowReceipt(t, a, h, bodies[h])
	}
	rawWindowReceipt(t, a, 0, nil)
	rawWindowReceipt(t, a, 6, nil)
}

func TestTableRawWindowInterrupted(t *testing.T) {
	for _, reason := range []string{"cancel", "disconnect"} {
		t.Run(reason, func(t *testing.T) {
			a, peer, bodies, _ := tablePeerFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- a.retainRawWindow(ctx, 1, 1, ctx.Err, func(int64, string) error { return errors.New("saved without a reply") })
			}()
			m, err := readMessage(peer)
			if err != nil || m.command != "getdata" || !bytes.Equal(m.payload, sessionRepairBlockRequest(bodies[1])) {
				t.Fatalf("expected first body request: %v %s", err, m.command)
			}
			if reason == "cancel" {
				cancel()
			} else {
				peer.Close()
			}
			select {
			case err = <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("worker did not release interrupted request")
			}
			rawWindowReceipt(t, a, 1, nil)
			if reason == "cancel" {
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
				return
			}
			var unavailable blockUnavailableError
			if !errors.As(err, &unavailable) && !errors.Is(err, errRawWaitingPeers) {
				t.Fatalf("unexpected failure: %v", err)
			}
			reply := tablePeerReplies(rawWindowPeer(t, a), bodies[1])
			var heights []int64
			err = a.retainRawWindow(ctx, 1, 1, ctx.Err, func(h int64, _ string) error { heights = append(heights, h); return nil })
			if err != nil {
				t.Fatal(err)
			}
			if err = <-reply; err != nil {
				t.Fatal(err)
			}
			if len(heights) != 1 || heights[0] != 1 {
				t.Fatal(heights)
			}
			rawWindowReceipt(t, a, 1, bodies[1])
		})
	}
}
