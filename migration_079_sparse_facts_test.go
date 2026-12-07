package main

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"reflect"
	"testing"
)

// Rebuild every digest after a mutation. A stale SHA alone must not account
// for a rejection of an otherwise well-formed but incorrect output.
func TestMigration079SparseFacts(t *testing.T) {
	for _, tc := range []struct {
		name, id     string
		retain, fail bool
	}{
		{"value", "txio-values", true, false},
		{"script", "txio-scripts", true, false},
		{"no-body", "txio-values", false, false},
		{"missing-page", "txio-scripts", false, true},
		{"wrong-value", "txio-values", true, true},
		{"wrong-script", "txio-scripts", true, true},
		{"wrong-height", "txio-values", false, true},
		{"wrong-field", "txio-scripts", false, true},
		{"empty", "txio-values", true, true},
		{"orphan", "txio-values", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := migration079Fixture(t)
			if tc.retain {
				migration079RetainOne(t, a)
			}
			sum := hash256(mainnetBlockOne(t)[:80])
			hash := reverseHex(sum[:])
			amount, script := uint64(5000000000), migration079FactScript1
			if tc.name == "wrong-value" {
				amount++
			}
			if tc.name == "wrong-script" {
				script = ""
			}
			// A shared page must not give the other layer ownership.
			page := outputFactPage{Schema: 1, Height: 1, BlockHash: hash, Values: true, Scripts: true, Rows: []outputFactRow{{Value: &amount, Script: &script}}}
			if tc.name == "wrong-field" {
				page.Scripts = false
				page.Rows[0].Script = nil
			}
			raw, err := json.Marshal(page)
			if err != nil {
				t.Fatal(err)
			}
			ref := outputFactRef{Page: recipeStoreHash(raw)}
			path, err := outputFactPath(a.dataDir, ref.Page)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name != "missing-page" {
				if err := atomicWriteBytes(path, raw); err != nil {
					t.Fatal(err)
				}
			}
			r := sparseOutputLayerReceipt{Schema: 1, Layer: tc.id, Height: 1, BlockHash: hash, OutputFacts: map[string]outputFactRef{"0.0.1": ref}}
			if tc.name == "empty" {
				r.OutputFacts = nil
			}
			r.Digest = sparseOutputLayerDigest(r)
			dir := sparseOutputLayerDir(a.dataDir, tc.id)
			if err := atomicWriteJSON(filepath.Join(dir, "commits", r.Digest+".json"), r); err != nil {
				t.Fatal(err)
			}
			key := "1"
			if tc.name == "wrong-height" {
				key = "0"
			}
			if tc.name != "orphan" {
				if err := atomicWriteJSON(filepath.Join(dir, "head.json"), indexBrowseHead{Schema: 1, Blocks: map[string]string{key: r.Digest}}); err != nil {
					t.Fatal(err)
				}
			}
			original := migration079Files(t, a.dataDir)
			stage := filepath.Join(t.TempDir(), "stage")
			run := func(action string, out io.Writer) error {
				return runMigration079([]string{action, "-source", a.dataDir, "-stage", stage}, out)
			}
			if err := run("stage", io.Discard); err != nil {
				t.Fatal(err)
			}
			before := migration079Files(t, stage)
			var out bytes.Buffer
			err = run("compare", &out)
			if !reflect.DeepEqual(original, migration079Files(t, a.dataDir)) || !reflect.DeepEqual(before, migration079Files(t, stage)) {
				t.Fatal("comparison changed a profile")
			}
			if tc.fail {
				if err == nil || out.Len() != 0 {
					t.Fatalf("expected refusal without report: %v %s", err, &out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var report migration079Comparison
			if err = json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			selected, other := report.SparseValues, report.SparseScripts
			if tc.id == "txio-scripts" {
				selected, other = other, selected
			}
			if other.LegacyBlocks != 0 || report.Spender.LegacyBlocks != 0 || report.ContinuousSpender.LegacyBlocks != 0 {
				t.Fatalf("invented coverage: %+v", report)
			}
			switch tc.name {
			case "orphan":
				if selected.LegacyBlocks != 0 || selected.StageOnlyBlocks != 1 || selected.ComparedRows != 0 {
					t.Fatal(selected)
				}
			case "no-body":
				if selected.State != "no_overlap" || selected.LegacyOnlyBlocks != 1 || selected.ComparedRows != 0 || selected.FirstLegacyOnly == nil || *selected.FirstLegacyOnly != 1 {
					t.Fatal(selected)
				}
			default:
				if selected.State != "matched" || selected.ComparedRows != 1 || selected.ComparedBlocks != 1 {
					t.Fatal(selected)
				}
			}
		})
	}
}
