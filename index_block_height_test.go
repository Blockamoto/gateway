package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestBlockHeightFollowsSelectedHeadersWithoutBodies(t *testing.T) {
	ctx := context.Background()
	a := recipePreviewTestApp(t)
	genesis := testGenesisBlockPayload(t)[:80]
	one := mainnetBlockOne(t)[:80]
	chain := append(append([]byte{}, genesis...), one...)
	if err := os.MkdirAll(filepath.Dir(a.headersPath), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(data []byte) {
		t.Helper()
		a.headerChainMu.Lock()
		defer a.headerChainMu.Unlock()
		if err := os.WriteFile(a.headersPath, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(chain)
	hash := hash256(one)
	expected := reverseHex(hash[:])
	h := indexInterfaceHandler(a)
	check := func(key string, rows int, want string) {
		t.Helper()
		w := indexInterfaceCall(h, http.MethodGet, "/api/v1/index/query?index=block-height&height="+key, "")
		var result blockHeightResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Rows) != rows {
			t.Fatalf("lookup %s: %d %s", key, w.Code, w.Body)
		}
		if rows > 0 && result.Rows[0].Block != want {
			t.Fatalf("lookup %s: %+v", key, result)
		}
	}
	check("0", 1, genesisHashDisplay)
	check("1", 1, expected)
	check("2", 0, "")
	// Save the same two hashes through Table, without installing either body.
	_, _, column := tableHashFixture(t)
	*column.To = 1
	column.Rows = column.Rows[:2]
	saved := checkHashColumn(t, h, &column, "ready")
	if len(saved.Rows) != 2 || saved.Rows[0].Value != genesisHashDisplay || saved.Rows[1].Value != expected {
		t.Fatal("header-only Table disagrees with the selected chain", saved)
	}
	if w := indexInterfaceCall(h, http.MethodGet, "/api/v1/index/query?index=block-height&height=-1", ""); w.Code != 400 {
		t.Fatalf("negative lookup: %d %s", w.Code, w.Body)
	}
	result, err := a.queryBlockHeights(ctx, nil, 1)
	if err != nil || !result.Truncated || result.Total != 2 || result.Rows[0] != (blockHeightRow{1, expected, "bod_headers"}) {
		t.Fatal(result, err)
	}
	def, err := findIndexDefinition(blockHeightIndex)
	if err != nil || def.Buildable || len(def.Dependencies) != 0 || !def.DefaultTrack || def.Name != "Block Hashes" {
		t.Fatal(def, err)
	}
	timeline := a.indexTimeline([]indexDefinition{def}, nil, nil)
	if !timeline.TipKnown || len(timeline.Tracks) != 1 || len(timeline.Tracks[0].Coverage) != 1 || timeline.Tracks[0].Coverage[0] != (heightInterval{0, 1}) {
		t.Fatal(timeline)
	}
	preview := recipePreviewTestRequest(string(builtinBlockHeightJSON))
	preview.Input = recipePreviewInput{Kind: "local", Height: 1}
	out := a.recipePreview(ctx, preview)
	if out.Status != "ok" || len(out.Rows) != 1 || out.Rows[0].Key != "1" || out.Inputs[0].Source != "local_selected_header" {
		t.Fatal(out)
	}
	// Exercise a disconnected selected suffix, then restore the original branch.
	write(genesis)
	check("1", 0, "")
	checkHashColumn(t, h, nil, "unavailable")
	// Simulate a selected-header replacement at the same height. Header
	// consensus validation itself is covered by the chain selection tests.
	replaced := append([]byte{}, chain...)
	replaced[len(replaced)-1] ^= 1
	write(replaced)
	replacementHash := hash256(replaced[80:])
	check("1", 1, reverseHex(replacementHash[:]))
	checkHashColumn(t, h, nil, "stale")
	write(chain)
	check("1", 1, expected)
	if restored := checkHashColumn(t, h, nil, "ready"); restored.Revision != saved.Revision || len(restored.Rows) != 2 || restored.Rows[1].Value != expected {
		t.Fatal("restoring headers changed saved Table data", restored)
	}
	// A pending header replacement must not return data or modify the marker.
	marker := headerAppendMarkerPath051(a.headersPath)
	if err = os.WriteFile(marker, []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.queryBlockHeights(ctx, nil, 1); err == nil {
		t.Fatal("selected header recovery was ignored")
	}
	if _, err = os.Stat(marker); err != nil {
		t.Fatal("query touched recovery state", err)
	}
}

func TestRawBlocksPreviewReadsCanonicalRetainedBody(t *testing.T) {
	ctx := context.Background()
	a := recipePreviewTestApp(t)
	raw := mainnetBlockOne(t)
	hash := hash256(raw[:80])
	block, err := parseBlockDetailed(1, reverseHex(hash[:]), raw[:80], raw, "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(a.headersPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.headersPath, append(append([]byte{}, testGenesisBlockPayload(t)[:80]...), raw[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	// Retain the hash before learning its position, then publish its height hint.
	unlocated, err := parseBlockDetailed(-1, block.Hash, nil, raw, "hash-only fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	first, err := retainVerifiedRawBlock(ctx, a.dataDir, unlocated, nil)
	if err != nil {
		t.Fatal(err)
	}
	located, err := retainVerifiedRawBlock(ctx, a.dataDir, block, nil)
	if err != nil || *first.RawBody.Segment != *located.RawBody.Segment {
		t.Fatal("locating the same body failed to reuse its segment", err)
	}
	req := recipePreviewTestRequest(string(builtinRawBlockJSON))
	req.Input = recipePreviewInput{Kind: "local", Height: 1}
	result := a.recipePreview(ctx, req)
	if result.Status != "ok" || len(result.Rows) != 1 || result.Rows[0].Key != block.Hash || result.Inputs[0].Source != "local_retained_body" {
		t.Fatal(result)
	}
	// Disconnect the selected header. The selected height lookup disappears;
	// a hash-scoped read still returns the original body and wire positions.
	if err = os.Truncate(a.headersPath, 80); err != nil {
		t.Fatal(err)
	}
	h := int64(1)
	heights, err := a.queryBlockHeights(ctx, &h, 1)
	if err != nil || len(heights.Rows) != 0 {
		t.Fatal(heights, err)
	}
	got, reopened, err := readIndexedRawBody(a.dataDir, blockTarget{Height: -1, HashDisplay: block.Hash}, nil)
	if err != nil || !bytes.Equal(got, raw) || len(reopened.Transactions) != len(block.Transactions) || reopened.Transactions[0].TxID != block.Transactions[0].TxID || reopened.Height != -1 {
		t.Fatal("hash-scoped body lost on disconnection", err)
	}
}

func TestBlockHeightPreservesEarlierCustomRecipe(t *testing.T) {
	ctx := context.Background()
	a := recipePreviewTestApp(t)
	old := bTrackEntry{ID: blockHeightIndex, Title: "Original track", Recipe: "blocks", Runnable: true, Kind: "blocks", Schema: map[string]string{}, Interpreter: bTrackInterpreter(), SemanticHash: testID(79)}
	old.Revision = bTrackRevision(old)
	dir := bTrackDefinitionDir(a.dataDir, old.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"head", old.Revision} {
		if err := atomicWriteJSON(filepath.Join(dir, name+".json"), old); err != nil {
			t.Fatal(err)
		}
	}
	list, err := a.listBTracks(ctx)
	if err != nil || len(list) != 1 || list[0].Revision != old.Revision || list[0].Runnable || validBTrackID(old.ID) {
		t.Fatal(list, err)
	}
	// Save an equivalent fixture into the older native-text registry using
	// the prior revision format. The original bytes and text stay readable.
	d, err := parseRecipe(builtinBlockHeightJSON)
	if err != nil {
		t.Fatal(err)
	}
	d.Name = "Original height recipe"
	raw, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	sem := p.semanticHash()
	view := recipeRegistryView{Recipe: d, SemanticHash: sem, Revision: recipeRegistryRevisionHash(sem, raw)}
	if _, err = recipeRegistrySave(ctx, a.dataDir, view, raw, "", ""); err != nil {
		t.Fatal(err)
	}
	saved, err := recipeRegistryRead(a.dataDir, d.ID, view.Revision)
	if err != nil || !saved.Validated || saved.Runnable || saved.Recipe.Name != d.Name {
		t.Fatal(saved, err)
	}
	if _, err = workbenchDocumentSource(saved); err != nil {
		t.Fatal(err)
	}
	resolved, err := a.ListSavedRecipes(ctx)
	if err != nil || len(resolved) != 1 || resolved[0].Revision != view.Revision || resolved[0].Execution != "archived" {
		t.Fatal("legacy saved recipe blocked the registry", resolved, err)
	}
	if _, _, err = recipeRegistryCompile(raw); err == nil {
		t.Fatal("reserved ID accepted for a new save")
	}
}
