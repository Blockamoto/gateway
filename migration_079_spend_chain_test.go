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

// Frozen mainnet vectors from the continuous writer's wire layout at 60a085a.
// SHA-256 digests were calculated independently over compact JSON. Unlike a
// sparse spender, the dependency commits to the block, parser and reference.
const (
	migration079SpendBridge0   = `{"schema":1,"height":0,"block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f","transactions":[{"txid":"4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b","tx_index":0,"output_count":1,"coinbase":true}]}`
	migration079SpendChain0    = `{"spenders":{"version":3,"rows":[],"transaction_count":1,"output_counts":[1],"locator_ref":"ebcfc682dbf0b102b7c9d4af620f124e65ab27d4c18df3ee06b0fb1fa6b82f3e"},"checkpoint":{"schema":1,"definition":"txo-spender","version":1,"rule_hash":"ee7c456419630faab86e3794fdeaebf4e3b1fca14e15d1ef3933133aa7dc2cce","network":"bitcoin-mainnet","from":0,"height":0,"block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f","previous_commitment":"","dependency_fingerprint":"99dc2f8be68fdfec4d8f4a0b8ca7e9873f03503a0e4e5295850e4b108534cc9a","records_hash":"5682dccdf0b5809358a5282364b097710d025cc9b6f2863a4fbf56c34dfaf044","commitment":"b6d62d16d13867a81f364a2ae0bf862bef7d816f4fb7d93e732d2a5e28c6f92b"},"previous_block_hash":"0000000000000000000000000000000000000000000000000000000000000000"}`
	migration079SpendChain1    = `{"spenders":{"version":3,"rows":[],"transaction_count":1,"output_counts":[1],"locator_ref":"d243c48c57c7ff944bab4eda35499c35119145a01b73285e86ef478dbf05b697"},"checkpoint":{"schema":1,"definition":"txo-spender","version":1,"rule_hash":"ee7c456419630faab86e3794fdeaebf4e3b1fca14e15d1ef3933133aa7dc2cce","network":"bitcoin-mainnet","from":0,"height":1,"block_hash":"00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048","previous_commitment":"b6d62d16d13867a81f364a2ae0bf862bef7d816f4fb7d93e732d2a5e28c6f92b","dependency_fingerprint":"48e61e0e1f8ed8924e5f4af2b2e0b08ece1bcc6a67a6debcbb1d69658c6eebb6","records_hash":"d23a4958b70eca2a1d939dbaf4b3295a1c15be30326527dd57e5a0dfadac967a","commitment":"345e365f1c255e15bf4b5eae1056e55668991ed82c716e49d8d93d249ab751f2"},"previous_block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"}`
	migration079SpendChainHead = `{"txio_layers_schema":1,"txio_layers":{"txio-links":[{"from":0,"to":1}]},"txio_layers_complete":true,"txio_layers_hash":"3c49ed2c2ff4cfbcc073a0f0c5b965657808fcb288f53b9ddfdbcf2e7a352b9e","commitment":"345e365f1c255e15bf4b5eae1056e55668991ed82c716e49d8d93d249ab751f2","retention":"ephemeral","published":false}`
)

func migration079SpendChainFixture(t *testing.T, root, fault string) {
	t.Helper()
	dir := filepath.Join(root, "indexes", "txo-spender")
	bridges := filepath.Join(root, "indexes", "tx-locator", "txio-translation-v1", "commits")
	write := func(path, raw string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var head indexHead
	if err := json.Unmarshal([]byte(migration079SpendChainHead), &head); err != nil {
		t.Fatal(err)
	}
	for i, raw := range []string{migration079SpendChain0, migration079SpendChain1} {
		var b indexBatch
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			t.Fatal(err)
		}
		c := &b.Checkpoint
		bridge := []string{migration079SpendBridge0, migration079Bridge1}[i]
		if i == 0 {
			switch fault {
			case "missing-parent":
				continue
			case "corrupt-bridge":
				bridge = strings.Replace(bridge, "4a5e1e4b", "aaaaaaaa", 1)
			}
		}
		if i == 1 && fault == "sparse-dependency" {
			var sparse indexBatch
			if err := json.Unmarshal([]byte(migration079Spender1), &sparse); err != nil {
				t.Fatal(err)
			}
			c.DependencyFingerprint = sparse.Checkpoint.DependencyFingerprint
			c.Commitment = checkpointHash(*c)
			head.Commitment = c.Commitment
			head.TXIOLayersHash = txioLayerCoverageHash(head)
			if err := atomicWriteJSON(filepath.Join(dir, "commits", c.Commitment+".json"), b); err != nil {
				t.Fatal(err)
			}
		} else {
			write(filepath.Join(dir, "commits", c.Commitment+".json"), raw)
		}
		if i != 0 || fault != "missing-bridge" {
			write(filepath.Join(bridges, b.Spenders.LocatorRef+".json"), bridge)
		}
	}
	switch fault {
	case "orphan":
		return
	case "bad-layer-hash":
		head.TXIOLayersHash = strings.Repeat("a", 64)
	case "bad-layer-interval":
		head.TXIOLayers["txio-links"] = []heightInterval{{From: 0, To: 2}}
		head.TXIOLayersHash = txioLayerCoverageHash(head)
	case "sparse-dependency":
	default:
		write(filepath.Join(dir, "head.json"), migration079SpendChainHead)
		return
	}
	if err := atomicWriteJSON(filepath.Join(dir, "head.json"), head); err != nil {
		t.Fatal(err)
	}
}

func TestMigration079CompareContinuousSpender(t *testing.T) {
	for _, tc := range []struct {
		name, expected string
		bodies         int64
	}{
		{"retained", "matched", 2}, {"tip-only", "partial", 1}, {"headers-only", "no_overlap", 0}, {"orphan", "unavailable", 1},
		{"missing-parent", "", 1}, {"bad-layer-hash", "", 1}, {"bad-layer-interval", "", 1}, {"sparse-dependency", "", 1},
		{"corrupt-bridge", "", 0}, {"missing-bridge", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := migration079Fixture(t)
			if tc.bodies > 0 {
				migration079RetainOne(t, a)
			}
			if tc.bodies == 2 {
				migration079ContinuousGenesis(t, a.dataDir)
			}
			// Build the corrupt case before staging so inventory changes cannot mask
			// skipped verification of the underlying receipts and translation files.
			migration079SpendChainFixture(t, a.dataDir, tc.name)
			original := migration079Files(t, a.dataDir)
			stage := filepath.Join(t.TempDir(), "stage")
			run := func(action string, out io.Writer) error {
				return runMigration079([]string{action, "-source", a.dataDir, "-stage", stage}, out)
			}
			if err := run("stage", io.Discard); err != nil {
				t.Fatal("stage", err)
			}
			baseline := migration079Files(t, stage)
			var out bytes.Buffer
			err := run("compare", &out)
			if !reflect.DeepEqual(original, migration079Files(t, a.dataDir)) || !reflect.DeepEqual(baseline, migration079Files(t, stage)) {
				t.Fatal("comparison changed source or stage")
			}
			if tc.expected == "" {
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
			// Neither coinbase has a spend. Empty row lists still cover their blocks.
			if layer.State != tc.expected || layer.ComparedRows != 0 || report.Spender.LegacyBlocks != 0 || report.ContinuousLocator.LegacyBlocks != 0 {
				t.Fatalf("bad coverage or unrelated membership: %+v", report)
			}
			if tc.expected == "unavailable" {
				if layer.LegacyBlocks != 0 || layer.ComparedBlocks != 0 || layer.StageOnlyBlocks != tc.bodies || layer.MembershipDigest != "" {
					t.Fatal(layer)
				}
				return
			}
			if layer.LegacyBlocks != 2 || layer.ComparedBlocks != tc.bodies || layer.LegacyOnlyBlocks != 2-tc.bodies || layer.StageOnlyBlocks != 0 || !recipeStoreHashValid(layer.MembershipDigest) {
				t.Fatal(layer)
			}
			if tc.bodies < 2 {
				if layer.FirstLegacyOnly == nil || *layer.FirstLegacyOnly != 0 {
					t.Fatal(layer)
				}
			} else if layer.FirstLegacyOnly != nil {
				t.Fatal(layer)
			}
		})
	}
}
