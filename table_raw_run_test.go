package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rawRunRequest(t *testing.T, a *app, from, to int64) rawRangeRequest {
	t.Helper()
	if err := a.saveSetupRetention(true, a.indexRunSnapshot().Revision); err != nil {
		t.Fatal(err)
	}
	first, err := a.blockHashTarget(from)
	if err != nil {
		t.Fatal(err)
	}
	last, err := a.blockHashTarget(to)
	if err != nil {
		t.Fatal(err)
	}
	return rawRangeRequest{Epoch: rawTrackFor(a.indexRunSnapshot()).Epoch, From: from, To: to, FromHash: first.HashDisplay, ToHash: last.HashDisplay, AllowPeers: true}
}
func rawRangePost(t *testing.T, a *app, path string, body any, code int) rawRangeRun {
	t.Helper()
	b, _ := json.Marshal(body)
	w := indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/table/raw-track/"+path, string(b))
	if w.Code != code {
		t.Fatalf("%s got %d: %s", path, w.Code, w.Body.String())
	}
	var r rawRangeRun
	if code == 200 && path != "retain" {
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || r.ID == "" {
			t.Fatalf("bad receipt %s", w.Body.String())
		}
	}
	return r
}
func rawRangeWait(t *testing.T, a *app, state string) rawRangeRun {
	t.Helper()
	deadline := time.Now().Add(9 * time.Second)
	for time.Now().Before(deadline) {
		r := a.rawRange.snapshot()
		if r.State == state {
			return r
		}
		if r.State == "error" {
			t.Fatal(r.Message)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %s got %+v", state, a.rawRange.snapshot())
	return rawRangeRun{}
}
func rawRangeRestart(t *testing.T, a *app) {
	t.Helper()
	a.closeRawRange()
	a.updateBackgroundWork.Wait()
	a.rawRange = rawRangeController{}
	key, _ := filepath.Abs(a.dataDir)
	rawCoverageStates.Delete(key)
	var view indexStatusView
	a.setRawProgress(&view)
	if view.RawRun != nil {
		t.Fatal("passive progress initiated recovery")
	}
	a.restoreRawRange()
}
func rawRangeOffline(a *app, offline bool) {
	a.settingsMu.Lock()
	a.settings.NetworkDisabled = offline
	a.settingsMu.Unlock()
}

func TestRawRangeReconnect(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart=%t", restart), func(t *testing.T) {
			a, peer, bodies, _ := tablePeerFixture(t)
			defer a.closeRawRange()
			q := rawRunRequest(t, a, 1, 3)
			// Both sides of a hole are present. Only the gap may reach the wire.
			for _, h := range []int64{1, 3} {
				target, _ := a.blockHashTarget(h)
				if err := os.MkdirAll(filepath.Join(a.dataDir, "indexes", "sources"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block"), bodies[h], 0600); err != nil {
					t.Fatal(err)
				}
				rawRangePost(t, a, "retain", map[string]any{"epoch": q.Epoch, "height": h, "block_hash": target.HashDisplay}, 200)
			}
			rawRangeOffline(a, true)
			run := rawRangePost(t, a, "run", q, 200)
			rawRangePost(t, a, "run", q, 409)
			before := rawRangeWait(t, a, "waiting")
			if before.Through != 1 || before.ID != run.ID || !strings.Contains(before.Message, "2") {
				t.Fatal(before)
			}
			if restart {
				rawRangeRestart(t, a)
				rawRangeWait(t, a, "waiting")
			}
			var snapshot indexStatusView
			a.setRawProgress(&snapshot)
			if !snapshot.RawTrack.Locked || snapshot.RawRun.ID != run.ID {
				t.Fatal("no active lock")
			}
			replies := tablePeerReplies(peer, bodies[2])
			rawRangeOffline(a, false)
			done := rawRangeWait(t, a, "complete")
			if err := <-replies; err != nil {
				t.Fatal(err)
			}
			if done.Through != 3 || done.ID != run.ID || strings.Contains(done.Message, "Waiting") {
				t.Fatal(done)
			}
			for h := int64(1); h <= 3; h++ {
				rawWindowReceipt(t, a, h, bodies[h])
			}
			rawWindowReceipt(t, a, 4, nil)
			rawRangeRestart(t, a)
			if a.rawRange.snapshot().State != "complete" || a.rawRange.cancel != nil {
				t.Fatal("completed work started again")
			}
		})
	}
}

func TestRawRangeExplicitControls(t *testing.T) {
	a, _, _, _ := tablePeerFixture(t)
	defer a.closeRawRange()
	rawRangeOffline(a, true)
	q := rawRunRequest(t, a, 2, 4)
	bad := q
	bad.AllowPeers = false
	rawRangePost(t, a, "run", bad, 400)
	bad = q
	bad.ToHash = bad.FromHash
	rawRangePost(t, a, "run", bad, 409)
	bad = q
	bad.Epoch += "7"
	rawRangePost(t, a, "run", bad, 409)
	run := rawRangePost(t, a, "run", q, 200)
	command := func(action string, code int) rawRangeRun {
		return rawRangePost(t, a, "control", map[string]any{"id": run.ID, "action": action}, code)
	}
	rawRangeWait(t, a, "waiting")
	if err := a.saveSetupRetention(false, a.indexRunSnapshot().Revision); err == nil {
		t.Fatal("armed selection changed during run")
	}
	command("pause", 200)
	rawRangeOffline(a, false)
	rawRangeRestart(t, a)
	if a.rawRange.snapshot().State != "paused" || a.rawRange.cancel != nil {
		t.Fatal("restarted deliberately paused run")
	}
	rawRangeOffline(a, true)
	command("resume", 200)
	rawRangeWait(t, a, "waiting")
	command("cancel", 200)
	command("resume", 409)
	rawRangeOffline(a, false)
	rawRangeRestart(t, a)
	if a.rawRange.snapshot().State != "cancelled" || a.rawRange.cancel != nil {
		t.Fatal("restarted cancelled work")
	}
	rawWindowReceipt(t, a, 2, nil)
	if err := os.WriteFile(rawIntentPath(a.dataDir), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	rawRangeRestart(t, a)
	if a.rawRange.snapshot().State != "error" || a.rawRange.cancel != nil {
		t.Fatal("started damaged intent")
	}
}

func TestRawRangeLiveAndPins(t *testing.T) {
	a, peer, bodies, headers := tablePeerFixture(t)
	defer a.closeRawRange()
	if err := os.WriteFile(a.headersPath, headers[:80*3], 0600); err != nil {
		t.Fatal(err)
	}
	q := rawRunRequest(t, a, 2, 2)
	q.Follow = true
	replies := tablePeerReplies(peer, bodies[2], bodies[3])
	run := rawRangePost(t, a, "run", q, 200)
	for _, h := range []int64{2, 3} {
		if h == 3 {
			a.headerChainMu.Lock()
			err := os.WriteFile(a.headersPath, headers[:80*4], 0600)
			a.headerChainMu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
		}
		deadline := time.Now().Add(7 * time.Second)
		for time.Now().Before(deadline) && a.rawRange.snapshot().Through < h {
			time.Sleep(15 * time.Millisecond)
		}
		if a.rawRange.snapshot().Through != h {
			t.Fatal(a.rawRange.snapshot())
		}
		rawWindowReceipt(t, a, h, bodies[h])
	}
	if err := <-replies; err != nil {
		t.Fatal(err)
	}
	rawRangePost(t, a, "control", map[string]string{"id": run.ID, "action": "pause"}, 200)
	headers[160] ^= 1
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	rawRangePost(t, a, "control", map[string]string{"id": run.ID, "action": "resume"}, 409)
	if a.rawRange.snapshot().State != "paused" {
		t.Fatal("changed chain admitted")
	}
	rawRangePost(t, a, "control", map[string]string{"id": run.ID, "action": "cancel"}, 200)
	if _, err := os.Stat(rawIntentPath(a.dataDir)); err != nil {
		t.Fatal(err)
	}

}
