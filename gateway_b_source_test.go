package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBSourcePeerThenRetained(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	raw, hash := installBlockOneHeader063(t, a)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	wait := make(chan error, 1)
	go func() {
		want := sessionRepairBlockRequest(raw)
		m, err := readMessage(remote)
		if err == nil && (m.command != "getdata" || !bytes.Equal(m.payload, want)) {
			err = fmt.Errorf("unexpected block request %s %x", m.command, m.payload)
		}
		if err == nil {
			err = writeMessage(remote, "block", raw)
		}
		wait <- err
	}()
	anchor, err := a.bSourceRequest(ctx, "anchor", 1)
	if err != nil || anchor.(map[string]any)["block_hash"] != hash {
		t.Fatal(anchor, err)
	}
	fromPeer, err := a.bSourceRequest(ctx, "block", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = <-wait; err != nil {
		t.Fatal(err)
	}
	selected, _ := a.localBlockTarget(1)
	r, err := rawSegmentReceiptAt(ctx, a.dataDir, selected)
	if err != nil || r == nil || r.Segment == nil {
		t.Fatalf("missing Gateway sparse Raw receipt: %v %v", r, err)
	}
	a.settingsMu.Lock()
	a.settings.NetworkDisabled = true
	a.settingsMu.Unlock()
	fromStore, err := a.bSourceRequest(ctx, "block", 1)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	for source, packet := range map[string]any{"bitcoin-peer": fromPeer, "retained": fromStore} {
		out := packet.(map[string]any)
		ev := out["acquisition"].(map[string]any)
		v := ev["verification"].(verificationView)
		anchor := out["anchor"].(map[string]any)
		if !bytes.Equal(out["raw"].([]byte), raw) || anchor["sha256"] != hex.EncodeToString(sum[:]) || anchor["block_hash"] != hash || ev["source"] != source || ev["retained"] != true || ev["storage"] != "gateway-raw-segment-v3" || !v.HeaderChainMatch || !v.MerkleRoot || v.ConsensusValidated || v.P2PChecksum != (source == "bitcoin-peer") {
			t.Fatalf("unexpected %s evidence: %v %v", source, anchor, ev)
		}
		if source == "bitcoin-peer" && ev["peer"] != session.peer.addr {
			t.Fatal("missing peer provenance", ev)
		}
	}
	status := a.bSourceStatus()
	if status["download_requests"] != uint64(1) || status["download_responses"] != uint64(1) || status["download_bytes"] != uint64(len(raw)) {
		t.Fatal(status)
	}
	if _, err := a.localBlockTarget(2); err == nil {
		t.Fatal("read expanded header coverage")
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", "blocks", "head.json")); !os.IsNotExist(err) {
		t.Fatal("on-demand retention started a Blocks backfill", err)
	}
}

func TestBSourceHeaderMovedWhileAcquiring(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	raw, _ := installBlockOneHeader063(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := a.bSourceRequest(ctx, "block", 1)
		done <- err
	}()
	if err := remote.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	m, err := readMessage(remote)
	if err != nil || m.command != "getdata" {
		t.Fatal(m.command, err)
	}
	// Replace the selected record under the real header-chain lock while the
	// requested block is in flight. Any different selection must fence the read.
	replacement := testGenesisBlockPayload(t)
	a.headerChainMu.Lock()
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.WriteAt(replacement[:80], 80)
		f.Close()
	}
	a.headerChainMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMessage(remote, "block", raw); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "selected header changed") {
		t.Fatalf("stale body reported: %v", err)
	}
	if _, err := os.Stat(rawSegmentDir(a.dataDir)); !os.IsNotExist(err) {
		t.Fatalf("wrote a stale body: %v", err)
	}
}

func TestBSourceQueriesArePassive(t *testing.T) {
	a := independentTestApp(t)
	ctx := context.Background()
	if _, err := a.bSourceRequest(ctx, "status", 0); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"anchor", "block"} {
		for _, height := range []int64{-1, 1, 1 << 60} {
			if _, err := a.bSourceRequest(ctx, op, height); err == nil {
				t.Fatalf("%s accepted height %d", op, height)
			}
		}
	}
	if _, err := a.bSourceRequest(ctx, "anchor", 0); err != nil || a.network.blockDownloads != nil {
		t.Fatal("status/anchor started acquisition", err)
	}
}

func TestBSourceDamagedLocalBlockRejected(t *testing.T) {
	a, raw := testAppWithGenesis(t)
	a.settings.NetworkDisabled = true
	path := filepath.Join(a.dataDir, "blocks", "raw", "0-"+genesisHashDisplay+".block")
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.bSourceRequest(context.Background(), "block", 0); err == nil || !strings.Contains(err.Error(), "retained block failed verification") {
		t.Fatal("accepted damaged bytes", err)
	}
}

func TestBSourceRawStoreRepairsUnreadableFrame(t *testing.T) {
	a := independentTestApp(t)
	target, err := a.localBlockTarget(0)
	if err != nil {
		t.Fatal(err)
	}
	data := testGenesisBlockPayload(t)
	view, err := parseBlockDetailed(0, target.HashDisplay, target.ExpectedHeader, data, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	store := func() *indexedRawBody {
		t.Helper()
		record, err := retainVerifiedRawBlock(context.Background(), a.dataDir, view, nil)
		if err != nil {
			t.Fatal(err)
		}
		return record.RawBody
	}
	first := store()
	file, err := os.OpenFile(rawSegmentPath(a.dataDir, first.Segment.File), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt([]byte("broken"), first.Segment.Offset)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	repaired := store()
	if *repaired.Segment == *first.Segment {
		t.Fatal("reused damaged frame")
	}
	got, err := a.bSourceRequest(context.Background(), "block", 0)
	if err != nil || !bytes.Equal(got.(map[string]any)["raw"].([]byte), data) {
		t.Fatal("repaired Raw copy was unavailable", err)
	}
}

func TestBSourcePeerWithRawOff(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	raw, _ := installBlockOneHeader063(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	go func() {
		if message, err := readMessage(remote); err == nil && message.command == "getdata" {
			_ = writeMessage(remote, "block", raw)
		}
	}()
	packet, err := a.bSourceRequest(ctx, "block", 1)
	if err != nil {
		t.Fatal(err)
	}
	receipt := packet.(map[string]any)["acquisition"].(map[string]any)
	if receipt["retained"] != false || receipt["storage"] != "transient" {
		t.Fatalf("unexpected Raw Off receipt: %v", receipt)
	}
	if _, err := os.Stat(rawSegmentDir(a.dataDir)); !os.IsNotExist(err) {
		t.Fatalf("Raw Off created a segment: %v", err)
	}
}

func TestBSourceCoreAheadOfMirror(t *testing.T) {
	a := independentTestApp(t)
	raw := mainnetBlockOne(t)
	hash := hash256(raw[:80])
	display := reverseHex(hash[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc struct {
			Method string
			Params []json.RawMessage
			ID     any
		}
		if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
			t.Error(err)
			return
		}
		var result any
		switch rpc.Method {
		case "getblockchaininfo":
			result = map[string]any{"blocks": 1, "headers": 1, "bestblockhash": display}
		case "getindexinfo":
			result = map[string]any{}
		case "getblockhash":
			result = display
			if len(rpc.Params) == 1 && string(rpc.Params[0]) == "0" {
				result = genesisHashDisplay
			}
		case "getblockheader":
			result = hex.EncodeToString(raw[:80])
		case "getblock":
			result = hex.EncodeToString(raw)
		default:
			t.Errorf("unexpected Core RPC %q", rpc.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"id": rpc.ID, "result": result})
	}))
	defer server.Close()
	a.settings = testRPCSettings050(t, server.URL)
	a.settings.NetworkDisabled = true
	got, err := a.bSourceRequest(context.Background(), "block", 1)
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	if !bytes.Equal(out["raw"].([]byte), raw) || out["acquisition"].(map[string]any)["provider"] != "core" || a.getStatus().HeaderHeight != 0 {
		t.Fatal("Core's active-chain body did not resolve above the mirror")
	}
}
