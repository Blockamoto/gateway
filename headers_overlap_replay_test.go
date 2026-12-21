package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// Reproduce an older header peer with a bounded, read-only, opt-in copy of
// public headers. Both sessions use the real message and header-sync paths.
// No internet, no production profile writes, no candidate headers on failure.
func replayHeaderOverlap(t *testing.T, requireReuse bool) {
	t.Helper()
	path := os.Getenv("GATEWAY_OVERLAP_HEADERS")
	if path == "" {
		t.Skip("optional verified mainnet prefix for the older-peer replay")
	}
	const count, behind = 980977, 961632
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, count*80)
	_, err = io.ReadFull(file, raw)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	a := independentTestApp(t)
	if err = os.WriteFile(a.headersPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	a.primeHeaderStatus()
	if a.getStatus().HeaderCount != count {
		t.Fatal("fixture header count")
	}
	local, remote := net.Pipe()
	defer remote.Close()
	s := sessionRepairManaged(t, a, local, "127.0.0.1:61587")
	s.n.mu.Lock()
	s.peer.services = nodeNetworkService | nodeWitnessService
	s.n.mu.Unlock()
	keys := make(map[string]int)
	for h := behind - 40000; h < behind; h++ {
		key := hash256(raw[80*h : 80*h+80])
		keys[reverseHex(key[:])] = h
	}
	type stats struct {
		requests, sent, candidate int
		err                       error
	}
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	out := make(chan stats, 1)
	serve := func() {
		var st stats
		defer func() { out <- st }()
		for st.requests < 16 {
			msg, e := readMessage(remote)
			if e != nil {
				st.err = e
				return
			}
			if msg.command != "getheaders" {
				st.err = fmt.Errorf("unexpected %s", msg.command)
				return
			}
			st.requests++
			if _, e := os.Stat(a.headersPath + ".candidate"); e == nil {
				st.candidate++
			}
			loc, _, e := parseChainLocator(msg.payload)
			if e != nil {
				st.err = e
				return
			}
			start := -1
			for _, k := range loc {
				if h, ok := keys[k]; ok {
					start = h + 1
					break
				}
			}
			if start < 0 {
				st.err = fmt.Errorf("missing common locator")
				return
			}
			n := min(2000, behind-start)
			payload := encodeVarInt(uint64(n))
			for h := start; h < start+n; h++ {
				payload = append(payload, raw[80*h:80*h+80]...)
				payload = append(payload, 0)
			}
			st.sent += n
			if e = writeMessage(remote, "headers", payload); e != nil {
				st.err = e
				return
			}
			if n == 0 {
				return
			}
		}
		st.err = fmt.Errorf("peer made no progress")
	}
	for rep := 0; rep < 2; rep++ {
		started := time.Now()
		go serve()
		if e := a.syncIndependentHeaders(ctx); e != nil {
			t.Fatal(e)
		}
		elapsed := time.Since(started)
		row := <-out
		if row.err != nil {
			t.Fatal(row.err)
		}
		t.Logf("pass=%d elapsed_ms=%.3f requests=%d replay_headers=%d candidate_pages=%d", rep+1, float64(elapsed)/1e6, row.requests, row.sent, row.candidate)
		if rep == 0 && (row.sent != 13431 || row.requests != 8) {
			t.Fatal("fixture no longer covers the full overlap", row)
		}
		if requireReuse && (row.candidate != 0 || rep == 1 && (row.sent != 0 || row.requests != 1)) {
			t.Fatal("redundant header work", row)
		}
		after, e := os.ReadFile(a.headersPath)
		if e != nil || !bytes.Equal(after, raw) || a.getStatus().HeaderCount != count {
			t.Fatal("selected headers changed", e)
		}
		if _, e = os.Stat(a.headersPath + ".candidate"); !os.IsNotExist(e) {
			t.Fatal("unexpected pending candidate", e)
		}
	}
}
func TestHeaderOverlapReplay(t *testing.T) {
	replayHeaderOverlap(t, os.Getenv("GATEWAY_OVERLAP_REFERENCE") != "1")
}
