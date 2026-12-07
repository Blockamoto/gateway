package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBBalancesExpireAndEvict(t *testing.T) {
	first := bBalanceKeep(&bBalanceSweep{Pin: "old"})
	second := bBalanceKeep(&bBalanceSweep{Pin: "recent"})
	bBalanceSessions.Lock()
	bBalanceSessions.items[first].expires = time.Now().Add(-time.Minute)
	bBalanceSessions.Unlock()
	third := bBalanceKeep(&bBalanceSweep{Pin: "new"})
	if _, err := bBalanceTake(first, "old"); err == nil {
		t.Fatal("oldest cursor survived")
	}
	if b, err := bBalanceTake(second, "recent"); err != nil || b.idleTimer != nil {
		t.Fatal("lost active sweep or left timer running")
	}
	bBalanceSessions.Lock()
	bBalanceSessions.items[third].expires = time.Now().Add(-time.Minute)
	bBalanceSessions.Unlock()
	if _, err := bBalanceTake(third, "new"); err == nil {
		t.Fatal("expired cursor survived delayed timer")
	}
}

func TestBBalancesSelectedHistory(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	installBlockOneHeader063(t, a)
	const recipe = "blocks\nstate from 0\ningredient decoded_header\nparse json W3sibmFtZSI6ICJub25jZSIsICJwYXRoIjogWyJub25jZSJdLCAidHlwZSI6ICJ1aW50In0sIHsibmFtZSI6ICJ0aW1lc3RhbXAiLCAicGF0aCI6IFsidGltZXN0YW1wIl0sICJ0eXBlIjogInVpbnQifV0\nmemory totals add nonce timestamp\ncollect balances\nfilter memory_applied eq true\ncollect filtered"
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "test-balances", Title: "Balances", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	call := func(height int, collection, extra string, expected int) map[string]any {
		t.Helper()
		url := fmt.Sprintf("/api/v1/index/balances?index=%s&revision=%s&height=%d&collection=%s&limit=1%s", e.ID, e.Revision, height, collection, extra)
		w := indexInterfaceCall(http.HandlerFunc(a.handleBBalances), "GET", url, "")
		if w.Code != expected {
			t.Fatal(w.Code, w.Body.String())
		}
		var got map[string]any
		if json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatal(w.Body.String())
		}
		return got
	}
	for _, h := range []int64{0, 1} {
		prior, err := a.bTrackPrior(ctx, store, e, h)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := a.evaluateBTrackFrom(ctx, e, blocks[h], prior)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = store.Publish(ctx, h, blocks[h].Hash, raw, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
		if h == 0 {
			if got := call(1, "balances", "", 409); got["rows"] != nil {
				t.Fatal(got)
			}
		}
	}
	call(1, "filtered", "", 400)
	call(1, "balances", "&height=1", 400)
	first := call(1, "balances", "", 200)
	for first["state"] == "checking" {
		first = call(1, "balances", "&cursor="+first["next"].(string), 200)
	}
	if first["count"] != float64(2) || first["changes"] != float64(2) || first["checked_through"] != float64(1) {
		t.Fatal(first)
	}
	row := first["rows"].([]any)[0].(map[string]any)
	if row["total"] != "1231006505" || row["changed"] != float64(0) {
		t.Fatal(row)
	}
	more := "&cursor=" + first["next"].(string)
	call(0, "balances", more, 409)
	call(1, "balances", more+"&key=1", 409)
	scoped := call(1, "balances", "&key=2083236893", 200)
	for scoped["state"] == "checking" {
		scoped = call(1, "balances", "&key=2083236893&cursor="+scoped["next"].(string), 200)
	}
	if scoped["count"] != float64(1) || scoped["changes"] != float64(1) || scoped["checked_through"] != float64(1) {
		t.Fatal(scoped)
	}
	last := call(1, "balances", more, 200)
	if last["next"] != nil || last["rows"].([]any)[0].(map[string]any)["changed"] != float64(1) {
		t.Fatal(last)
	}
	call(1, "balances", more, 409)
	call(1, "balances", "&offset=0", 400)
	back := "&cursor=" + last["page_cursor"].(string) + "&offset=0"
	call(1, "balances", back+"&key=2083236893", 409)
	again := call(1, "balances", back, 200)
	if again["offset"] != float64(0) || again["page_cursor"] != nil || again["rows"].([]any)[0].(map[string]any)["changed"] != float64(0) {
		t.Fatal(again)
	}
	call(1, "balances", back, 409)
	call(1, "balances", "&cursor="+again["next"].(string)+"&offset=2", 409)
	if earlier := call(0, "balances", "", 200); earlier["count"] != float64(1) || earlier["next"] != nil {
		t.Fatal(earlier)
	}
	// An intact tip cannot make up for a missing earlier unit.
	index, _, err := store.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	index.Slots[0] = nil
	if err = store.commitIndex(index); err != nil {
		t.Fatal(err)
	}
	if got := call(1, "balances", "", 409); got["rows"] != nil || !strings.Contains(fmt.Sprint(got), "block 0") {
		t.Fatal(got)
	}
}

func TestBBalancesPrecisionAndZero(t *testing.T) {
	start := func(step string) *bBalanceSweep {
		t.Helper()
		e := bTrackEntry{Kind: "alchemy", State: &bTrackStateSpec{Keyed: true}, Recipe: "blocks\nstate from 0\ningredient decoded_tx\n" + step + "\ncollect balances"}
		choice, err := e.balanceChoice("balances")
		if err != nil {
			t.Fatal(err)
		}
		return &bBalanceSweep{Choice: choice, Holders: map[string]bBalanceRow{}}
	}
	add := func(b *bBalanceSweep, h int64, rec map[string]any) {
		t.Helper()
		data, _ := json.Marshal(rec)
		raw, _ := json.Marshal(string(data))
		if err := b.change(raw, h); err != nil {
			t.Fatal(err)
		}
	}
	brc := start("track brc20_balances")
	token := map[string]any{"ticker": "test", "script_pubkey": "00", "address": "", "available": "10000000000000000.000000000000000001", "reserved": "0.2", "total": "10000000000000000.200000000000000001"}
	add(brc, 4, token)
	for _, r := range brc.Holders {
		if r.Total != token["total"] {
			t.Fatal(r)
		}
	}
	token["available"], token["reserved"], token["total"] = "0", "0", "0"
	add(brc, 5, token)
	token["script_pubkey"] = "01"
	add(brc, 6, token)
	if len(brc.Holders) != 2 || brc.Changes != 3 {
		t.Fatal(brc)
	}
	for _, r := range brc.Holders {
		if r.Total != "0" {
			t.Fatal(r)
		}
	}
	addr := start("ledger addresses")
	nullAmount, _ := json.Marshal(`{"address":"test","event":"create","value_sats":null}`)
	if err := addr.change(nullAmount, 9); err == nil || len(addr.Holders) != 0 {
		t.Fatal("missing amount treated as zero")
	}
	op := map[string]any{"address": "test", "event": "create", "value_sats": 100}
	add(addr, 10, op)
	op["event"] = "overwrite"
	add(addr, 11, op)
	for _, r := range addr.Holders {
		if r.Total != "0" || r.Changed != 11 {
			t.Fatal(r)
		}
	}
	mem := start("ledger outputs\nmemory a put vout value_sats")
	add(mem, 4, map[string]any{"vout": 0, "memory_applied": true, "memory_before": 0, "memory_after": "18446744073709551615"})
	add(mem, 5, map[string]any{"memory_applied": false})
	for _, r := range mem.Holders {
		if r.Total != "18446744073709551615" || r.Changed != 4 {
			t.Fatal(r)
		}
	}
}
