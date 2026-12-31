package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func streamCall(t *testing.T, h http.Handler, suffix string, q any, want int, dst any) {
	t.Helper()
	method, body := "GET", ""
	if q != nil {
		data, e := json.Marshal(q)
		if e != nil {
			t.Fatal(e)
		}
		method, body = "POST", string(data)
	}
	w := indexInterfaceCall(h, method, streamRoute+suffix, body)
	if w.Code != want {
		t.Fatalf("stream %s: %d, want %d. %s", suffix, w.Code, want, w.Body.String())
	}
	if dst != nil {
		if e := json.Unmarshal(w.Body.Bytes(), dst); e != nil {
			t.Fatal(e)
		}
	}
}
func streamSave(t *testing.T, h http.Handler, d streamDefinition) streamCard {
	t.Helper()
	var c streamCard
	q := streamQuery{Action: "check", Definition: &d}
	streamCall(t, h, "", q, 200, &c)
	matches := strings.Contains(c.Path, "/"+copyDirectory+"/"+revisionFolder(c.Revision)+"/")
	if isLocator(c.ID) {
		matches = strings.HasSuffix(c.Path, "/"+transactionsDirectory+"/ranges")
	}
	if c.Reviewed || !matches || !recipeStoreHashValid(c.Contract) {
		t.Fatal("bad copy", c)
	}
	q.Action = "save"
	q.ID = c.ID
	q.Revision = c.Revision
	streamCall(t, h, "", q, 200, &c)
	return c
}
func streamWait(t *testing.T, a *app, state string) *fieldRunView {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		v := a.recipeRun.snapshot()
		if v.State == state {
			return v
		}
		if v.State == "error" {
			t.Fatalf("stream error: %+v", v)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("recipe timeout", a.recipeRun.snapshot())
	return nil
}
func streamReopen(t *testing.T, a *app) {
	t.Helper()
	a.closeFieldRun()
	s := newTableSegments(a)
	a.fieldRun = fieldRunController{service: s}
	a.recipeRun = fieldRunController{service: s}
	a.restoreFieldRun()
}
func TestRC11PreviewLocalRows(t *testing.T) {
	a, _, raw := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, raw, -1)
	for _, tc := range []struct {
		id, kind  string
		child     int
		key, want string
	}{
		{locatorTransactions, "transactions", 0, "Formula byte", "215"},
		{locatorInputs, "inputs", 0, "Formula byte", "220"},
		{locatorOutputs, "outputs", 1, "Formula byte", "410"},
		{locatorSpenders, "inputs", 0, "Spending tx", "1"},
		{coinTrack, "inputs", 0, "Use input", "true"},
		{coinTrack, "outputs", 1, "Value formula", "4000000000 sats"},
	} {
		d := editIndex(tc.id)
		q := streamQuery{Action: "preview", Definition: &d, Example: &indexExample{Height: 170, Tx: 1, Rows: tc.kind, Child: tc.child}}
		var z indexPreview
		streamCall(t, h, "", q, 200, &z)
		if z.Revision != reviewedPrograms[tc.id].hash || !slices.Contains(z.Fields, [2]string{tc.key, tc.want}) {
			t.Fatal(tc, z)
		}
		if tc.id == locatorOutputs {
			d.Fields["start"] += " + 8"
			streamCall(t, h, "", q, 200, &z)
			if !slices.Contains(z.Fields, [2]string{"Formula byte", "418"}) {
				t.Fatal(z)
			}
		}
		q.Example.Tx = 99
		streamCall(t, h, "", q, 409, nil)
	}
	var lib streamLibrary
	streamCall(t, h, "", nil, 200, &lib)
	if len(lib.Programs) != 5 || a.recipeRun.snapshot().State != "idle" {
		t.Fatal("preview started work")
	}
	if _, e := os.Stat(filepath.Join(a.dataDir, timelineNamespace, tableFieldDirectory, copyDirectory)); !os.IsNotExist(e) {
		t.Fatal("wrote a recipe")
	}
}

func TestRC11RecipeSharedRunAndRestart(t *testing.T) {
	a, _, raw := readyFixture(t, 170)
	mux := fieldTest(t, a)
	stateFillSources(t, a, raw, -1)
	ctx := t.Context()
	var lib streamLibrary
	streamCall(t, mux, "", nil, 200, &lib)
	if lib.Columns.ID != "outputs" || lib.Columns.Revision != outputColumnProgram.hash || lib.Columns.Definition.Fields["script_length"] != "SCRIPT_BYTES(output_start)" {
		t.Fatal("missing output formulas", lib.Columns)
	}
	if len(lib.Programs) != 5 || lib.Tip != 170 || lib.Contract != indexV1Contract || len(lib.Layout.Functions) != 8 {
		t.Fatal("library incomplete", lib.Tip, len(lib.Programs))
	}
	primary, copies := fieldRunRequest{Action: "start"}, fieldRunRequest{Action: "start"}
	saved := map[string]string{}
	for _, c := range lib.Programs {
		if !c.Reviewed || c.Definition.Name == "" || strings.Contains(c.Path, "recipes-v1") {
			t.Fatal(c)
		}
		tr := fieldSelect(t, a, c.ID, 0, 170, true)
		if c.ID == coinTrack {
			tr.Amounts, tr.Scripts = true, true
		}
		if c.ID == coinTrack {
			// The reviewed state recipe now runs as the secondary over
			// Transactions. A user copy retains its own record policy.
			for _, id := range []string{transactionsValue, transactionsScript} {
				primary.Tracks = append(primary.Tracks, fieldSelect(t, a, id, 0, 170, true))
			}
		} else {
			primary.Tracks = append(primary.Tracks, tr)
		}
		d := c.Definition
		d.Name = "User " + d.Name
		s := streamSave(t, mux, d)
		saved[c.ID] = s.Revision
		tr.Recipe = s.Revision
		tr.FromHash = ""
		tr.ToHash = ""
		streamCall(t, mux, "", streamQuery{Action: "review", Track: &tr, ID: c.ID, Revision: s.Revision}, 200, &tr)
		copies.Tracks = append(copies.Tracks, tr)
	}
	fieldPost(t, mux, copies, 409)
	streamCall(t, mux, "/run", primary, 409, nil)
	fieldPost(t, mux, primary, 200)
	streamCall(t, mux, "/run", copies, 200, nil)
	streamWait(t, a, "following")
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" })
	streamReopen(t, a)
	v := streamWait(t, a, "following")
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" })
	p := windowPin(t, a)
	book, err := p.transactionBook()
	if err != nil || len(book.Ranges) != 1 || len(book.Lookups) != 7 || len(book.Columns) == 0 || len(book.Spends.Runs) == 0 {
		t.Fatal("expected one physical range for the 4 built-in and 4 private locator tracks and output history", len(book.Lookups), len(book.Ranges), err)
	}
	var reopened streamLibrary
	streamCall(t, mux, "", nil, 200, &reopened)
	if len(reopened.Programs) != 10 {
		t.Fatal(len(reopened.Programs))
	}
	for id, rev := range saved {
		q := streamQuery{Action: "status", ID: id, Revision: rev}
		if id == coinTrack {
			var status coinReport
			streamCall(t, mux, "", q, 200, &status)
			main := a.coinReport(ctx, nil)
			if status.Height != 170 || status.Rows != 171 || !main.Derived || status.Derived || main.Revision == status.Revision ||
				main.Rows != status.Rows || main.Height != status.Height || main.Hash != status.Hash ||
				main.Depth != status.Depth || main.Total == nil || status.Total == nil || *main.Total != *status.Total || *status.Total != 850000000000 || status.Depth != 170 {
				t.Fatalf("bad state %+v / %+v", status, main)
			}
			continue
		}
		var status locatorStatus
		streamCall(t, mux, "", q, 200, &status)
		head, e := readLocatorHead(p, id)
		if e != nil || status.State != "ready" || !slices.Equal(status.Coverage, []bitcoinSpan{{0, 170}}) || head.status().Rows != status.Rows {
			t.Fatal(id, e, status)
		}
		other := p
		if e = other.bindProgram(id, rev); e != nil {
			t.Fatal(e)
		}
		copied, e := readLocatorHead(other, id)
		if e != nil {
			t.Fatal(id, e)
		}
		requirePackedLocator(t, p, head)
		requirePackedLocator(t, other, copied)
		for h := int64(0); h <= 170; h++ {
			target, e := a.blockHashTarget(h)
			if e != nil {
				t.Fatal(e)
			}
			one, e := head.position(ctx, p, target)
			if e != nil {
				t.Fatal(id, e)
			}
			two, e := copied.position(ctx, other, target)
			if e != nil || one.rows != two.rows || one.hash != two.hash || !bytes.Equal(one.positions, two.positions) || !bytes.Equal(one.parents, two.parents) {
				t.Fatal("different locator results", id, h, e)
			}
		}
	}
	b, e := parseBlockAtTarget(columnTarget(170, raw[170][:80]), raw[170], "fixture", false)
	if e != nil {
		t.Fatal(e)
	}
	target := b.Transactions[1]
	tx, child, h := 1, 1, int64(170)
	q := streamQuery{Action: "lookup", ID: locatorOutputs, Revision: saved[locatorOutputs], Query: &locatorQuery{ID: locatorOutputs, Height: &h, Tx: &tx, Child: &child}}
	var pos locatorRead
	streamCall(t, mux, "", q, 200, &pos)
	if pos.Offset != 410 {
		t.Fatal(pos)
	}
	for _, id := range []string{locatorTransactions, locatorSpenders, coinTrack} {
		q2 := streamQuery{Action: "lookup", ID: id, Revision: saved[id], Query: &locatorQuery{ID: id, TxID: target.TxID}}
		if id == locatorSpenders {
			in := target.Inputs[0]
			q2.Query.TxID = in.PrevTxID
			q2.Query.Vout = &in.PrevVout
		}
		if id == coinTrack {
			n := uint32(1)
			q2.Query.Vout = &n
			var r coinReport
			streamCall(t, mux, "", q2, 200, &r)
			if r.Match == nil || r.Match.Amount == nil || *r.Match.Amount != 4000000000 || r.Match.Script == nil || *r.Match.Script != target.Outputs[1].ScriptPubKey {
				t.Fatal(r.Match)
			}
			continue
		}
		var r struct{ Matches []locatorMatch }
		streamCall(t, mux, "", q2, 200, &r)
		if len(r.Matches) != 1 || r.Matches[0].Tx != 1 || r.Matches[0].Height != 170 {
			t.Fatal(r)
		}
	}
	streamCall(t, mux, "/run", fieldRunRequest{Action: "cancel", Previous: v.ID}, 200, nil)
	if a.fieldRun.snapshot().State != "following" {
		t.Fatal("copy stopped primary job")
	}
	// Changing one function produces a new result. It must not replace either earlier store.
	d := editIndex(locatorOutputs)
	d.Fields["start"] += " + 8"
	changed := streamSave(t, mux, d)
	tr := fieldSelect(t, a, changed.ID, 170, 170, false)
	tr.Recipe = changed.Revision
	streamCall(t, mux, "/run", fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{tr}, Previous: a.recipeRun.snapshot().ID}, 200, nil)
	streamWait(t, a, "complete")
	streamReopen(t, a)
	q.Revision = tr.Recipe
	streamCall(t, mux, "", q, 200, &pos)
	if pos.Offset != 418 {
		t.Fatal(pos.Offset)
	}
	q.Revision = saved[locatorOutputs]
	streamCall(t, mux, "", q, 200, &pos)
	primaryOutput, e := a.readLocator(ctx, *q.Query)
	if e != nil || primaryOutput.Offset != 410 || pos.Offset != 410 {
		t.Fatal(e, primaryOutput.Offset, pos.Offset)
	}
	r := retentionRequest{Action: "review", Recipe: changed.Revision, Tracks: []string{locatorOutputs}}
	review, e := a.recipeRun.service.retention(ctx, r)
	if e != nil || len(review.Ranges) != 1 || len(review.Blockers) > 0 {
		t.Fatal(e, review)
	}
	r.Action = "remove"
	r.Previous = review.Revision
	r.Recipe = saved[locatorOutputs]
	if _, e = a.recipeRun.service.retention(ctx, r); e == nil {
		t.Fatal("review crossed revisions")
	}
	r.Recipe = changed.Revision
	if removed, e := a.recipeRun.service.retention(ctx, r); e != nil || !removed.Removed {
		t.Fatal(e, removed)
	}
	streamCall(t, mux, "", q, 200, &pos)
	if pos.Offset != 410 {
		t.Fatal("removed wrong copy")
	}
	q.Revision = changed.Revision
	streamCall(t, mux, "", q, 409, nil)
	if _, e = a.readLocator(ctx, *q.Query); e != nil {
		t.Fatal("removed primary lookup", e)
	}
	t.Log("All five independent results reopened beside the reviewed live run. The new output position was 418, the earlier results stayed at 410.")
}
func TestRC11RecipeStorageGuards(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	h := fieldTest(t, a)
	d := editIndex(locatorInputs)
	card := streamSave(t, h, d)
	q := streamQuery{Action: "save", ID: card.ID, Definition: &d, Revision: zeroHashDisplay}
	streamCall(t, h, "", q, 409, nil)
	streamCall(t, h, "", streamQuery{Action: "status", Revision: card.Revision, ID: locatorOutputs}, 409, nil)
	streamCall(t, h, "", streamQuery{Action: "status", Revision: "../", ID: locatorInputs}, 409, nil)
	tr := fieldSelect(t, a, card.ID, 0, 1, false)
	tr.Recipe = card.Revision
	streamCall(t, h, "/run", fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{tr}, RawID: "invalid"}, 409, nil)
	root := windowPin(t, a)
	path := filepath.Join(root.definitionsRoot(), card.Revision+".json")
	if e := os.WriteFile(path, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	streamCall(t, h, "/run", fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{tr}}, 409, nil)
	var lib streamLibrary
	streamCall(t, h, "", nil, 200, &lib)
	if len(lib.Programs) != 5 || len(lib.Warnings) != 1 {
		t.Fatal(lib.Warnings)
	}
	if _, e := os.Lstat(locatorPath(root, card.ID, "head.json")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
