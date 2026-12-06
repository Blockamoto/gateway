package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBHoldingsPinAndCoverage(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	raw, _ := installBlockOneHeader063(t, a)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "test-holdings", Title: "Holdings", Recipe: "blocks\nstate from 0\ningredient decoded_tx\nledger addresses\ncollect owners\nfilter event eq create\ncollect filtered"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	call := func(h int, collection string, expected int, handler http.HandlerFunc) map[string]any {
		t.Helper()
		url := fmt.Sprintf("/api/v1/index/holdings?index=%s&revision=%s&height=%d&collection=%s", e.ID, e.Revision, h, collection)
		next := ""
		for i := 0; i < 10; i++ {
			w := indexInterfaceCall(handler, "GET", url+next, "")
			if w.Code != expected {
				t.Fatal(w.Code, w.Body.String())
			}
			var got map[string]any
			if json.Unmarshal(w.Body.Bytes(), &got) != nil {
				t.Fatal(w.Body.String())
			}
			if got["state"] != "checking" {
				return got
			}
			next = "&cursor=" + got["next"].(string)
		}
		t.Fatal("unexpectedly long scan")
		return nil
	}
	for _, h := range []int64{0, 1} {
		prior, err := a.bTrackPrior(ctx, s, e, h)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := a.evaluateBTrackFrom(ctx, e, blocks[h], prior)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Publish(ctx, h, blocks[h].Hash, payload, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
	}
	call(1, "filtered", 400, a.handleBHoldings)
	if got := call(0, "owners", 200, a.handleBHoldings); got["count"] != float64(0) {
		t.Fatal(got)
	}
	got := call(1, "owners", 200, a.handleBHoldings)
	if got["count"] != float64(1) || got["mode"] != "holdings" || got["unspent_outputs"] != float64(1) || got["changes"] != nil {
		t.Fatal(got)
	}
	row := got["rows"].([]any)[0].(map[string]any)
	hist := call(1, "owners", 200, a.handleBBalances)["rows"].([]any)[0].(map[string]any)
	if row["total"] != "5000000000" || row["outputs"] != float64(1) || row["changed"] != nil || row["total"] != hist["total"] || row["key"].([]any)[0] != hist["key"].([]any)[0] || hist["changed"] != float64(1) {
		t.Fatal(row, hist)
	}
	for i := 0; i < 2; i++ {
		raw[76] ^= 1
		f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteAt(raw[:80], 80)
		if f.Close() != nil || err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			call(1, "owners", 409, a.handleBHoldings)
		}
	}
	idx, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	idx.Slots[0] = nil
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	if got := call(1, "owners", 409, a.handleBHoldings); got["rows"] != nil {
		t.Fatal(got)
	}
}

func TestBHoldingsWalk(t *testing.T) {
	ctx := context.Background()
	store := bStoreTestOpen(t, t.TempDir())
	tree, err := store.keyedTree(ctx, bEmptyTree)
	if err != nil {
		t.Fatal(err)
	}
	script := "0014" + strings.Repeat("11", 20)
	bytes, _ := hex.DecodeString(script)
	_, address := describeDestinationScript(bytes)
	changes := map[string]json.RawMessage{"count/irrelevant": json.RawMessage("7"), "metadata/other": json.RawMessage(`{"outpoint":"irrelevant"}`)}
	add := func(n int, dest string) {
		txid := indexDigest(n)
		point := txid + ":0"
		changes["coin/"+point], _ = json.Marshal(map[string]any{"txid": txid, "vout": 0, "outpoint": point, "state": "unspent", "address": dest, "script_pubkey": script, "value_sats": n, "height": 1})
	}
	add(20, address)
	add(30, address)
	run := func(filter string, wantError bool) *bBalanceSweep {
		root, err := applyTrackKeys(tree, changes)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := store.keyedTree(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		b := &bBalanceSweep{Filter: filter, Holdings: &bHoldingsScan{}, Holders: map[string]bBalanceRow{}}
		for i := 0; i < 10 && b.Sorted == nil; i++ {
			if err = b.walkHoldings(ctx, saved, 1, time.Time{}); err != nil {
				break
			}
		}
		if (err != nil) != wantError {
			t.Fatalf("error %v, expected failure %v", err, wantError)
		}
		return b
	}
	b := run("", false)
	if len(b.Sorted) != 1 || b.Holdings.Scanned != 4 || b.Holders[address].Outputs != 2 || b.Holders[address].Total != "50" {
		t.Fatal(b)
	}
	if other := run("excluded", false); other.Sorted == nil || len(other.Sorted) > 0 {
		t.Fatal(other)
	}
	add(30, "bad")
	run("", true)
}
