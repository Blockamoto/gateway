package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Build optional acceleration files separately from the two frozen commits.
// In the conflicting cases the wrong position is encoded before calculating
// the CRC and receipt. Integrity checks alone cannot detect those mismatches.
func migration079ReverseFixture(t *testing.T, root, mode string) {
	t.Helper()
	migration079ContinuousFixture(t, root, "")
	dir := filepath.Join(root, "indexes", "tx-locator")
	head, _, err := migration079ContinuousHead(dir, "tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	if mode == "legacy" || mode == "legacy-damage" || mode == "legacy-conflict" {
		head.LocatorLayout = ""
		if err := atomicWriteJSON(filepath.Join(dir, "head.json"), head); err != nil {
			t.Fatal(err)
		}
	}
	def, err := findIndexDefinition("tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	s := &indexStore{dir: dir, profileRoot: root, definition: def, head: head}
	for commit := head.Commitment; commit != ""; {
		raw, err := os.ReadFile(filepath.Join(dir, "commits", commit+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var b indexBatch
		if err = json.Unmarshal(raw, &b); err != nil {
			t.Fatal(err)
		}
		h := b.Checkpoint.Height
		row := indexLocatorRecord{TxID: b.TransactionLocator.Block.Transactions[0].TxID, Commit: commit, Height: h, TxIndex: 0}
		commit = b.Checkpoint.PreviousCommitment
		if mode == "missing" || mode == "partial" && h == 0 {
			continue
		}
		if h == 1 && (mode == "packed-conflict" || mode == "legacy-conflict") {
			row.TxIndex = 1
		}
		enc, err := encodeIndexLocator(row)
		if err != nil {
			t.Fatal(err)
		}
		var path string
		if head.LocatorLayout == "" || mode == "mixed" && h == 0 {
			path, err = graphShardPath(dir, s.locatorKind(), row.TxID)
			if err == nil {
				err = s.appendBitcoinLocatorRecords(path, [][]byte{enc})
			}
		} else {
			path, err = s.packedLocatorPath(row.TxID)
			if err == nil {
				err = s.appendPackedLocatorGroups(context.Background(), map[string][]byte{row.TxID[:4]: enc}, false)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if h == 1 && (mode == "legacy-damage" || mode == "packed-damage") {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)-1] ^= 0x01
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestMigration079CompareReverse(t *testing.T) {
	for _, tc := range []struct {
		mode, state               string
		checked, matched, missing int64
	}{
		{"legacy", "matched", 2, 2, 0},
		{"packed", "matched", 2, 2, 0},
		{"mixed", "matched", 2, 2, 0},
		{"missing", "missing", 2, 0, 2},
		{"partial", "partial", 2, 1, 1},
		{"headers-only", "no_overlap", 0, 0, 0},
		{"legacy-damage", "", 0, 0, 0},
		{"packed-damage", "", 0, 0, 0},
		{"legacy-conflict", "", 0, 0, 0},
		{"packed-conflict", "", 0, 0, 0},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			a := migration079Fixture(t)
			if tc.mode != "headers-only" {
				migration079RetainOne(t, a)
				migration079ContinuousGenesis(t, a.dataDir)
			}
			migration079ReverseFixture(t, a.dataDir, tc.mode)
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
				t.Fatal("comparison changed source or stage")
			}
			if tc.state == "" {
				if err == nil || out.Len() != 0 {
					t.Fatalf("expected refusal without partial report: %v %s", err, &out)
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
			layer := report.ContinuousLocator
			r := layer.Reverse
			if r == nil || r.State != tc.state || r.Checked != tc.checked || r.Matched != tc.matched || r.Missing != tc.missing {
				t.Fatalf("unexpected reverse evidence: %+v", r)
			}
			if layer.ComparedRows != tc.checked || tc.checked == 2 && layer.State != "matched" {
				t.Fatalf("reverse check changed forward coverage: %+v", layer)
			}
		})
	}
}

func TestMigration079ReverseIncarnations(t *testing.T) {
	root := t.TempDir()
	d, err := findIndexDefinition("tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	reader := &indexStore{dir: filepath.Join(root, "indexes", "tx-locator"), profileRoot: root, definition: d, head: indexHead{LocatorLayout: indexLocatorPackedLayout}}
	id := indexDigest("duplicate txid")
	a := indexLocatorRecord{TxID: id, Commit: indexDigest("first"), Height: 1}
	b := indexLocatorRecord{TxID: id, Commit: indexDigest("second"), Height: 9, TxIndex: 4}
	stale := a
	stale.Commit = indexDigest("orphan")
	path, err := graphShardPath(reader.dir, reader.locatorKind(), id)
	if err != nil {
		t.Fatal(err)
	}
	appendRows := func(rows ...indexLocatorRecord) {
		t.Helper()
		var raw [][]byte
		for _, row := range rows {
			enc, err := encodeIndexLocator(row)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, enc)
		}
		if err := reader.appendBitcoinLocatorRecords(path, raw); err != nil {
			t.Fatal(err)
		}
	}
	sample := migration079ReverseSample{eligible: 2, positions: []indexLocatorRecord{b, a}}
	appendRows(stale, b, b)
	report, err := sample.verify(reader)
	if err != nil || report.State != "partial" || report.Positions[0].Found || !report.Positions[1].Found {
		t.Fatal(report, err)
	}
	appendRows(a)
	report, err = sample.verify(reader)
	if err != nil || report.Matched != 2 {
		t.Fatal(report, err)
	}
	bad := a
	bad.Height++
	encoded, err := encodeIndexLocator(bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.appendPackedLocatorGroups(context.Background(), map[string][]byte{id[:4]: encoded}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := sample.verify(reader); err == nil {
		t.Fatal("valid legacy row hid a contradictory packed height")
	}
}

func TestMigration079ReverseBound(t *testing.T) {
	var sample migration079ReverseSample
	for h := int64(2); h >= 0; h-- {
		b := indexBatch{Checkpoint: indexCheckpoint{Height: h}, Bitcoin: &bitcoinIndexBlock{TxIDs: make([]string, 1000)}}
		sample.add(b)
	}
	if sample.eligible != 3000 || len(sample.positions) != migration079ReverseLimit {
		t.Fatal(sample)
	}
	for i, pos := range sample.positions {
		if i < 8 && (pos.Height != 2 || pos.TxIndex != i) || i >= 8 && (pos.Height != 0 || pos.TxIndex != 1000-16+i) {
			t.Fatal(i, pos)
		}
	}
}
