package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// This archived block exercises the expanded row budget and the real worker
// pipe. Keep it opt-in because publishing and verifying the result is memory intensive.
func TestBTrackDenseFieldsVials(t *testing.T) {
	if os.Getenv("GATEWAY_TEST_DENSE_VIALS") != "1" {
		t.Skip("set GATEWAY_TEST_DENSE_VIALS=1 to exercise the dense Fields preset with Node and Python")
	}
	const height = 792435
	const hash = "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c"
	const count = 111197
	raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "genesis-block.raw"))
	if err != nil {
		t.Fatal(err)
	}
	block, err := parseBlockDetailed(height, hash, raw[:80], raw, "test", false)
	if err != nil {
		t.Fatal(err)
	}

	// Ask the editor for its actual recipe so this test cannot drift to a
	// smaller set of projections when the Fields preset changes.
	const script = `
        global.window = global;
        require('./ui/shell/alchemy-fields.js');
        require('./ui/shell/alchemy-presets.js');
        process.stdout.write(GatewayAlchemyPresets.templates().find(p => p.title === 'Fields').recipe);
    `
	ctx := context.Background()
	recipe, err := exec.CommandContext(ctx, "node", "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("load Fields preset: %v: %s", err, recipe)
	}
	a, _ := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "dense-fields", Title: "Fields", Recipe: string(recipe)}, "")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.evaluateBTrack(ctx, e, block)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	open := func() *bTrackStore {
		t.Helper()
		s, err := openBTrackStore(root, e.ID, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	want := recipeStoreHash(payload)
	unit, err := open().Publish(ctx, height, hash, payload, bStoreTestGuard)
	if err != nil || unit != want {
		t.Fatalf("publish got %s, want %s: %v", unit, want, err)
	}
	restored, got, found, err := open().Read(ctx, height, hash)
	if err != nil || !found || got != want || recipeStoreHash(restored) != want || !bytes.Equal(restored, payload) {
		t.Fatalf("reopened result mismatch: found=%v hash=%s expected=%s err=%v", found, got, want, err)
	}
	var result struct {
		Height int64  `json:"height"`
		Hash   string `json:"block_hash"`
		Rows   []struct {
			Fields struct {
				Bottle string `json:"bottle"`
			} `json:"fields"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(restored, &result); err != nil {
		t.Fatal(err)
	}
	if result.Height != height || result.Hash != hash || len(result.Rows) != count {
		t.Fatalf("reopened height=%d hash=%s rows=%d", result.Height, result.Hash, len(result.Rows))
	}
	totals := map[string]int{}
	for _, r := range result.Rows {
		totals[r.Fields.Bottle]++
	}
	if len(totals) != 24 || totals["value_sats"] != 7894 || totals["witness_item"] != 12756 || totals["prev_txid"] != 7294 || totals["tx_version"] != 3139 {
		t.Fatalf("unexpected Fields projections: %v", totals)
	}
	t.Logf("height %d, %d vials, %d rows, %d bytes, matching hash %s after reopen", height, len(totals), count, len(restored), want)
}
