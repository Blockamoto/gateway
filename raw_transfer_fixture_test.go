package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Opt-in exercise of the actual downloader, selected header checks, ordered
// raw window and reopened archive. No sockets or remote providers.
func TestPerfRawTransferFixture(t *testing.T) {
	path := os.Getenv("GATEWAY_QA_HEADER_FILE")
	if path == "" {
		t.Skip("requires QA checked headers containing 792435..792438")
	}
	prefix, err := os.ReadFile(path)
	const first, last int64 = 792435, 792438
	if err != nil || len(prefix) < int((last+1)*80) {
		t.Fatal(err)
	}
	prefix = prefix[:(last+1)*80]
	bodies := map[string][]byte{}
	for h := first; h <= last; h++ {
		name := "genesis-block.raw"
		if h != first {
			name = fmt.Sprintf("inventory-live/%d-*.raw", h)
		}
		files, _ := filepath.Glob(filepath.Join("docs", "bitmap-evidence", name))
		if len(files) != 1 {
			t.Fatal(name)
		}
		body, e := os.ReadFile(files[0])
		if e != nil || !bytes.Equal(body[:80], prefix[80*h:80*h+80]) {
			t.Fatal("header", h, e)
		}
		hash := hash256(body[:80])
		bodies[string(hash[:])] = body
	}
	a := independentTestApp(t)
	a.settingsMu.Lock()
	a.settings.Onboarded = true
	a.settingsMu.Unlock()
	if e := os.WriteFile(a.headersPath, prefix, 0600); e != nil {
		t.Fatal(e)
	}
	a.primeHeaderStatus()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	type request struct {
		c   net.Conn
		key string
	}
	asks := make(chan request, 8)
	for i := 0; i < 4; i++ {
		local, remote := net.Pipe()
		t.Cleanup(func() { remote.Close() })
		remote.SetDeadline(time.Now().Add(28 * time.Second))
		peer := sessionRepairManaged(t, a, local, fmt.Sprintf("127.0.0.1:%d", 60010+i))
		a.network.mu.Lock()
		peer.peer.services = nodeNetworkService | nodeWitnessService
		a.network.mu.Unlock()
		go func() {
			for {
				msg, e := readMessage(remote)
				if e != nil {
					return
				}
				if msg.command != "getdata" || len(msg.payload) != 37 {
					asks <- request{}
					return
				}
				asks <- request{remote, string(msg.payload[5:])}
			}
		}()
	}
	saved := make(chan int64, 8)
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		done <- a.retainRawWindow(ctx, first, last, ctx.Err, func(h int64, hash string) error { saved <- h; return nil })
	}()
	requests := map[string]net.Conn{}
	used := map[net.Conn]bool{}
	for len(requests) < 4 {
		select {
		case req := <-asks:
			if bodies[req.key] == nil || requests[req.key] != nil {
				t.Fatal("unrequested or duplicate request")
			}
			requests[req.key] = req.c
			used[req.c] = true
		case e := <-done:
			t.Fatal("ended before all requests", e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if len(used) != 4 {
		t.Fatal("available sessions not used", len(used))
	}
	for h := last; h >= first; h-- {
		key := hash256(prefix[80*h : 80*h+80])
		if e := writeMessage(requests[string(key[:])], "block", bodies[string(key[:])]); e != nil {
			t.Fatal(e)
		}
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	elapsed := time.Since(start)
	if len(asks) != 0 || len(saved) != 4 {
		t.Fatal("extra or missing")
	}
	for h := first; h <= last; h++ {
		if <-saved != h {
			t.Fatal("not committed in order")
		}
		key := hash256(prefix[80*h : 80*h+80])
		rawWindowReceipt(t, a, h, bodies[string(key[:])])
	}
	t.Logf("four mainnet blocks from four isolated pipe peers in reverse order, ordered save: %v; all reopened intact", elapsed)
}
