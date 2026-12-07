package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Rows and key changes captured from the previous interpreter (42d40ac)
// on the two verified early blocks. Rebuild only the store envelope here.
// No retired recipe can be registered or executed to prepare these tests.
type archivedUnit struct {
	bTrackResult
	Changes map[string]json.RawMessage
}

func archivedEntry(t *testing.T, a *app, entry bTrackEntry) (bTrackEntry, error) {
	t.Helper()
	var data struct {
		Schema map[string]string
		Drafts map[string][]archivedUnit
	}
	raw, err := os.ReadFile("testdata/alchemy-retired.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &data); err != nil || len(data.Drafts[entry.Recipe]) != 2 {
		t.Fatalf("missing archived results for %s: %v", entry.ID, err)
	}
	entry.Schema = data.Schema
	entry.Kind = "alchemy"
	entry.Runnable = true
	entry.Interpreter = directOutputsInterpreter
	entry.SemanticHash = indexDigest(entry.Recipe)
	entry.State = &bTrackStateSpec{Keyed: true, Ledger: true}
	entry.Revision = bTrackRevision(entry)
	if entry.canRun() || entry.retiredStep() == "" {
		t.Fatal("archived recipe is executable")
	}
	dir := bTrackDefinitionDir(a.dataDir, entry.ID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"head", entry.Revision} {
		if err = atomicWriteJSON(filepath.Join(dir, name+".json"), entry); err != nil {
			t.Fatal(err)
		}
	}
	return readBTrackFile(a.dataDir, entry.ID, "")
}

func archivedPayload(t *testing.T, a *app, e bTrackEntry, b blockView, prior bTrackPrior) ([]byte, error) {
	t.Helper()
	raw, err := os.ReadFile("testdata/alchemy-retired.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Drafts map[string][]archivedUnit }
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	fixture := data.Drafts[e.Recipe][b.Height]
	r := fixture.bTrackResult
	if r.Height != b.Height || r.Hash != b.Hash {
		t.Fatal("archived chain mismatch")
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := s.keyedTree(context.Background(), prior.Root)
	if err != nil {
		t.Fatal(err)
	}
	root, err := applyTrackKeys(tree, fixture.Changes)
	if err != nil {
		t.Fatal(err)
	}
	r.Index, r.Revision, r.Schema, r.Kind = e.ID, e.Revision, e.Schema, e.Kind
	r.TransactionCount = len(r.Transactions)
	r.Checkpoint = &bTrackCheckpoint{Root: root, ParentHash: prior.Hash, ParentUnit: prior.Unit, Values: map[string]uint64{}}
	return json.Marshal(r)
}

func publishArchived(t *testing.T, a *app, e bTrackEntry, blocks ...blockView) {
	t.Helper()
	ctx := context.Background()
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		prior, err := a.bTrackPrior(ctx, s, e, b.Height)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := archivedPayload(t, a, e, b, prior)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Publish(ctx, b.Height, b.Hash, payload, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
	}
}
