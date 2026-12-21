package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSetupFirstRecipe(t *testing.T) {
	a := independentTestApp(t)
	var s setupProgress
	ctx := context.Background()
	for _, raw := range []bool{false, true, false, true} {
		rev := a.indexRunSnapshot().Revision
		if _, err := a.configureBaseRecipe(ctx, &s, firstRecipeOptions{Headers: true, Blocks: raw}, &rev); err != nil {
			t.Fatal(err)
		}
		if s.FirstRecipe.Blocks != raw || s.BaseRecipeRevision != "" || timelineRawBlocksOn(a.dataDir) != raw {
			t.Fatal(s)
		}
		if heads, err := a.bTrackHeads(ctx); err != nil || len(heads) > 0 {
			t.Fatal(heads, err)
		}
		if _, err := os.Stat(filepath.Join(a.dataDir, "recipe-workbench")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if raw {
			d := a.indexRunSnapshot()
			c, found := runSelection(d.Prepared, "blocks")
			if !found || c.Recipe || !c.Armed || !c.Live || d.Run != nil {
				t.Fatal(d)
			}
		}
	}
}

func TestSetupArchivedDefinitionReadOnly(t *testing.T) {
	a := independentTestApp(t)
	e := bTrackEntry{ID: "base-recipe", Title: "Archive", Recipe: "old", Kind: "alchemy", Interpreter: singleVialInterpreter, SemanticHash: indexDigest("old"), Runnable: true}
	e.Revision = bTrackRevision(e)
	dir := bTrackDefinitionDir(a.dataDir, e.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"head", e.Revision} {
		if err := atomicWriteJSON(filepath.Join(dir, name+".json"), e); err != nil {
			t.Fatal(err)
		}
	}
	old, err := readBTrackFile(a.dataDir, e.ID, "")
	if err != nil || old.canRun() {
		t.Fatal(old, err)
	}
	if _, err = a.saveBTrack(context.Background(), old, e.Revision); err == nil {
		t.Fatal("rewrote archived definition")
	}
	var s setupProgress
	if _, err = a.configureBaseRecipe(context.Background(), &s, firstRecipeOptions{Headers: true}, nil); err != nil {
		t.Fatal(err)
	}
	check, err := readBTrackFile(a.dataDir, e.ID, "")
	if err != nil || check.Revision != e.Revision {
		t.Fatal(check, err)
	}
}

func TestSetupNativeSettingsRoundTrip(t *testing.T) {
	s := appSettings{AutoHeaderFields: indexDigest("headers")}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var loaded appSettings
	if err = json.Unmarshal(b, &loaded); err != nil || loaded.AutoHeaderFields != s.AutoHeaderFields {
		t.Fatal(err)
	}
}
