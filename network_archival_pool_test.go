package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Exercise the production address book and slot reservations without making
// any connections. Simulate the negotiated services at each completed dial.
func TestBitcoinArchivePoolFromSavedPeers(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	const full = nodeNetworkService | nodeNetworkLimitedService | nodeWitnessService
	const recent = nodeNetworkLimitedService | nodeWitnessService
	var rows []bitcoinAddress
	add := func(addr string, services uint64, age time.Duration) {
		rows = append(rows, bitcoinAddress{Address: addr, Source: "saved_bitcoin", Services: services, LastSuccess: now.Add(-age)})
	}
	// Previously the first archival success let recent-only peers take
	// every remaining slot despite many known historical alternatives.
	for i := 1; i <= 15; i++ {
		add(fmt.Sprintf("11.%d.0.1:8333", i), recent, time.Duration(i)*time.Minute)
	}
	add("12.1.0.1:8333", full, time.Hour)
	add("12.1.0.2:8333", full, 2*time.Hour) // Same /16 as the first full peer.
	for i := 2; i <= 12; i++ {
		add(fmt.Sprintf("12.%d.0.1:8333", i), full, time.Duration(i+1)*time.Hour)
	}
	add("13.1.0.1:8333", nodeNetworkService, 90*time.Minute) // No witness.
	add("13.2.0.1:8333", full, time.Second)
	rows[len(rows)-1].RetryAfter = now.Add(time.Minute)
	root := t.TempDir()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, bitcoinAddressFile), data, 0600); err != nil {
		t.Fatal(err)
	}
	n := newBitcoinNetwork(&app{dataDir: root})
	defer n.cancel()
	if len(n.addresses) != len(rows) {
		t.Fatalf("address book restored %d of %d entries", len(n.addresses), len(rows))
	}
	for i := 1; i <= bitcoinConnectionLimit; i++ {
		x, ok := n.reserveBitcoinDialLocked(now)
		if !ok || x.Address != fmt.Sprintf("12.%d.0.1:8333", i) {
			t.Fatalf("slot %d selected %q", i, x.Address)
		}
		v := n.dialing[x.Address]
		if (v.Role == "bitcoin_block_transport") != (i > bitcoinGeneralConnections) {
			t.Fatalf("slot %d role %s", i, v.Role)
		}
		if _, ok := n.reserveBitcoinDialLocked(now.Add(time.Second - 1)); ok {
			t.Fatal("dial pacing bypassed")
		}
		if !n.canKeepBitcoinPeerLocked(x.Services) {
			t.Fatal("rejected archival peer")
		}
		delete(n.dialing, x.Address)
		v.State, v.TargetHeight = "connected", 980_914
		n.sessions[x.Address] = &bitcoinSession{n: n, peer: &peerConn{addr: x.Address, services: x.Services}, view: v}
		now = now.Add(time.Second)
	}
	if _, ok := n.reserveBitcoinDialLocked(now); ok {
		t.Fatal("outbound connection limit exceeded")
	}
	used := map[string]bool{}
	for i := 0; i < bitcoinConnectionLimit; i++ {
		peer := n.reserveBlockTarget(nil, blockTarget{Height: 808_449 + int64(i), HashRaw: [32]byte{byte(i + 1)}})
		if peer == nil || used[peer.peer.addr] {
			t.Fatalf("historical request %d did not reach a distinct eligible transport", i)
		}
		used[peer.peer.addr] = true
	}
}

func TestBitcoinArchivePoolExplicitAndFallback(t *testing.T) {
	const full = nodeNetworkService | nodeWitnessService
	const recent = nodeNetworkLimitedService | nodeWitnessService
	now := time.Unix(1_800_000_000, 0).UTC()
	n := newBitcoinNetwork(&app{dataDir: t.TempDir()})
	defer n.cancel()
	n.add("127.0.0.1:8333", "manual_bitcoin", recent)
	n.add("127.0.0.1:18333", "local_core_bitcoin", 0)
	n.add("11.1.0.1:8333", "saved_bitcoin", full)
	n.add("11.1.0.2:8333", "saved_bitcoin", full)
	n.add("12.1.0.1:8333", "saved_bitcoin", recent)
	// Both explicit addresses stay ahead of automated choices, regardless
	// of advertised flags. Pending dials count towards group diversity.
	for i := 0; i < 2; i++ {
		x, ok := n.reserveBitcoinDialLocked(now)
		if !ok || x.Source != "manual_bitcoin" && x.Source != "local_core_bitcoin" {
			t.Fatalf("explicit endpoint displaced by %q", x.Address)
		}
		now = now.Add(time.Second)
	}
	x, ok := n.reserveBitcoinDialLocked(now)
	if !ok || x.Address != "11.1.0.1:8333" {
		t.Fatal("expected an archival candidate")
	}
	if next, ok := n.reserveBitcoinDialLocked(now.Add(time.Second)); !ok || next.Address != "12.1.0.1:8333" {
		t.Fatal("ignored diversity or refused a recent-only fallback")
	}
	// Advertised full service never overrides the actual handshake.
	v := n.dialing[x.Address]
	v.State, v.TargetHeight = "connected", 980_914
	delete(n.dialing, x.Address)
	n.sessions[x.Address] = &bitcoinSession{n: n, peer: &peerConn{addr: x.Address, services: recent}, view: v}
	if n.reserveBlockTarget(nil, blockTarget{Height: 808_449}) != nil {
		t.Fatal("address gossip authorized a request outside the peer's historical range")
	}
}
