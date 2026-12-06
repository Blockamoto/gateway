package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMigration079InventoryProfiles(t *testing.T) {
	a := migration079Fixture(t)
	root := a.dataDir
	district := bitmapTestCreateProfile(t, root, "Registered district", 1, true)
	orphan := "bitmap-parcels-" + strings.Repeat("c", 32)
	for _, id := range []string{district.ID, orphan} {
		if err := os.MkdirAll(bitmapDevelopmentDir(root, id), 0700); err != nil {
			t.Fatal(err)
		}
	}
	before := migration079Files(t, root)
	stage := filepath.Join(t.TempDir(), "comparison")
	var out bytes.Buffer
	if err := runMigration079([]string{"stage", "-source", root, "-stage", stage}, &out); err != nil {
		t.Fatal(err)
	}
	var m migration079Manifest
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	r := m.Legacy
	if r == nil || len(r.Catalogue) != 26 || r.RegistryStatus != "validated" || len(r.Registered) != 3 || r.RegistrySHA256 != before[bitmapProfilePath(root)] || m.Projection != nil {
		t.Fatal(r)
	}
	ids := map[string]bool{}
	for _, item := range r.Catalogue {
		if ids[item.ID] || item.ID == "bitmap-parcels-standard-v1-replay-v4" {
			t.Fatal(item)
		}
		ids[item.ID] = true
	}
	if !ids["bitmap-parcels-standard-v1-replay"] || !ids["inscription-tx-locator"] {
		t.Fatal(ids)
	}
	kinds := map[string]bool{}
	for _, item := range r.Registered {
		p := item.Bitmap
		if p == nil || len(p.Answers) == 0 || p.StartHeight != 792435 || !recipeStoreHashValid(p.ProfileHash) {
			t.Fatal(item)
		}
		kinds[p.Kind] = true
		if item.ID == district.ID {
			if p.ProfileHash != district.ProfileHash || p.AttachedChainID != district.ChainInstance || !reflect.DeepEqual(item.Dependencies, []string{"blocks"}) {
				t.Fatal(p)
			}
		} else if p.ProducerID != district.ID || p.ProducerHash != district.ProfileHash || item.Dependencies[0] != district.ID {
			t.Fatal(p)
		}
	}
	if len(kinds) != 3 {
		t.Fatal(kinds)
	}
	observed := map[string]string{}
	for _, o := range r.Observed {
		observed[o.ID] = o.Status
	}
	if len(observed) != 3 || observed[orphan] != "unregistered folder" || observed[district.ID] != "folder only" || observed["headers"] == "" {
		t.Fatal(observed)
	}
	verify := func() error { return runMigration079([]string{"verify", "-source", root, "-stage", stage}, io.Discard) }
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	if after := migration079Files(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("legacy source changed")
	}
	if _, err := os.Stat(bitmapProfilePath(filepath.Join(stage, "profile"))); !os.IsNotExist(err) {
		t.Fatal("registry copied")
	}
	// Re-sign a mismatched dependency. The old semantic validator must still
	// reject it, and the earlier staging receipt can no longer verify.
	raw, err := os.ReadFile(bitmapProfilePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var doc bitmapProfileDocument
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for n, i := range doc.Instances {
		if i.Kind == "parcel" {
			doc.Instances[n].DistrictProfileHash = strings.Repeat("0", 64)
		}
	}
	doc.Checksum = bitmapProfileDocumentDigest(doc)
	if err = atomicWriteJSON(bitmapProfilePath(root), doc); err != nil {
		t.Fatal(err)
	}
	if err = verify(); err == nil {
		t.Fatal("verified changed registry")
	}
	inventory, err := migration079Inspect(root, nil)
	if err != nil || inventory.RegistryStatus != "invalid or unsupported" || len(inventory.Registered) != 0 {
		t.Fatal(inventory, err)
	}
}

func TestMigration079InventoryCheckpoint(t *testing.T) {
	a := migration079Fixture(t)
	headers, err := migration079Headers(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	c := indexCheckpoint{Schema: 1, Definition: "tx-locator", Version: 2, RuleHash: indexDigest("rules"), Network: "bitcoin-mainnet", Height: 0, BlockHash: genesisHashDisplay, DependencyFingerprint: indexDigest("dependencies"), RecordsHash: indexDigest("records")}
	c.Commitment = checkpointHash(c)
	dir := filepath.Join(a.dataDir, "indexes", c.Definition)
	if err = atomicWriteJSON(filepath.Join(dir, "head.json"), indexHead{Commitment: c.Commitment, Published: true}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "commits", c.Commitment+".json")
	check := func(valid bool) {
		t.Helper()
		if err := atomicWriteJSON(path, indexBatch{Checkpoint: c}); err != nil {
			t.Fatal(err)
		}
		before := migration079Files(t, a.dataDir)
		r, err := migration079Inspect(a.dataDir, headers)
		if err != nil || len(r.Observed) != 2 || r.RegistryStatus != "absent" {
			t.Fatal(r, err)
		}
		observed := r.Observed[1]
		h := observed.Checkpoint
		if observed.ID != c.Definition || (h != nil) != valid || valid && (!h.MatchesHeader || h.Commitment != c.Commitment || h.DependencyFingerprint != c.DependencyFingerprint || h.RuleHash != c.RuleHash) {
			t.Fatal(observed, h)
		}
		if !reflect.DeepEqual(before, migration079Files(t, a.dataDir)) {
			t.Fatal("inventory modified source")
		}
	}
	check(true)
	c.DependencyFingerprint = indexDigest("different")
	check(false)
}
