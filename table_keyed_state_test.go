package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// These are external imports. No installed program, UTXO adapter, prebuilt
// Transactions or family-specific balance table is used to build the result.
func publicRecipe(t *testing.T, name string) streamDefinition {
	t.Helper()
	raw, e := os.ReadFile("examples/rc11-keyed-" + name + ".json")
	if e != nil {
		t.Fatal(e)
	}
	var m streamManifest
	if e = json.Unmarshal(raw, &m); e != nil {
		t.Fatal(e)
	}
	prog, e := compileIndex(m.Definition)
	if e != nil {
		t.Fatal(e)
	}
	if m.Revision != prog.hash || m.Contract != indexV1Contract || !prog.stateful() || prog.id != keyedTrack {
		t.Fatal("stale external recipe", name, prog.hash)
	}
	return m.Definition
}

func recipePlay(t *testing.T, a *app, h http.Handler, c streamCard, end int64, live bool) fieldRunTrack {
	t.Helper()
	tr := fieldRunTrack{ID: c.ID, Recipe: c.Revision, To: end, Follow: live, Amounts: c.ID == coinTrack, Scripts: c.ID == coinTrack}
	streamCall(t, h, "", streamQuery{Action: "review", ID: c.ID, Revision: c.Revision, Track: &tr}, 200, &tr)
	streamCall(t, h, "/run", fieldRunRequest{Action: "start", Previous: a.recipeRun.snapshot().ID, Tracks: []fieldRunTrack{tr}}, 200, nil)
	if !live {
		streamWait(t, a, "complete")
	}
	return tr
}
func recipeStatus(t *testing.T, h http.Handler, c streamCard) keyedReport {
	t.Helper()
	var r keyedReport
	streamCall(t, h, "", streamQuery{Action: "status", ID: c.ID, Revision: c.Revision}, 200, &r)
	return r
}
func recipeResize(t *testing.T, h http.Handler, c streamCard, review string, depth, discard, status int) keyedReport {
	t.Helper()
	q := stateUndoRequest{Depth: &depth, Discard: &discard, Review: review, Disable: depth == 0}
	var r keyedReport
	streamCall(t, h, "", streamQuery{Action: "undo", ID: c.ID, Revision: c.Revision, Undo: &q}, status, &r)
	return r
}
func recipeLookup(t *testing.T, h http.Handler, c streamCard, point keyedQuery) keyedReport {
	t.Helper()
	var r keyedReport
	streamCall(t, h, "", streamQuery{Action: "lookup", ID: c.ID, Revision: c.Revision, Point: &point}, 200, &r)
	return r
}
func readKeyedRows(t *testing.T, h http.Handler, c streamCard) map[string]keyedEntry {
	t.Helper()
	out := map[string]keyedEntry{}
	q := keyedQuery{}
	for {
		r := recipeLookup(t, h, c, q)
		if r.State != "ready" || !r.Current || len(r.Entries) > 25 {
			t.Fatal(r.State, r.Current)
		}
		for _, e := range r.Entries {
			if _, dup := out[e.Key]; dup {
				t.Fatal("duplicate key")
			}
			out[e.Key] = e
		}
		if r.Next == "" {
			if uint64(len(out)) != r.Rows {
				t.Fatal("wrong page count")
			}
			return out
		}
		q = keyedQuery{After: r.Next, Revision: r.Revision}
	}
}

func TestKeyedExternalUnspentParity(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	b, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	coin := streamSave(t, h, publicRecipe(t, "unspent"))
	if coin.KeyType != "outpoint" || !coin.Stateful {
		t.Fatal(coin)
	}
	ready := recipeStatus(t, h, coin)
	if ready.UndoLimit != 288 || ready.Depth != 0 || ready.UndoReview == "" {
		t.Fatal(ready)
	}
	changed := recipeResize(t, h, coin, ready.UndoReview, 6, 0, 200)
	if changed.UndoLimit != 6 {
		t.Fatal(changed)
	}
	recipePlay(t, a, h, coin, 170, false)
	got := readKeyedRows(t, h, coin)
	original := recipeStatus(t, h, coin)
	if original.Height != 170 || original.Rows != 171 || original.Sum != "850000000000" || original.Depth != 6 || original.Earliest != 164 {
		t.Fatal(original)
	}
	// The custom owner has its own prefix. Native history and membership
	// must still be empty even though the underlying files are shared.
	p := windowPin(t, a)
	directory, readErr := p.transactionBook()
	if readErr != nil || len(directory.States) != 1 || directory.States[0].Recipe != coin.Revision || len(directory.Ranges) != 0 || len(directory.Columns) != 0 || len(directory.Spends.Pieces) != 0 {
		t.Fatal("unexpected native results", readErr)
	}
	if e := p.readCoins(t.Context(), func(d *tableStateDB, h stateHead) error {
		if d != nil || h.Revision != "" {
			t.Fatal("custom data leaked into Chain State")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	tracks := []string{locatorSpenders, transactionsValue, transactionsScript}
	buildOutputTracks(t, a, 170, tracks...)
	compare := func() {
		t.Helper()
		user := recipeStatus(t, h, coin)
		built := currentReply(t, h, "")
		if !user.Current || !built.Current || built.Total == nil || user.Height != built.Height || user.Hash != built.Hash || user.Rows != built.Rows || user.Sum != fmt.Sprint(*built.Total) || built.UndoLimit != 288 {
			t.Fatal(user, built)
		}
		q := chainStateQuery{}
		n := 0
		for {
			page := chainStateReply(t, h, q)
			if page.Page == nil {
				t.Fatal(page)
			}
			for _, row := range page.Page.Entries {
				key := fmt.Sprintf("%s:%d", row.TxID, row.Vout)
				x, ok := got[key]
				if !ok || int64(x.Height) != row.Height || int(x.Tx) != row.Tx || row.Amount == nil || x.Value != fmt.Sprint(*row.Amount) || row.Script == nil || x.Data != *row.Script {
					t.Fatalf("row mismatch at %s, %+v %+v", key, row, x)
				}
				n++
			}
			if page.Page.Next == "" {
				break
			}
			q = chainStateQuery{After: page.Page.Next, Revision: page.Revision}
		}
		if n != len(got) {
			t.Fatal(n, len(got))
		}
	}
	compare()
	detached := filepath.Join(a.dataDir, "offline")
	src := filepath.Join(a.dataDir, "indexes", "sources")
	if e = os.Rename(src, detached); e != nil {
		t.Fatal(e)
	}
	streamReopen(t, a)
	got = readKeyedRows(t, h, coin)
	compare()
	fieldHeaders(t, a, b, 164)
	if r := recipeStatus(t, h, coin); r.State != "recovery" || r.RecoverTo == nil || *r.RecoverTo != 164 || r.UndoReview != "" || r.Sum != "" {
		t.Fatal(r)
	}
	recipeResize(t, h, coin, original.UndoReview, 0, 6, 409)
	recipePlay(t, a, h, coin, 164, false)
	buildOutputTracks(t, a, 164, tracks...)
	got = readKeyedRows(t, h, coin)
	compare()
	streamReopen(t, a)
	if r := recipeStatus(t, h, coin); r.Height != 164 || r.Depth != 0 || r.Rows != 164 || r.Sum != "820000000000" {
		t.Fatal(r)
	}
	if e = os.Rename(detached, src); e != nil {
		t.Fatal(e)
	}
	fieldHeaders(t, a, b, 170)
	recipePlay(t, a, h, coin, 170, false)
	buildOutputTracks(t, a, 170, tracks...)
	got = readKeyedRows(t, h, coin)
	compare()
	if x := recipeStatus(t, h, coin); x.Revision != original.Revision {
		t.Fatal("replay did not reproduce recipe state")
	}
}
func TestKeyedFirstTouchAndBalances(t *testing.T) {
	_, _, blocks := readyFixture(t, 170)
	for _, remove := range []bool{false, true} {
		def := publicRecipe(t, "totals")
		def.Fields["output_key"] = "18446744073709551615"
		if remove {
			def.Fields["output_action"] = "IF(height == 170 && tx_index == 1 && output_index == 1, erase, write)"
		}
		prog, e := compileIndex(def)
		if e != nil {
			t.Fatal(e)
		}
		db := stateMemory(t)
		persist := func(h stateHead, to int64) stateHead {
			b, e := newStateBatch(db, h, prog.keyedPolicy(1))
			if e != nil {
				t.Fatal(e)
			}
			b.program = prog
			for i := h.tip().Height + 1; i <= to; i++ {
				view := stateViewTest(t, blocks, i)
				s, e := b.stateProjection(t.Context(), view)
				if e != nil {
					t.Fatal(e)
				}
				if e = projectTableRows(t.Context(), view, s); e != nil {
					t.Fatal(e)
				}
			}
			return stateCommitTest(t, db, b)
		}
		h := persist(stateHead{}, 169)
		head := persist(h, 170)
		if !remove && (head.tip().Total != 855000000000 || head.tip().Rows != 1) || remove && (head.tip().Total != 0 || head.tip().Rows != 0) {
			t.Fatal(head.tip())
		}
		b, e := newStateBatch(db, head, head.Policy)
		if e != nil {
			t.Fatal(e)
		}
		if e = b.rewind(t.Context()); e != nil {
			t.Fatal(e)
		}
		if b.head.tip() != h.tip() {
			t.Fatal("wrong balance checkpoint")
		}
		if e = b.rewind(t.Context()); !errors.Is(e, errStateBranch) {
			t.Fatal("exceeded selected depth", e)
		}
		k := numericStateKey(^uint64(0))
		data, e := b.read(k)
		if e != nil {
			t.Fatal(e)
		}
		record, e := decodeKeyed(data, 169)
		if e != nil || record.value != 845000000000 || record.height != 169 {
			t.Fatal(record, e)
		}
		bad, e := db.Get(undoKey(170), nil)
		if e != nil {
			t.Fatal(e)
		}
		bad[len(bad)-1] ^= 1
		if e = db.Put(undoKey(170), bad, nil); e != nil {
			t.Fatal(e)
		}
		b, e = newStateBatch(db, head, head.Policy)
		if e != nil {
			t.Fatal(e)
		}
		if e = b.rewind(t.Context()); !errors.Is(e, errStateData) || len(b.dirty) != 0 || b.head.tip() != head.tip() {
			t.Fatal("corrupt recovery applied")
		}
	}
}

func TestKeyedLiveLimitAndIsolation(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	b, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	fieldHeaders(t, a, b, 169)
	x := publicRecipe(t, "totals")
	x.Fields["output_key"] = "0"
	x.Fields["output_value"] = "IF(height == 169, 0, old_value + value_sats)"
	owner := streamSave(t, h, x)
	second := streamSave(t, h, publicRecipe(t, "unspent"))
	loc := streamSave(t, h, editIndex(locatorOutputs))
	if loc.Stateful || owner.KeyType != "number" {
		t.Fatal("incorrect recovery classification")
	}
	first := recipeStatus(t, h, owner)
	other := recipeStatus(t, h, second)
	if first.UndoReview == other.UndoReview {
		t.Fatal("shared reviews")
	}
	recipeResize(t, h, loc, first.UndoReview, 1, 0, 409)
	recipeResize(t, h, second, first.UndoReview, 1, 0, 409)
	recipeResize(t, h, owner, currentReply(t, h, "").UndoReview, 1, 0, 409)
	recipePlay(t, a, h, owner, 169, true)
	streamWait(t, a, "following")
	k := "0"
	row := recipeLookup(t, h, owner, keyedQuery{Number: &k})
	if len(row.Entries) != 1 || row.Entries[0].Value != "0" || row.Sum != "0" {
		t.Fatal("zero treated as missing", row)
	}
	tip := recipeStatus(t, h, owner)
	if tip.Height != 169 || tip.Depth != 169 {
		t.Fatal(tip)
	}
	recipeResize(t, h, owner, tip.UndoReview, 2, 166, 409)
	old := recipeResize(t, h, owner, tip.UndoReview, 2, 167, 200)
	if old.Depth != 2 || old.UndoLimit != 2 {
		t.Fatal(old)
	}
	// A different revision must never borrow the first writer.
	r := recipeResize(t, h, second, other.UndoReview, 11, 0, 200)
	if r.State != "empty" || r.UndoLimit != 11 || recipeStatus(t, h, owner).UndoLimit != 2 {
		t.Fatal(r)
	}
	fieldHeaders(t, a, b, 170)
	for end := time.Now().Add(15 * time.Second); ; {
		tip = recipeStatus(t, h, owner)
		if tip.Height == 170 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("live update did not arrive", a.recipeRun.snapshot())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tip.Sum != "10000000000" || tip.Depth != 2 || tip.Earliest != 168 {
		t.Fatal(tip)
	}
	recipeResize(t, h, owner, old.UndoReview, 0, 2, 409)
	more := recipeResize(t, h, owner, tip.UndoReview, 4096, 0, 200)
	if more.Depth != 2 || more.Earliest != 168 {
		t.Fatal("fake history", more)
	}
	streamReopen(t, a)
	streamWait(t, a, "following")
	if recipeStatus(t, h, owner).UndoLimit != 4096 {
		t.Fatal("lost limit")
	}
	off := recipeResize(t, h, owner, more.UndoReview, 0, 2, 200)
	if off.Depth != 0 || off.Sum != tip.Sum || off.Rows != tip.Rows || off.Earliest != 170 {
		t.Fatal(off)
	}
	if currentReply(t, h, "").UndoLimit != 288 || recipeStatus(t, h, second).UndoLimit != 11 {
		t.Fatal("cross-index write")
	}
	if _, e = hex.DecodeString(off.Hash); e != nil {
		t.Fatal(e)
	}
	bad := strconv.FormatUint(^uint64(0), 10) + "1"
	streamCall(t, h, "", streamQuery{Action: "lookup", ID: owner.ID, Revision: owner.Revision, Point: &keyedQuery{Number: &bad}}, 409, nil)
}

func TestRecipeUndoCopiedMembership(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	d := editIndex(coinTrack)
	d.Name = "Independent member list"
	c := streamSave(t, h, d)
	if !c.Stateful || c.ID != coinTrack {
		t.Fatal(c.ID)
	}
	first := recipeStatus(t, h, c)
	if first.UndoLimit != 288 || first.UndoReview == "" {
		t.Fatal(first)
	}
	tr := fieldRunTrack{ID: c.ID, Recipe: c.Revision, Amounts: true, Scripts: true, To: 170}
	streamCall(t, h, "", streamQuery{Action: "review", ID: c.ID, Revision: c.Revision, Track: &tr}, 200, &tr)
	empty := recipeResize(t, h, c, first.UndoReview, 8, 0, 200)
	if empty.State != "empty" || empty.Revision == "" || empty.UndoLimit != 8 || empty.UndoReview == first.UndoReview {
		t.Fatal(empty)
	}
	// No stale review can start a user job with a silent depth change.
	streamCall(t, h, "/run", fieldRunRequest{Action: "start", Previous: a.recipeRun.snapshot().ID, Tracks: []fieldRunTrack{tr}}, 409, nil)
	streamCall(t, h, "", streamQuery{Action: "review", ID: c.ID, Revision: c.Revision, Track: &tr}, 409, nil)
	recipePlay(t, a, h, c, 170, false)
	captured := recipeStatus(t, h, c)
	if captured.State != "ready" || captured.Depth != 8 || captured.Earliest != 162 || captured.Total == nil || *captured.Total != 850000000000 || captured.Rows != 171 || !captured.Scripts {
		t.Fatal(captured)
	}
	for _, point := range []struct{ limit, drop, count int }{{7, 1, 7}, {99, 0, 7}, {0, 7, 0}, {288, 0, 0}} {
		next := recipeResize(t, h, c, captured.UndoReview, point.limit, point.drop, 200)
		if next.Rows != captured.Rows || next.Total == nil || *next.Total != *captured.Total || next.Depth != int64(point.count) || next.UndoLimit != point.limit || next.Hash != captured.Hash {
			t.Fatal(next)
		}
		captured = next
	}
	main := currentReply(t, h, "")
	if main.State != "empty" || main.UndoLimit != 288 {
		t.Fatal(main)
	}
}

func TestKeyedValidationAndFailedWrite(t *testing.T) {
	for _, bad := range []map[string]string{
		{}, {"input_action": "write"}, {"output_key": "0"},
		{"input_key": "OUTPOINT(txid, 0)", "input_action": "skip"},
		{"output_key": "0", "output_action": "write", "input_key": "OUTPOINT(previous_txid, 1)", "input_action": "erase"},
		{"output_key": "old_value", "output_action": "skip"},
		{"output_key": "0", "output_action": "write", "output_price": "1"},
		{"output_key": "0", "output_action": "write", "input_value": "2"},
		{"output_key": "0", "output_action": "write", "tx_check": "exists"},
	} {
		d := publicRecipe(t, "totals")
		d.Fields = bad
		if _, err := compileIndex(d); err == nil {
			t.Fatalf("accepted invalid fields %v", bad)
		}
	}
	_, _, blocks := readyFixture(t, 170)
	for field, formula := range map[string]string{
		"block_check": "height != 2", "tx_check": "height != 2",
		"output_value":  "IF(height == 2, 18446744073709551615 + height, 2)",
		"output_action": "IF(height == 2, 77, write)", "output_length": "IF(height == 2, 1048576, 0)",
	} {
		d := publicRecipe(t, "totals")
		d.Fields[field] = formula
		prog, err := compileIndex(d)
		if err != nil {
			t.Fatal(field, err)
		}
		db := stateMemory(t)
		var h stateHead
		for i := int64(0); i <= 2; i++ {
			b, err := newStateBatch(db, h, prog.keyedPolicy(288))
			if err != nil {
				t.Fatal(err)
			}
			b.program = prog
			v := stateViewTest(t, blocks, i)
			s, err := b.stateProjection(t.Context(), v)
			if err == nil {
				err = projectTableRows(t.Context(), v, s)
			}
			if i < 2 {
				if err != nil {
					t.Fatal(field, i, err)
				}
				h = stateCommitTest(t, db, b)
				continue
			}
			if err == nil {
				t.Fatal(field, "expected failure")
			}
			if _, err = b.encode(t.Context()); err == nil {
				t.Fatal("partial block published", field)
			}
			actual, err := readStateHead(db)
			if err != nil || actual.Revision != h.Revision || actual.tip().Height != 1 {
				t.Fatal(field, err)
			}
		}
	}
}

func TestKeyedNumbersAndPaging(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	d := publicRecipe(t, "totals")
	// Sort eight-byte numeric keys inside the range of five-byte frame
	// markers. The first value also exceeds JavaScript's safe integer limit.
	d.Fields["output_key"] = "0x6600000000000000 + height * 16777216"
	d.Fields["output_value"] = "IF(height == 1, 9007199254740993, 0)"
	c := streamSave(t, h, d)
	recipePlay(t, a, h, c, 170, false)
	streamReopen(t, a)
	result := recipeStatus(t, h, c)
	if result.Sum != "9007199254740993" || result.Rows != 170 || result.Depth != 170 {
		t.Fatal(result)
	}
	page := recipeLookup(t, h, c, keyedQuery{})
	if page.Next == "" || len(page.Entries) != chainStatePageSize {
		t.Fatal("short first page")
	}
	key := strconv.FormatUint(0x6600000001000000, 10)
	item := recipeLookup(t, h, c, keyedQuery{Number: &key})
	if len(item.Entries) != 1 || item.Entries[0].Value != result.Sum || item.Entries[0].Key != key {
		t.Fatal(item)
	}
	r := recipeResize(t, h, c, result.UndoReview, 7, 163, 200)
	if r.Sum != result.Sum || r.Depth != 7 || r.Revision == page.Revision {
		t.Fatal(r)
	}
	for _, point := range []keyedQuery{{After: page.Next, Revision: page.Revision}, {After: page.Next}, {Revision: r.Revision}, {After: "0011", Revision: r.Revision}} {
		streamCall(t, h, "", streamQuery{Action: "lookup", ID: c.ID, Revision: c.Revision, Point: &point}, 409, nil)
	}
	rows := readKeyedRows(t, h, c)
	if len(rows) != 170 || rows[key].Value != result.Sum {
		t.Fatal("wrong keys after resizing")
	}
}
