package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupFirstRecipe(t *testing.T) {
	a := independentTestApp(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	ctx := context.Background()
	save := func(body string, want int) {
		w := httptest.NewRecorder()
		a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
	}
	const headers = `{"action":"save","first_recipe":{"headers":true}}`
	const raw = `{"action":"save","first_recipe":{"headers":true,"blocks":true,"fullHistory":true}}`
	save(`{"action":"save","first_recipe":{}}`, 400)
	save(`{"action":"save","first_recipe":{"headers":true,"fullHistory":true}}`, 400)
	save(`{"action":"save","first_recipe":{"hashes":true}}`, 400)
	if heads, err := a.bTrackHeads(ctx); err != nil || len(heads) != 0 {
		t.Fatal(heads, err)
	}
	save(headers, 200)
	s := a.readSetup()
	if s.BaseRecipeID != "base-recipe" {
		t.Fatal(s)
	}
	hd, err := readBTrackFile(a.dataDir, s.BaseRecipeID, "")
	if err != nil || !hd.canRun() || hd.Recipe != baseRecipeText(false) {
		t.Fatal(hd, err)
	}
	save(headers, 200)
	save(raw, 200)
	save(`{"action":"complete"}`, 200)
	restart := &app{dataDir: a.dataDir}
	f := restart.readSetup().FirstRecipe
	if f == nil || !f.Hashes || !f.Headers || !f.Blocks || !f.FullHistory {
		t.Fatal(f)
	}
	d := a.indexRunSnapshot()
	if d.Prepared.In == nil || *d.Prepared.In != 0 || d.Prepared.Out != nil || d.Run != nil || len(d.Prepared.Consumers) != 1 || !d.Prepared.Consumers[0].Armed || !d.Prepared.Consumers[0].Recipe || runRawRetention(d.Prepared) != "ephemeral" {
		t.Fatalf("unexpected prepared run: %+v", d.Prepared)
	}
	layout, err := readStoredIndexLayout(ctx, a.dataDir)
	if err != nil || len(layout.Hierarchy) != 1 || layout.Hierarchy[0].Index != s.BaseRecipeID || layout.Revision != 1 {
		t.Fatal(layout, err)
	}
	heads, err := a.bTrackHeads(ctx)
	if err != nil || len(heads) != 1 || heads[0].Recipe != baseRecipeText(true) {
		t.Fatal(heads, err)
	}
	edited, err := a.saveBTrack(ctx, bTrackEntry{ID: s.BaseRecipeID, Title: "User edits", Recipe: "blocks\ningredient nonce\ncollect nonce"}, heads[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	save(raw, 200)
	save(headers, 409)
	a.migrateBaseRecipe(ctx)
	if kept, err := readBTrackFile(a.dataDir, s.BaseRecipeID, ""); err != nil || kept.Revision != edited.Revision {
		t.Fatal(kept, err)
	}
}

func TestSetupReusesPriorBaseRecipeWithoutReceipt(t *testing.T) {
	a := independentTestApp(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	ctx := context.Background()
	entry, err := a.saveBTrack(ctx, bTrackEntry{ID: "base-recipe", Title: baseRecipeTitle, Recipe: legacyBaseHeader}, "")
	if err != nil {
		t.Fatal(err)
	}
	entry.Interpreter = ledgerInterpreter
	entry.Revision = bTrackRevision(entry)
	for _, name := range []string{entry.Revision, "head"} {
		if err := atomicWriteJSON(filepath.Join(bTrackDefinitionDir(a.dataDir, entry.ID), name+".json"), entry); err != nil {
			t.Fatal(err)
		}
	}
	var s setupProgress
	if err := a.configureBaseRecipe(ctx, &s, firstRecipeOptions{Headers: true}, false); err != nil {
		t.Fatal(err)
	}
	heads, err := a.bTrackHeads(ctx)
	if err != nil || len(heads) != 1 || heads[0].Revision != entry.Revision || s.BaseRecipeRevision != entry.Revision || s.BaseRecipeID != entry.ID {
		t.Fatal(s, heads, err)
	}
}

func TestSetupBaseRecipeMigration(t *testing.T) {
	a := independentTestApp(t)
	if err := atomicWriteJSON(a.setupPath(), setupProgress{Schema: 2, Completed: true, FirstRecipe: &firstRecipeOptions{Hashes: true}}); err != nil {
		t.Fatal(err)
	}
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	s := a.readSetup()
	if !s.Completed || s.BaseRecipeID == "" || !s.FirstRecipe.Headers || s.FirstRecipe.Blocks {
		t.Fatal(s)
	}
	ctx := context.Background()
	n, err := readStoredIndexLayout(ctx, a.dataDir)
	if err != nil || len(n.Hierarchy) != 1 || n.Hierarchy[0].Index != s.BaseRecipeID {
		t.Fatal(n, err)
	}
	n.Hierarchy = nil
	if err = prepareIndexPresentation(&n); err != nil {
		t.Fatal(err)
	}
	if err = writeIndexPresentation(a.dataDir, &n); err != nil {
		t.Fatal(err)
	}
	a.migrateBaseRecipe(ctx)
	n, err = readStoredIndexLayout(ctx, a.dataDir)
	if err != nil || len(n.Hierarchy) != 0 {
		t.Fatal("recreated removed placement", n, err)
	}
}

func TestSetupBaseRecipeNoBody(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	ctx := context.Background()
	s := a.readSetup()
	if err := a.configureBaseRecipe(ctx, &s, firstRecipeOptions{Headers: true}, false); err != nil {
		t.Fatal(err)
	}
	e, err := readBTrackFile(a.dataDir, s.BaseRecipeID, "")
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, _ blockTarget, _ string) (blockView, error) {
		return blockView{}, fmt.Errorf("header recipe attempted a full block fetch")
	}
	req := a.indexRunSnapshot().Prepared
	zero := int64(0)
	req.Out = &zero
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
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	body, _, found, err := store.Read(ctx, 0, blocks[0].Hash)
	var got bTrackResult
	if err != nil || !found || json.Unmarshal(body, &got) != nil {
		t.Fatalf("missing Genesis result: %s %v", body, err)
	}
	full, err := a.evaluateBTrack(ctx, e, blocks[0])
	if err != nil {
		t.Fatal(err)
	}
	var want bTrackResult
	if err = json.Unmarshal(full, &want); err != nil || len(got.Rows) != 6 || indexDigest(got.Rows) != indexDigest(want.Rows) {
		t.Fatal(got.Rows, want.Rows, err)
	}
}

func TestSetupHeaderProjectionAliases(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	ctx := context.Background()
	b := blocks[0]
	raw, _, err := exactVerifiedBlockPayload(b)
	if err != nil {
		t.Fatal(err)
	}
	header := b
	header.verifiedHeader = raw[:80]
	header.VerificationState = "selected_header_only"
	for i, recipe := range []string{legacyBaseHeader, "blocks\ningredient decoded_header\ncollect proof field nonce\ncollect parent field previous_hash"} {
		e, err := a.saveBTrack(ctx, bTrackEntry{ID: fmt.Sprintf("header-case-%d", i), Title: "Header", Recipe: recipe}, "")
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.evaluateBTrack(ctx, e, header)
		if err != nil {
			t.Fatal(err)
		}
		want, err := a.evaluateBTrack(ctx, e, b)
		var only, full bTrackResult
		if err != nil || json.Unmarshal(got, &only) != nil || json.Unmarshal(want, &full) != nil {
			t.Fatalf("header projection failed: %v", err)
		}
		// A full block also proves its inventory count, absent from an 80-byte header.
		if only.TransactionCount != 0 || full.TransactionCount != len(b.Transactions) {
			t.Fatal("unexpected header or full block transaction count")
		}
		full.TransactionCount = 0
		if indexDigest(only) != indexDigest(full) {
			t.Fatalf("header-only disagreement\n%s\n%s", got, want)
		}
		for _, extra := range []string{"ingredient transaction_count\ncollect count", "collect x field value_sats", "filter eq 1", "collect x running"} {
			bad := e
			bad.Recipe += "\n" + extra
			if len(bad.headerVials()) != 0 {
				t.Fatalf("accepted non-header step %q", extra)
			}
		}
		header.Hash = strings.Repeat("0", 64)
		if _, err := e.headerResult(header); err == nil {
			t.Fatal("accepted different header")
		}
		header.Hash = b.Hash
	}
}

func TestTableMobileSetupContract(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	original := tableMobileBuild
	defer func() { tableMobileBuild = original }()
	ctx := context.Background()
	for _, raw := range []bool{false, true} {
		text := baseRecipeText(raw)
		e, err := a.saveBTrack(ctx, bTrackEntry{ID: fmt.Sprintf("fixed-%v", raw), Title: "Fixed", Recipe: text}, "")
		if err != nil {
			t.Fatal(err)
		}
		var plan struct {
			Schema  map[string]string
			Kind    string
			Version string
			Lines   [][]string
		}
		if err = a.bTrackCall(ctx, "plan", map[string]string{"recipe": text}, &plan); err != nil {
			t.Fatal(err)
		}
		if plan.Version != "gateway-b/1" || plan.Kind != e.Kind || indexDigest(plan.Schema) != indexDigest(e.Schema) {
			t.Fatal(plan)
		}
		tableMobileBuild = ""
		want, err := a.evaluateBTrack(ctx, e, blocks[0])
		if err != nil {
			t.Fatal(err)
		}
		tableMobileBuild = "1"
		got, err := a.evaluateBTrack(ctx, e, blocks[0])
		if err != nil {
			t.Fatal(err)
		}
		var m, n bTrackResult
		if json.Unmarshal(want, &m) != nil || json.Unmarshal(got, &n) != nil || indexDigest(m) != indexDigest(n) {
			t.Fatalf("raw=%v want %.600s got %.600s", raw, want, got)
		}
	}
	if !shouldShowSetup(true, false) || shouldShowSetup(true, true) {
		t.Fatal("mobile setup state")
	}
}
