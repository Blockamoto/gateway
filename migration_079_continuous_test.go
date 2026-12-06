package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Extend the frozen 60a085a GWRAW3/GWC3 fixture with Genesis in a second
// segment. Body order on disk need not be chain order.
func migration079ContinuousGenesis(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "indexes", "blocks", "segments-v3")
	cat := filepath.Join(dir, "catalog00000000.dat")
	slots, err := os.ReadFile(cat)
	if err != nil || len(slots) != 256 {
		t.Fatal("unexpected existing catalogue", err)
	}
	raw := testGenesisBlockPayload(t)
	hash := hash256(raw[:80])
	digest := sha256.Sum256(raw)
	frame := make([]byte, 52)
	copy(frame, "GWRAW3\r\n")
	binary.LittleEndian.PutUint32(frame[8:], uint32(len(raw)))
	copy(frame[20:], hash[:])
	row := slots[:128]
	copy(row, "GWC3")
	copy(row[12:], hash[:])
	binary.LittleEndian.PutUint32(row[44:], 1)
	binary.LittleEndian.PutUint32(row[76:], 1)
	binary.LittleEndian.PutUint32(row[88:], uint32(len(raw)))
	copy(row[92:], digest[:])
	binary.LittleEndian.PutUint32(row[124:], crc32.ChecksumIEEE(row[:124]))
	if err := os.WriteFile(filepath.Join(dir, "blk00000001.dat"), append(frame, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cat, slots, 0600); err != nil {
		t.Fatal(err)
	}
}

// The sparse and sequential 0.7.9 writers share the ordered locator
// payload and dependency fingerprint. The continuous writer changes From
// and PreviousCommitment before hashing the checkpoint. The frozen expected
// tip was computed independently over the compact wire JSON.
func migration079ContinuousFixture(t *testing.T, root, fault string) {
	t.Helper()
	var genesis, tip indexBatch
	if err := json.Unmarshal([]byte(migration079Locator0), &genesis); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(migration079Locator1), &tip); err != nil {
		t.Fatal(err)
	}
	c := &tip.Checkpoint
	c.From = 0
	c.PreviousCommitment = genesis.Checkpoint.Commitment
	c.Commitment = checkpointHash(*c)
	if c.Commitment != "3b3034e011881affbaf3eb53171b35d4ee06a891099430319ab4c7ddf37238b7" {
		t.Fatal("legacy locator wire identity changed", c.Commitment)
	}
	switch fault {
	case "legacy-ids":
		d, err := findIndexDefinition("tx-locator")
		if err != nil {
			t.Fatal(err)
		}
		old := legacyIndexDefinition(d)
		g := &genesis.Checkpoint
		g.Version, g.RuleHash = old.Version, old.RuleHash
		genesis.Bitcoin = &bitcoinIndexBlock{TxIDs: []string{genesis.TransactionLocator.Block.Transactions[0].TxID}}
		genesis.TransactionLocator = nil
		g.DependencyFingerprint = indexDigest(struct{ Block, Parser, Reference string }{g.BlockHash, inscriptionParserProfile, inscriptionReferenceCommit})
		g.RecordsHash = batchRecordsHash(genesis)
		g.Commitment = checkpointHash(*g)
		c.PreviousCommitment = g.Commitment
	case "bad-unretained":
		genesis.TransactionLocator.Block.Transactions[0].TxID = strings.Repeat("a", 64)
		genesis.Checkpoint.RecordsHash = batchRecordsHash(genesis)
		genesis.Checkpoint.Commitment = checkpointHash(genesis.Checkpoint)
		c.PreviousCommitment = genesis.Checkpoint.Commitment
	case "short-prefix":
		c.PreviousCommitment = ""
	case "bad-dependency":
		c.DependencyFingerprint = strings.Repeat("f", 64)
	case "missing-parent":
		c.PreviousCommitment = strings.Repeat("b", 64)
	case "wrong-previous-block":
		tip.PreviousBlockHash = strings.Repeat("c", 64)
	case "wrong-txid":
		tip.TransactionLocator.Block.Transactions[0].TxID = strings.Repeat("a", 64)
	}
	c.RecordsHash = batchRecordsHash(tip)
	c.Commitment = checkpointHash(*c)
	dir := filepath.Join(root, "indexes", "tx-locator")
	if fault == "damaged-parent" {
		// Corrupt a row in the non-overlapping prefix without changing its
		// recorded identity. Checking only the retained tip must not pass.
		genesis.TransactionLocator.Block.Transactions[0].TxID = strings.Repeat("d", 64)
	}
	for _, b := range []indexBatch{genesis, tip} {
		if err := atomicWriteJSON(filepath.Join(dir, "commits", b.Checkpoint.Commitment+".json"), b); err != nil {
			t.Fatal(err)
		}
	}
	if fault != "no-head" {
		head := indexHead{LocatorLayout: "packed-buckets-v1", Commitment: c.Commitment, Retention: "ephemeral"}
		if fault == "bad-layout" {
			head.LocatorLayout = "unknown-v2"
		}
		if fault == "wrong-layer" {
			head.TXIOLayersSchema = 1
		}
		if err := atomicWriteJSON(filepath.Join(dir, "head.json"), head); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMigration079CompareContinuousLocator(t *testing.T) {
	for _, tc := range []struct{ name, expected string }{
		{"both-retained", "matched"}, {"tip-only", "partial"}, {"no-head", "unavailable"},
		{"legacy-ids", "matched"}, {"bad-layout", ""}, {"wrong-layer", ""}, {"short-prefix", ""}, {"bad-dependency", ""}, {"bad-unretained", ""},
		{"missing-parent", ""}, {"damaged-parent", ""}, {"wrong-previous-block", ""}, {"wrong-txid", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := migration079Fixture(t)
			migration079RetainOne(t, a)
			if tc.name == "both-retained" || tc.name == "legacy-ids" {
				migration079ContinuousGenesis(t, a.dataDir)
			}
			// Stage after constructing even the bad cases. Otherwise compare could
			// fail merely because the receipt recorded a different inventory.
			migration079ContinuousFixture(t, a.dataDir, tc.name)
			before := migration079Files(t, a.dataDir)
			stage := filepath.Join(t.TempDir(), "comparison")
			run := func(action string, w io.Writer) error {
				return runMigration079([]string{action, "-source", a.dataDir, "-stage", stage}, w)
			}
			if err := run("stage", io.Discard); err != nil {
				t.Fatal("stage", err)
			}
			baseline := migration079Files(t, stage)
			var buf bytes.Buffer
			err := run("compare", &buf)
			if !reflect.DeepEqual(before, migration079Files(t, a.dataDir)) || !reflect.DeepEqual(baseline, migration079Files(t, stage)) {
				t.Fatal("comparison mutated one of its inputs")
			}
			if tc.expected == "" {
				if err == nil || buf.Len() != 0 {
					t.Fatalf("expected refusal without a success report, got %v %s", err, &buf)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var report migration079Comparison
			if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			layer := report.ContinuousLocator
			if layer.State != tc.expected || report.Locator.ComparedBlocks != 0 {
				t.Fatalf("wrong coverage or sparse leakage: %+v", report)
			}
			if tc.expected == "unavailable" {
				if layer.LegacyBlocks != 0 || layer.ComparedBlocks != 0 || layer.ComparedRows != 0 {
					t.Fatal("orphan commits counted", layer)
				}
				return
			}
			if layer.LegacyBlocks != 2 || layer.StageOnlyBlocks != 0 || layer.ComparedBlocks != layer.ComparedRows {
				t.Fatal(layer)
			}
			if tc.expected == "partial" {
				if layer.ComparedBlocks != 1 || layer.LegacyOnlyBlocks != 1 || layer.FirstLegacyOnly == nil || *layer.FirstLegacyOnly != 0 {
					t.Fatal(layer)
				}
			} else if layer.ComparedBlocks != 2 || layer.LegacyOnlyBlocks != 0 || layer.FirstLegacyOnly != nil {
				t.Fatal(layer)
			}
		})
	}
}
