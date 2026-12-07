package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestBTrackSnapshotCustomAllocation(t *testing.T) {
	e := bTrackEntry{State: &bTrackStateSpec{Keyed: true, Ledger: true},
		Recipe: "blocks\nstate from 0\ningredient decoded_tx\nledger sat_ranges last first first\ncollect custom\nfilter event eq create\ncollect filtered"}
	got := e.snapshotChoices()
	if len(got) != 1 || got[0].Mode != "sat_ranges" || got[0].Name != "custom" {
		t.Fatal(got)
	}
}

func TestBTrackExplicitSnapshotBranches(t *testing.T) {
	t.Run("transaction", func(t *testing.T) { testBTrackSnapshotBranches(t, false) })
	t.Run("direct", func(t *testing.T) { testBTrackSnapshotBranches(t, true) })
}

func testBTrackSnapshotBranches(t *testing.T, direct bool) {
	e := bTrackEntry{Kind: "alchemy", State: &bTrackStateSpec{Keyed: true, Ledger: true}, Recipe: `blocks
state from 0
ingredient decoded_tx
outputs
collect created
remove_spent
collect live
branch created
derive_address
collect history
remove_spent
collect owners
field address
collect recipient
branch created
assign_ranges last first last
collect assigned
movements
collect hops
branch assigned
remove_spent
collect ranges
field ranges
collect intervals
branch owners
filter event eq create
collect filtered
branch live
field event
collect events
ingredient decoded_tx
inputs
collect spent`}
	if direct {
		e.Recipe = strings.ReplaceAll(e.Recipe, "ingredient decoded_tx\noutputs", "ingredient decoded_output")
		e.Recipe = strings.ReplaceAll(e.Recipe, "ingredient decoded_tx\ninputs", "ingredient decoded_input\ninputs")
	}
	want := []bSnapshotChoice{
		{"live", "utxo", ""}, {"owners", "addresses", ""}, {"recipient", "addresses", "address"},
		{"ranges", "sat_ranges", ""}, {"intervals", "sat_ranges", "ranges"},
	}
	if got := e.snapshotChoices(); !slices.Equal(got, want) {
		t.Fatalf("snapshots %v, want %v", got, want)
	}
	for _, name := range []string{"owners", "created", "live", "history", "recipient", "assigned", "ranges", "filtered", "events", "spent"} {
		choice, err := e.balanceChoice(name)
		if name == "owners" && (err != nil || choice.Mode != "addresses") || name != "owners" && err == nil {
			t.Fatal(name, choice, err)
		}
	}
	e.State.Origin = 1
	if len(e.snapshotChoices()) != 0 {
		t.Fatal("late start offered a snapshot")
	}
	if _, err := e.balanceChoice("owners"); err == nil {
		t.Fatal("late start offered a balance")
	}
}

func TestBTrackInvalidSnapshotPaths(t *testing.T) {
	for _, path := range []string{
		"decoded_input\nremove_spent", "decoded_tx\nremove_spent", "decoded_output\nledger utxo",
		"decoded_output\noutputs\nremove_spent", "decoded_output\nfilter value_sats ge 1\nremove_spent",
		"decoded_output\ncreation_status\nremove_spent", "decoded_output\nassign_ranges last last bad\nremove_spent",
		"decoded_output\nassign_ranges first first last\nmovements", "decoded_output\nderive_address",
	} {
		if got := bLiveOutputMode(strings.Split("ingredient "+path, "\n")); got != "" {
			t.Fatal(path, got)
		}
	}
	for _, path := range []string{
		"outputs\nassign_ranges last last invalid\nremove_spent",
		"ledger sat_ranges bad bad bad", "outputs\nremove_spent\nfield address",
		"outputs\nremove_spent\nfield ranges", "outputs\nfilter value_sats ge 1\nremove_spent",
		"outputs\nderive_address\nremove_spent\nfield txid\nfield address",
		"outputs\nremove_spent\ncollect ok\nbranch missing",
	} {
		e := bTrackEntry{State: &bTrackStateSpec{Keyed: true, Ledger: true}, Recipe: "blocks\nstate from 0\ningredient decoded_tx\n" + path + "\ncollect result"}
		if got := e.snapshotChoices(); len(got) > 0 {
			t.Fatal(path, got)
		}
	}
}

func TestBTrackSnapshotPages(t *testing.T) {
	ctx := context.Background()
	store := bStoreTestOpen(t, t.TempDir())
	tree, err := store.keyedTree(ctx, bEmptyTree)
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]json.RawMessage{"first/key": json.RawMessage("true"), "count/tx": json.RawMessage("2"), "commit/0": json.RawMessage(`{"other":true}`)}
	for i := 0; i < 4; i++ {
		txid := indexDigest(i)
		key := "coin/" + txid + ":0"
		changes[key] = json.RawMessage(fmt.Sprintf(`{"txid":"%s","vout":0,"outpoint":"%s:0","state":"unspent","address":"address-%d","ranges":[[2,3]],"value_sats":1}`, txid, txid, i))
	}
	root, err := applyTrackKeys(tree, changes)
	if err != nil {
		t.Fatal(err)
	}
	c := bSnapshotChoice{"coins", "addresses", "address"}
	unit := indexDigest("unit")
	seen := map[string]bool{}
	cursor := ""
	for i := 0; i < 5; i++ {
		after, err := bSnapshotAfter(unit, c.Name, cursor)
		if err != nil {
			t.Fatal(err)
		}
		page, err := store.snapshotPage(ctx, root, unit, c, after, 1)
		if err != nil || len(page.Coins) > 1 {
			t.Fatal(page, err)
		}
		for _, coin := range page.Coins {
			address := string(coin["address"])
			if address == "" || len(coin) != 1 || seen[address] {
				t.Fatal(coin)
			}
			seen[address] = true
		}
		cursor = page.Next
		if cursor == "" {
			break
		}
		if _, err := bSnapshotAfter("other", c.Name, cursor); err == nil {
			t.Fatal("accepted stale cursor")
		}
	}
	if len(seen) != 4 || cursor != "" {
		t.Fatal(seen, cursor)
	}
}

func TestBTrackSnapshotSelectedCheckpoint(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	installBlockOneHeader063(t, a)
	const recipe = `blocks
state from 0
ingredient decoded_tx
ledger utxo
collect unspent
ingredient decoded_tx
ledger sat_ranges
collect ranges
ingredient decoded_tx
ledger addresses
field address
collect destinations`
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "snapshots-test", Title: "Snapshots", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, t blockTarget, _ string) (blockView, error) { return blocks[t.Height], nil }
	z, one := int64(0), int64(1)
	req := indexRunRequest{In: &z, Out: &one, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	if done := waitRun(t, a); done.Run.State != "complete" {
		t.Fatal(done.Run)
	}
	a.indexRunSourceBlock = nil
	for _, name := range []string{"unspent", "ranges", "destinations", "unknown"} {
		w := indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?height=1&index="+e.ID+"&revision="+e.Revision+"&snapshot="+name, "")
		if name == "unknown" {
			if w.Code != 400 {
				t.Fatal(w.Code, w.Body.String())
			}
			continue
		}
		var got struct{ Page bSnapshotPage }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Page.Coins) != 1 {
			t.Fatal(w.Code, w.Body.String())
		}
		record := got.Page.Coins[0]
		if name == "destinations" && (len(record) != 1 || record["address"] == nil) || name == "ranges" && string(record["ranges"]) != "[[5000000000,10000000000]]" || name == "unspent" && (record["address"] != nil || record["ranges"] != nil || string(record["value_sats"]) != "5000000000") {
			t.Fatal(name, w.Body.String())
		}
	}
}
