package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBSnapshotProofBindings(t *testing.T) {
	s := bStoreTestOpen(t, t.TempDir())
	hash, unit := indexDigest("selected"), indexDigest("unit")
	cursor := bSnapshotCursor(unit, "live", indexDigest("last"))
	proof := signBSnapshotPage(s, 10, hash, unit, "table/live", cursor)
	if got, err := openBSnapshotPage(s, 10, hash, unit, "table/live", proof); err != nil || got != cursor {
		t.Fatal(got, err)
	}
	other := *s
	other.revision = indexDigest("other")
	expired := "1." + bSnapshotPageMAC(s, 10, hash, unit, "table/live", "1", cursor) + "." + cursor
	for _, tc := range []struct {
		s                          *bTrackStore
		h                          int64
		hash, unit, purpose, token string
	}{
		{s, 10, hash, unit, "table/live", cursor},
		{s, 10, hash, unit, "table/live", expired},
		{s, 10, hash, unit, "table/live", proof + "1"},
		{s, 10, hash, unit, "sat-position/5", proof},
		{s, 10, hash, indexDigest("changed"), "table/live", proof},
		{s, 10, indexDigest("fork"), unit, "table/live", proof},
		{s, 11, hash, unit, "table/live", proof},
		{&other, 10, hash, unit, "table/live", proof},
	} {
		if _, err := openBSnapshotPage(tc.s, tc.h, tc.hash, tc.unit, tc.purpose, tc.token); err == nil {
			t.Fatal("untrusted continuation accepted", tc)
		}
	}
}

// Build the first two ledger checkpoints from real blocks. Extend the
// checkpoint synthetically to test a view whose immediate parent is sound
// even if a more distant ancestor is no longer available or was replaced.
func TestBSatAndTXIOHistoryProof(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	installBlockOneHeader063(t, a)
	tip := blockView{Height: 2}
	installRunProtocolHeader(t, a, &tip)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "sat-prefix-proof", Title: "Sat prefix", Recipe: "blocks\nstate from 0\ningredient decoded_tx\ncollect transactions\ningredient decoded_tx\nledger utxo\ncollect live\ningredient decoded_tx\nledger sat_ranges\ncollect ranges"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	var genesis []byte
	var r bTrackResult
	for _, h := range []int64{0, 1} {
		prior, err := a.bTrackPrior(ctx, s, e, h)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := a.evaluateBTrackFrom(ctx, e, blocks[h], prior)
		if err != nil {
			t.Fatal(err)
		}
		unit, err := s.Publish(ctx, h, blocks[h].Hash, payload, bStoreTestGuard)
		if err != nil {
			t.Fatal(err)
		}
		if h == 0 {
			genesis = payload
			continue
		}
		if err = json.Unmarshal(payload, &r); err != nil {
			t.Fatal(err)
		}
		r.Checkpoint.ParentHash, r.Checkpoint.ParentUnit = r.Hash, unit
	}
	r.Height, r.Hash = 2, tip.Hash
	tree, err := s.keyedTree(ctx, r.Checkpoint.Root)
	if err != nil {
		t.Fatal(err)
	}
	r.Checkpoint.Root, err = applyTrackKeys(tree, map[string]json.RawMessage{"extra/a": json.RawMessage("1"), "extra/b": json.RawMessage("1")})
	if err != nil {
		t.Fatal(err)
	}
	id := indexDigest("synthetic coinbase")
	r.Transactions[0].ID = id
	r.Rows = r.Rows[:1]
	if string(r.Rows[0].Fields["bottle"]) != `"transactions"` {
		t.Fatal("missing decoded tx fixture")
	}
	row := r.Rows[0].Fields
	row["height"], row["from_height"] = json.RawMessage("2"), json.RawMessage("2")
	row["block_hash"], _ = json.Marshal(r.Hash)
	row["txid"], _ = json.Marshal(id)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(ctx, 2, r.Hash, raw, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	point := blocks[1].Transactions[0].TxID + ":0"
	check := func(code int) {
		t.Helper()
		got := txioTestQuery(t, a, e, "from=2&to=2&outpoint="+point, code)
		if code == 200 && got.State != "unspent" {
			t.Fatal(got)
		}
		for _, query := range []string{"sat=5000000000", "outpoint=" + point + "&offset=0"} {
			w := indexInterfaceCall(http.HandlerFunc(a.handleBSatPosition), "GET", "/api/v1/index/sat-position?recipe="+e.ID+"&revision="+e.Revision+"&height=2&"+query, "")
			if w.Code != code || strings.Contains(w.Body.String(), `"state":"found"`) != (code == 200) {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
	check(200)
	q := bSatRequest{Height: 2, Sat: 0}
	page, err := a.bSatPositionPage(ctx, e, q, 1)
	if err != nil || page.State != "continue" || page.Next == "" {
		t.Fatal(page, err)
	}
	idx, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	first := idx.Slots[0]
	idx.Slots[0] = nil
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	check(409)
	// An issued cursor can finish its original verified snapshot, without
	// re-reading older payloads. A fabricated checksum cannot start a new one.
	q.Cursor = page.Next
	if _, err = a.bSatPositionPage(ctx, e, q, 1); err != nil {
		t.Fatal(err)
	}
	q.Cursor = bSnapshotCursor(page.Unit, "sat-position/0", indexDigest("fabricated"))
	if _, err = a.bSatPositionPage(ctx, e, q, 1); err == nil {
		t.Fatal("accepted client-only cursor")
	}
	idx.Slots[0] = first
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	check(200)
	if err = s.writeSlot(ctx, 0, first.Offset, []byte("!"), false); err != nil {
		t.Fatal(err)
	}
	check(409)
	alternate := append(genesis, ' ')
	if err = s.writeSlot(ctx, 0, idx.End, alternate, true); err != nil {
		t.Fatal(err)
	}
	first.Offset, first.Length, first.Unit, first.Receipt = idx.End, int64(len(alternate)), recipeStoreHash(alternate), ""
	idx.End += first.Length
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	check(409)
}

func TestBTableFirstPageProof(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	installBlockOneHeader063(t, a)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "table-first", Title: "Front", Recipe: "blocks\nstate from 0\ningredient decoded_tx\nledger utxo\ncollect live\ningredient decoded_tx\nledger addresses\ncollect addresses"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := s.keyedTree(ctx, bEmptyTree)
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]json.RawMessage{}
	for i := 0; i < 2; i++ {
		txid := indexDigest(i)
		point := txid + ":0"
		changes["coin/"+point], _ = json.Marshal(map[string]any{"txid": txid, "vout": 0, "outpoint": point, "state": "unspent", "value_sats": i + 1})
	}
	root, err := applyTrackKeys(tree, changes)
	if err != nil {
		t.Fatal(err)
	}
	cp := &bTrackCheckpoint{Root: bEmptyTree, Values: map[string]uint64{}}
	for _, name := range e.State.Slots {
		cp.Values[name] = 0
	}
	for _, h := range []int64{0, 1} {
		if h == 1 {
			cp.Root = root
		}
		raw, err := json.Marshal(bTrackResult{Height: h, Hash: blocks[h].Hash, Index: e.ID, Revision: e.Revision, Kind: e.Kind, Schema: e.Schema, Rows: []bTrackRow{}, Checkpoint: cp})
		if err != nil {
			t.Fatal(err)
		}
		unit, err := s.Publish(ctx, h, blocks[h].Hash, raw, bStoreTestGuard)
		if err != nil {
			t.Fatal(err)
		}
		cp.ParentHash, cp.ParentUnit = blocks[h].Hash, unit
	}
	type reply struct {
		First string `json:"first_cursor"`
		Page  bSnapshotPage
	}
	call := func(name, token string, status int) reply {
		t.Helper()
		url := "/api/v1/index/browser?height=1&index=" + e.ID + "&revision=" + e.Revision + "&snapshot=" + name + "&limit=1"
		if token != "" {
			url += "&cursor=" + token
		}
		w := indexInterfaceCall(http.HandlerFunc(a.handleBTrackBrowser), "GET", url, "")
		var result reply
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		if status == 200 && (result.First == "" || len(result.Page.Coins) != 1) {
			t.Fatal(w.Body.String())
		}
		return result
	}
	first := call("live", "", 200)
	if first.Page.Next == "" {
		t.Fatal("missing next page")
	}
	call("live", bSnapshotFirstPage, 400)
	call("live", first.First+"x", 400)
	call("addresses", first.First, 400)
	// The signature is authentic, but a changed expiry must not be renewed.
	signAt := func(expiry string) string {
		return expiry + "." + bSnapshotPageMAC(s, 1, cp.ParentHash, cp.ParentUnit, "table/live", expiry, bSnapshotFirstPage) + "." + bSnapshotFirstPage
	}
	call("live", signAt("1"), 400)
	shorter := signAt(strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
	reused := call("live", shorter, 200)
	if reused.First != shorter || call("live", reused.Page.Next, 200).First != shorter {
		t.Fatal("pagination extended proof lifetime")
	}
	// A gap after the first read is observable by a fresh lookup. Both
	// directions of the existing immutable view remain usable until expiry.
	idx, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	idx.Slots[0] = nil
	if err = s.commitIndex(idx); err != nil {
		t.Fatal(err)
	}
	call("live", "", 409)
	second := call("live", first.Page.Next, 200)
	back := call("live", second.First, 200)
	point := func(r reply) string { return string(r.Page.Coins[0]["outpoint"]) }
	if point(first) == point(second) || point(first) != point(back) || back.Page.Next != first.Page.Next || first.First != second.First {
		t.Fatal(first, second, back)
	}
}
