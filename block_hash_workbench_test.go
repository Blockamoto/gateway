package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hashOnlyWorkbench(t *testing.T, a *app, raws ...[]byte) {
	t.Helper()
	if err := os.Remove(a.headersPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.status.HeaderCount, a.status.HeaderHeight, a.status.TipHash = 0, -1, ""
	a.mu.Unlock()
	for _, raw := range raws {
		h := hash256(raw[:80])
		a.shippedHashes = append(a.shippedHashes, h[:]...)
	}
}

func TestShippedHashWorkbenchRunFetchesAndReopensSparseRows(t *testing.T) {
	a, session, peer := sessionRepairRaw(t)
	ctx := context.Background()
	genesis, one := testGenesisBlockPayload(t), mainnetBlockOne(t)
	hashOnlyWorkbench(t, a, genesis, one)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	entry, err := a.saveBTrack(ctx, bTrackEntry{ID: "only-value", Title: "Output values", Recipe: "blocks\ntransactions\noutputs\nselect value_sats"}, "")
	if err != nil {
		t.Fatal(err)
	}
	h := int64(1)
	target, err := a.resolveBlockTargetContext(ctx, "1")
	if err != nil || target.ChainAuthority != shippedHashAuthority || target.LocalHeader || len(target.ExpectedHeader) != 0 {
		t.Fatal(target, err)
	}
	if reverse, err := a.resolveBlockTargetContext(ctx, target.HashDisplay); err != nil || reverse.Height != h {
		t.Fatal(reverse, err)
	}
	track := a.indexTimeline(indexDefinitions(), nil, nil)
	if track.TipKnown {
		t.Fatal("hash list advertised a selected header tip", track)
	}
	for _, lane := range track.Tracks {
		if lane.ID == blockHeightIndex && (len(lane.Coverage) != 1 || lane.Coverage[0] != (heightInterval{0, 1}) || len(lane.Sources) != 1 || lane.Sources[0].Verification != "shipped_snapshot") {
			t.Fatal(lane)
		}
	}
	req := indexRunRequest{In: &h, Out: &h, InHash: target.HashDisplay, OutHash: target.HashDisplay, Consumers: []indexRunSelection{{Index: entry.ID, Armed: true, Recipe: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready || plan.TargetHash != target.HashDisplay {
		t.Fatal(plan, err)
	}
	if err := peer.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() {
		msg, err := readMessage(peer)
		if err == nil && (msg.command != "getdata" || !bytes.Equal(msg.payload, sessionRepairBlockRequest(one))) {
			t.Errorf("unexpected network request %s %x", msg.command, msg.payload)
		}
		if err == nil {
			err = writeMessage(peer, "block", one)
		}
		served <- err
	}()
	if _, err := a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, a)
	if done.Run == nil || done.Run.State != "complete" {
		t.Fatalf("run incomplete: %+v", done.Run)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.headersPath); !os.IsNotExist(err) {
		t.Fatal("installed headers", err)
	}
	if _, err := os.Stat(rawSegmentDir(a.dataDir)); !os.IsNotExist(err) {
		t.Fatal("retained Raw", err)
	}
	response := indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?height=1&index=only-value&tx_index=0&direction=output&io_index=0", "")
	var data struct {
		State, HashSource string
		Rows              []bTrackRow
	}
	var meta map[string]any
	if err = json.Unmarshal(response.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &data) != nil || data.State != "covered" || meta["hash_source"] != shippedHashAuthority || len(data.Rows) != 1 || len(data.Rows[0].Fields) != 1 || string(data.Rows[0].Fields["value_sats"]) != "5000000000" {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
	// A conflicting subsequently selected header removes shipped rows from this position.
	if err = os.WriteFile(a.headersPath, append(append([]byte{}, genesis[:80]...), genesis[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	response = indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?height=1&index=only-value", "")
	if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte(`"state":"not_run"`)) {
		t.Fatalf("stale rows: %s", response.Body)
	}
}

func TestShippedHashVerificationAndPublicationFence(t *testing.T) {
	a := independentTestApp(t)
	raw := mainnetBlockOne(t)
	genesis := testGenesisBlockPayload(t)
	hashOnlyWorkbench(t, a, genesis, raw)
	target, err := a.bSelectedTarget(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	view, err := parseBlockAtTarget(target, raw, "peer", false)
	if err != nil || !integrityVerified(view) || view.Verification.HeaderChainMatch || view.Verification.ConsensusValidated || view.VerificationState != shippedHashAuthority {
		t.Fatal(view.Verification, err)
	}
	altered := append([]byte(nil), raw...)
	altered[len(altered)-1] ^= 1
	if _, err = parseBlockAtTarget(target, altered, "peer", false); err == nil {
		t.Fatal("accepted changed transaction")
	}
	if _, err = parseBlockAtTarget(target, genesis, "peer", false); err == nil {
		t.Fatal("accepted other block")
	}
	if err = os.WriteFile(a.headersPath, append(append([]byte{}, genesis[:80]...), genesis[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	if err = a.checkWorkbenchSelectedTarget(context.Background(), target); err == nil {
		t.Fatal("stale shipped selection accepted")
	}
	if err = os.WriteFile(a.headersPath, raw[:80], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.blockHashTarget(1); err == nil {
		t.Fatal("spliced shipped suffix onto a different selected prefix")
	}
}

func TestShippedHashChecksWitnessAgainstHeaderCommitment(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "genesis-block.raw"))
	if err != nil {
		t.Fatal(err)
	}
	target := blockTarget{Height: 792435, HashDisplay: "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c", ChainAuthority: shippedHashAuthority}
	view, err := parseBlockAtTarget(target, raw, "fixture", false)
	if err != nil || !view.Verification.WitnessCommitment || view.Verification.HeaderChainMatch {
		t.Fatal(view.Verification, err)
	}
	p := byteParser{b: raw, off: 80}
	if _, _, err = p.varIntRaw(); err != nil {
		t.Fatal(err)
	}
	coinbase, err := parseTransaction(&p, 0)
	if err != nil || len(coinbase.Inputs) != 1 || len(coinbase.Inputs[0].Witness) != 1 || len(coinbase.Inputs[0].Witness[0]) != 64 {
		t.Fatal("missing reserved value", err)
	}
	raw[p.off-5] ^= 1
	if _, err = parseBlockAtTarget(target, raw, "fixture", false); err == nil || !strings.Contains(err.Error(), "witness commitment") {
		t.Fatal("changed witness accepted", err)
	}
}

func TestShippedHashRawRunAndInventory(t *testing.T) {
	a := independentTestApp(t)
	genesis, one := testGenesisBlockPayload(t), mainnetBlockOne(t)
	hashOnlyWorkbench(t, a, genesis, one)
	ctx := context.Background()
	height := int64(1)
	target, err := a.blockHashTarget(height)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block")
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, one, 0600); err != nil {
		t.Fatal(err)
	}
	req := indexRunRequest{In: &height, Out: &height, Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if t.Failed() {
			snap := a.indexRunSnapshot()
			if snap.Run != nil {
				t.Logf("run state=%s reason=%s consumers=%+v", snap.Run.State, snap.Run.Reason, snap.Run.Consumers)
			}
		}
	})
	d := waitRun(t, a)
	if d.Run == nil || d.Run.State != "complete" {
		t.Fatalf("incomplete Raw: %+v", d.Run)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	retained, provider, err := a.bRetainedBlock(ctx, target)
	if err != nil || provider != "gateway-raw-segment-v3" || retained.Verification.HeaderChainMatch || !bytes.Equal(retained.verifiedRaw, one) {
		t.Fatal(provider, retained.Verification, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		a.headerChainMu.RLock()
		v := a.rawCoverageSnapshot(nil, nil, nil)
		a.headerChainMu.RUnlock()
		if v.Complete && v.Total != nil && *v.Total == 1 && len(v.Ranges) == 1 && v.Ranges[0] == (heightInterval{1, 1}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Raw inventory", v)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
