package main

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"reflect"
	"testing"
)

// The block-one coinbase has one 50 BTC output. Pin its exact P2PK script
// independently of Gateway's projection and output-fact writers.
const migration079FactScript1 = "410496b538e853519c726a2c91e61ec11600ae1390813a627c66fb8be7947be63c52da7589379515d4e0a604f8141781e62294721166bf621e73a82cbf2342c858eeac"

func migration079FactFixture(t *testing.T, root, fault string, embedded, values, scripts bool) {
	t.Helper()
	migration079SpendChainFixture(t, root, "")
	dir := filepath.Join(root, "indexes", "txo-spender")
	var head indexHead
	var b indexBatch
	if err := json.Unmarshal([]byte(migration079SpendChainHead), &head); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(migration079SpendChain1), &b); err != nil {
		t.Fatal(err)
	}
	c := &b.Checkpoint
	amount, script := uint64(5000000000), migration079FactScript1
	// Recompute the page address and all enclosing commitments after a
	// semantic change. The original block must still disagree with the page.
	switch fault {
	case "value":
		amount--
	case "script":
		script = script[:len(script)-2] + "ad"
	}
	row := outputFactRow{}
	if values {
		row.Value = &amount
		head.TXIOLayers["txio-values"] = []heightInterval{{From: 1, To: 1}}
	}
	if scripts {
		row.Script = &script
		head.TXIOLayers["txio-scripts"] = []heightInterval{{From: 1, To: 1}}
	}
	page := outputFactPage{Schema: 1, Height: 1, BlockHash: c.BlockHash, Values: values, Scripts: scripts, Rows: []outputFactRow{row}}
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	ref := outputFactRef{Page: recipeStoreHash(raw)}
	path, err := outputFactPath(root, ref.Page)
	if err != nil {
		t.Fatal(err)
	}
	if fault != "missing-page" {
		if err := atomicWriteBytes(path, raw); err != nil {
			t.Fatal(err)
		}
	}
	if fault == "bad-row" {
		ref.Row = 1
	}
	refs := map[string]outputFactRef{"0.0.1": ref}
	if embedded {
		b.Spenders.Values, b.Spenders.Scripts, b.Spenders.OutputFacts = values, scripts, refs
		c.RecordsHash = batchRecordsHash(b)
		c.Commitment = checkpointHash(*c)
		if err := atomicWriteJSON(filepath.Join(dir, "commits", c.Commitment+".json"), b); err != nil {
			t.Fatal(err)
		}
		head.Commitment = c.Commitment
	} else if fault != "missing-layer" {
		enrichment := txioOutputEnrichment{Schema: 1, Height: 1, BlockHash: c.BlockHash, Values: values, Scripts: scripts, OutputFacts: refs}
		enrichment.Checksum = txioEnrichmentDigest(enrichment)
		index := &indexStore{dir: dir}
		path, err := index.txioEnrichmentPath(1, c.BlockHash)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWriteJSON(path, enrichment); err != nil {
			t.Fatal(err)
		}
	}
	head.TXIOLayersHash = txioLayerCoverageHash(head)
	if err := atomicWriteJSON(filepath.Join(dir, "head.json"), head); err != nil {
		t.Fatal(err)
	}
}

func TestMigration079CompareContinuousFacts(t *testing.T) {
	for _, tc := range []struct {
		name, fault                       string
		embedded, values, scripts, retain bool
	}{
		{"enriched", "", false, true, true, true},
		{"embedded", "", true, true, true, true},
		{"only-values", "", true, true, false, true},
		{"only-scripts", "", false, false, true, true},
		{"headers-only", "", false, true, true, false},
		{"wrong-amount", "value", false, true, true, true},
		{"wrong-script", "script", true, true, true, true},
		{"invalid-row", "bad-row", false, true, true, true},
		{"unretained-missing-page", "missing-page", true, true, true, false},
		{"declared-no-layer", "missing-layer", false, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := migration079Fixture(t)
			if tc.retain {
				migration079RetainOne(t, a)
			}
			migration079FactFixture(t, a.dataDir, tc.fault, tc.embedded, tc.values, tc.scripts)
			before := migration079Files(t, a.dataDir)
			stage := filepath.Join(t.TempDir(), "comparison")
			run := func(action string, out io.Writer) error {
				return runMigration079([]string{action, "-source", a.dataDir, "-stage", stage}, out)
			}
			if err := run("stage", io.Discard); err != nil {
				t.Fatal("stage", err)
			}
			staged := migration079Files(t, stage)
			var out bytes.Buffer
			err := run("compare", &out)
			if !reflect.DeepEqual(before, migration079Files(t, a.dataDir)) || !reflect.DeepEqual(staged, migration079Files(t, stage)) {
				t.Fatal("source or stage changed")
			}
			if tc.fault != "" {
				if err == nil || out.Len() != 0 {
					t.Fatalf("expected refusal without report, got %v %s", err, &out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var report migration079Comparison
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			layer := report.ContinuousSpender
			facts := layer.SpendEvidence
			count := func(ok bool) int64 {
				if ok {
					return 1
				}
				return 0
			}
			if layer.LegacyBlocks != 2 || layer.ComparedBlocks != count(tc.retain) || facts == nil ||
				facts.VerifiedValues != count(tc.values) || facts.VerifiedScripts != count(tc.scripts) ||
				facts.ComparedValues != count(tc.values && tc.retain) || facts.ComparedScripts != count(tc.scripts && tc.retain) {
				t.Fatalf("incorrect evidence or comparison counts: %+v facts=%+v", layer, facts)
			}
		})
	}
}

// A zero-valued output with an empty script still has two known facts.
// Different immutable pages may legitimately repeat one or both layers.
func TestMigration079VerifyFacts(t *testing.T) {
	root := t.TempDir()
	hash := recipeStoreHash([]byte("test block"))
	const h = 7
	page := func(block string, row outputFactRow) migration079FactSet {
		t.Helper()
		p := outputFactPage{Schema: 1, Height: h, BlockHash: block, Values: row.Value != nil, Scripts: row.Script != nil, Rows: []outputFactRow{row}}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		digest := recipeStoreHash(raw)
		path, err := outputFactPath(root, digest)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWriteBytes(path, raw); err != nil {
			t.Fatal(err)
		}
		return migration079FactSet{values: p.Values, scripts: p.Scripts, refs: map[string]outputFactRef{"0.0.7": {Page: digest}}}
	}
	zero, one := uint64(0), uint64(1)
	empty, nonempty := "", "51"
	amount := page(hash, outputFactRow{Value: &zero})
	script := page(hash, outputFactRow{Script: &empty})
	both := page(hash, outputFactRow{Value: &zero, Script: &empty})
	txs := []bTXIOTx{{Outputs: []bTXIOOutput{{Amount: &zero, Script: &empty}}}}
	for _, tc := range []struct {
		name    string
		sources []migration079FactSet
	}{
		{"split", []migration079FactSet{amount, script}},
		{"repeated-reference", []migration079FactSet{both, both}},
		{"repeated-data", []migration079FactSet{amount, script, both}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values, scripts, err := migration079VerifyFacts(root, h, hash, []uint32{1}, txs, tc.sources...)
			if err != nil || values != 1 || scripts != 1 {
				t.Fatalf("values=%d scripts=%d error=%v", values, scripts, err)
			}
		})
	}
	// No staged body is available to break a tie. A disagreement or a
	// correctly hashed page at another position must still fail closed.
	for _, tc := range []struct {
		name    string
		sources []migration079FactSet
	}{
		{"value-conflict", []migration079FactSet{both, page(hash, outputFactRow{Value: &one})}},
		{"script-conflict", []migration079FactSet{page(hash, outputFactRow{Script: &nonempty}), both}},
		{"wrong-output", []migration079FactSet{page(hash, outputFactRow{Vout: 1, Value: &zero})}},
		{"wrong-block", []migration079FactSet{page(recipeStoreHash([]byte("other block")), outputFactRow{Script: &empty})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := migration079VerifyFacts(root, h, hash, []uint32{1}, nil, tc.sources...); err == nil {
				t.Fatal("accepted inconsistent fact evidence")
			}
		})
	}
}
