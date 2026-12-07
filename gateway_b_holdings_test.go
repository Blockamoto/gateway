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
	t.Run("legacy", func(t *testing.T) { testBHoldingsPinAndCoverage(t, "ingredient decoded_tx\nledger addresses") })
	t.Run("direct", func(t *testing.T) {
		testBHoldingsPinAndCoverage(t, "ingredient decoded_output\nderive_address\nremove_spent")
	})
}

func testBHoldingsPinAndCoverage(t *testing.T, path string) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	raw, _ := installBlockOneHeader063(t, a)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "test-holdings", Title: "Holdings", Recipe: "blocks\nstate from 0\n" + path + "\ncollect owners\nfilter event eq create\ncollect filtered"}, "")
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

// Both views must reject a broken prefix even when the final checkpoint
// and its immediate parent's hash and unit still agree.
func TestBHoldingsEarlierDamage(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	installBlockOneHeader063(t, a)
	tip := blockView{Height: 2}
	installRunProtocolHeader(t, a, &tip)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "prefix-holdings", Title: "Prefix", Recipe: "blocks\nstate from 0\ningredient decoded_tx\nledger addresses\ncollect owners"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	cp := &bTrackCheckpoint{Root: bEmptyTree, Values: map[string]uint64{}}
	for _, key := range e.State.Slots {
		cp.Values[key] = 0
	}
	var genesis []byte
	for i, hash := range []string{blocks[0].Hash, blocks[1].Hash, tip.Hash} {
		raw, err := json.Marshal(bTrackResult{Height: int64(i), Hash: hash, Index: e.ID, Revision: e.Revision, Kind: e.Kind, Schema: e.Schema, Rows: []bTrackRow{}, Checkpoint: cp})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			genesis = raw
		}
		unit, err := s.Publish(ctx, int64(i), hash, raw, bStoreTestGuard)
		if err != nil {
			t.Fatal(err)
		}
		cp.ParentHash, cp.ParentUnit = hash, unit
	}
	if err = a.verifyBTrackHistory(ctx, s, e, 2, tip.Hash, indexDigest("wrong unit")); err == nil {
		t.Fatal("accepted wrong terminal unit")
	}
	if err = a.verifyBTrackHistory(ctx, s, e, 2, indexDigest("wrong hash"), cp.ParentUnit); err == nil {
		t.Fatal("accepted wrong terminal hash")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = a.verifyBTrackHistory(canceled, s, e, 2, tip.Hash, cp.ParentUnit); err == nil {
		t.Fatal("ignored cancellation")
	}
	check := func(expected int) {
		t.Helper()
		if err := a.verifyBTrackHistory(ctx, s, e, 2, tip.Hash, cp.ParentUnit); (err == nil) != (expected == 200) {
			t.Errorf("history verification expected %d, got %v", expected, err)
		}
		for _, suffix := range []string{"snapshot=owners", "outpoint=" + blocks[1].Transactions[0].TxID + ":0"} {
			path := fmt.Sprintf("/api/v1/index/browser?index=%s&revision=%s&height=2&%s", e.ID, e.Revision, suffix)
			w := indexInterfaceCall(http.HandlerFunc(a.handleBTrackBrowser), "GET", path, "")
			if w.Code != expected || expected != 200 && (strings.Contains(w.Body.String(), `"page"`) || strings.Contains(w.Body.String(), `"unspent"`)) {
				t.Errorf("browser %s: expected %d, got %d %s", suffix, expected, w.Code, w.Body.String())
			}
		}
		for name, handler := range map[string]http.HandlerFunc{"balances": a.handleBBalances, "holdings": a.handleBHoldings} {
			path := fmt.Sprintf("/api/v1/index/%s?index=%s&revision=%s&height=2&collection=owners", name, e.ID, e.Revision)
			w := indexInterfaceCall(handler, "GET", path, "")
			if w.Code != expected || expected != 200 && strings.Contains(w.Body.String(), `"rows"`) {
				t.Errorf("%s: expected %d, got %d %s", name, expected, w.Code, w.Body.String())
			}
		}
	}
	check(200)
	idx, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	first := idx.Slots[0]
	// The manifest is intact but a byte of the earlier payload changed.
	if err = s.writeSlot(ctx, 0, first.Offset, []byte("!"), false); err != nil {
		t.Fatal(err)
	}
	check(409)
	// Swap in a fully checksummed, semantically equivalent unit. Block 1
	// is still pinned to the old unit and must not silently follow this one.
	alternate := append(genesis, ' ')
	if err = s.writeSlot(ctx, 0, idx.End, alternate, true); err != nil {
		t.Fatal(err)
	}
	first.Offset, first.Length, first.Unit = idx.End, int64(len(alternate)), recipeStoreHash(alternate)
	idx.End += first.Length
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	check(409)
}
