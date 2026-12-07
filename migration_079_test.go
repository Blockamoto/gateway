package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func migration079Files(t *testing.T, dir string) map[string]string {
	t.Helper()
	result := map[string]string{}
	if err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			result[path] = recipeStoreHash(data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

// Frozen 60a085a layout, written without starting a profile or using the
// current segment writer. The first height is intentionally unretained.
func migration079Fixture(t *testing.T) *app {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "headers", "headers.bin")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	headers := append(bytes.Clone(testGenesisBlockPayload(t)[:80]), mainnetBlockOne(t)[:80]...)
	if err := os.WriteFile(file, headers, 0600); err != nil {
		t.Fatal(err)
	}
	return &app{dataDir: root, headersPath: file}
}
func migration079RetainOne(t *testing.T, a *app) {
	t.Helper()
	raw := mainnetBlockOne(t)
	hash := hash256(raw[:80])
	digest := sha256.Sum256(raw)
	frame := make([]byte, 52)
	copy(frame, "GWRAW3\r\n")
	binary.LittleEndian.PutUint32(frame[8:], uint32(len(raw)))
	binary.LittleEndian.PutUint64(frame[12:], 1)
	copy(frame[20:], hash[:])
	catalog := make([]byte, 256)
	row := catalog[128:]
	copy(row, "GWC3")
	binary.LittleEndian.PutUint64(row[4:], 1)
	copy(row[12:], hash[:])
	binary.LittleEndian.PutUint32(row[44:], 1)
	binary.LittleEndian.PutUint32(row[88:], uint32(len(raw)))
	copy(row[92:], digest[:])
	binary.LittleEndian.PutUint32(row[124:], crc32.ChecksumIEEE(row[:124]))
	dir := filepath.Join(a.dataDir, "indexes", "blocks", "segments-v3")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blk00000000.dat"), append(frame, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog00000000.dat"), catalog, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(a.dataDir, "indexes", "legacy-ledger"), 0700); err != nil {
		t.Fatal(err)
	}
}
func TestMigration079SparseRoundtrip(t *testing.T) {
	a := migration079Fixture(t)
	migration079RetainOne(t, a)
	raw := mainnetBlockOne(t)
	hash := hash256(raw[:80])
	before := migration079Files(t, a.dataDir)
	stage := filepath.Join(t.TempDir(), "comparison")
	run := func(command string, expected bool) migration079Manifest {
		t.Helper()
		var buf bytes.Buffer
		args := []string{command}
		if command != "rollback" {
			args = append(args, "-source", a.dataDir)
		}
		if command != "inventory" {
			args = append(args, "-stage", stage)
		}
		err := runMigration079(args, &buf)
		if (err == nil) != expected {
			t.Fatalf("%s: %v, %s", command, err, buf.String())
		}
		var m migration079Manifest
		if expected && command != "rollback" {
			if err := json.Unmarshal(buf.Bytes(), &m); err != nil || m.Checksum != m.digest() {
				t.Fatal(err, m)
			}
		}
		return m
	}
	inventory := run("inventory", true)
	if inventory.Evidence.HeaderCount != 2 || inventory.Evidence.BodyCount != 1 || inventory.Evidence.Transactions != 1 || inventory.Evidence.Outputs != 1 || inventory.Evidence.Inputs != 1 || inventory.Evidence.SpendReferences != 0 || !recipeStoreHashValid(inventory.Evidence.OrderedIOSHA256) || len(inventory.InventoryOnly) == 0 || !reflect.DeepEqual(inventory.Evidence.BodyGaps, []bTrackRange{{Start: 0, End: 0}}) {
		t.Fatal(inventory)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatal("inventory wrote a stage")
	}
	m := run("stage", true)
	if m.Projection == nil || m.Projection.Recipe != migration079Recipe || !reflect.DeepEqual(m.Evidence, inventory.Evidence) {
		t.Fatal(m)
	}
	run("stage", false)
	verified := run("verify", true)
	if verified.Checksum != m.Checksum {
		t.Fatal("verification changed manifest")
	}
	root := filepath.Join(stage, "profile")
	if _, err := os.Stat(filepath.Join(root, "indexes", "legacy-ledger")); !os.IsNotExist(err) {
		t.Fatal("legacy layer copied")
	}
	store, err := openBTrackStore(root, m.Projection.ID, m.Projection.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := store.Read(context.Background(), 0, genesisHashDisplay); err != nil || found {
		t.Fatal("gap became a receipt", err)
	}
	if _, _, found, err := store.Read(context.Background(), 1, reverseHex(hash[:])); err != nil || !found {
		t.Fatal("missing staged data", err)
	}
	staged := migration079Reopen(t, root)
	e := *m.Projection
	block, err := parseBlockDetailed(1, reverseHex(hash[:]), nil, raw, "block one", false)
	if err != nil {
		t.Fatal(err)
	}
	id := block.Transactions[0].TxID
	view := txioTestQuery(t, staged, e, "outpoint="+id+":0&from=0&to=1", 200)
	if len(view.Creations) != 1 || view.State != "unknown" || len(view.Spends) != 0 || view.Covered != 1 || view.Missing != 1 || view.FirstMissing == nil || *view.FirstMissing != 0 {
		t.Fatal(view)
	}
	created := view.Creations[0]
	if created.Amount == nil || *created.Amount != 5000000000 || created.Script == nil || *created.Script != block.Transactions[0].Outputs[0].ScriptPubKey {
		t.Fatal(created)
	}
	for bottle, value := range map[string]string{"transaction_ids": id, "locking_scripts": *created.Script, "amounts": "5000000000"} {
		got, err := staged.lookupBTrack(context.Background(), bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: bottle, Value: value, From: 0, To: 1})
		if err != nil || got.Total != 1 || got.Covered != 1 || got.Missing != 1 || len(got.Matches) != 1 || got.Matches[0].TxID != id || got.Matches[0].Height != 1 {
			t.Fatal(bottle, got, err)
		}
	}
	run("verify", true)
	if err := os.WriteFile(filepath.Join(root, "headers", "headers.bin"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	run("verify", false)
	run("rollback", true)
	run("verify", false)
	run("rollback", false)
	if after := migration079Files(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("source changed", before, after)
	}
}
func TestMigration079ClosedOnUnsupportedInput(t *testing.T) {
	a := migration079Fixture(t)
	if err := runMigration079([]string{"stage", "-source", a.dataDir, "-stage", filepath.Join(a.dataDir, "new")}, io.Discard); err == nil {
		t.Fatal("accepted nested stage")
	}
	if err := os.MkdirAll(rawSegmentDir(a.dataDir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rawBodyCatalogHeightPath(a.dataDir, 0), bytes.Repeat([]byte{1}, 128), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runMigration079([]string{"inventory", "-source", a.dataDir}, io.Discard); err == nil {
		t.Fatal("accepted damaged catalog")
	}
	if err := os.WriteFile(headerAppendMarkerPath051(a.headersPath), []byte("interrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	before := migration079Files(t, a.dataDir)
	if _, err := migration079Headers(a.dataDir); err == nil {
		t.Fatal("append marker ignored")
	}
	if !reflect.DeepEqual(before, migration079Files(t, a.dataDir)) {
		t.Fatal("source repaired")
	}
}

func migration079Reopen(t *testing.T, root string) *app {
	t.Helper()
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin"), settings: appSettings{NetworkDisabled: true, CoreDisabled: true, CoreMountDisabled: true}}
	t.Cleanup(a.registerBRecipeRoutes(http.NewServeMux()))
	return a
}

// Test the projection and both lookups independently of the full-chain
// inventory test. The repository's real block 170 fixture has no intervening
// headers. Never issue a migration receipt for this isolated block.
func TestMigration079SpendDirection(t *testing.T) {
	a := migration079Fixture(t)
	raw, err := hex.DecodeString(recipeVerifiedBlock170Hex)
	if err != nil {
		t.Fatal(err)
	}
	hash := hash256(raw[:80])
	block, err := parseBlockDetailed(170, reverseHex(hash[:]), raw[:80], raw, "block 170", false)
	if err != nil || !integrityVerified(block) {
		t.Fatal(err)
	}
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], 170*80)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	ctx := context.Background()
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "imported-links-079", Title: "Test spend", Recipe: migration079Recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	publishBLookupTest(t, a, e, store, block, nil)
	stop()
	reopened := migration079Reopen(t, a.dataDir)
	store, err = openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	payload, _, ok, err := store.Read(ctx, 170, block.Hash)
	var result bTrackResult
	if err != nil || !ok || json.Unmarshal(payload, &result) != nil {
		t.Fatal(err)
	}
	if err = migration079CheckRows(e, block, result); err != nil {
		t.Fatal(err)
	}
	tx := block.Transactions[1]
	old := t.TempDir()
	legacy := migration079WriteFrozen(t, old, migration079Spender170, false)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	d, err := findIndexDefinition("txo-spender")
	if err != nil {
		t.Fatal(err)
	}
	reader := &indexStore{profileRoot: old, definition: d, dir: filepath.Join(old, "indexes", "browse", "txo-spender")}
	fields, err := bTXIOSources(e)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the real outpoint in the bridge while varying only the claimed
	// position and its anchor. The fixture has a header gap at height 9.
	positioned := func(height int64) indexBatch {
		t.Helper()
		var b indexBatch
		var bridge txioTranslationBlock
		if err := json.Unmarshal([]byte(migration079Spender170), &b); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(migration079Bridge170), &bridge); err != nil {
			t.Fatal(err)
		}
		sum := hash256(headers[height*80 : height*80+80])
		anchor := reverseHex(sum[:])
		output := outputCoordinate(0, 0, height)
		bridge.Parents = []txioTranslationParent{{TxID: tx.Inputs[0].PrevTxID, Output: output, BlockHash: anchor}}
		data, err := json.Marshal(bridge)
		if err != nil {
			t.Fatal(err)
		}
		p := b.Spenders
		p.Rows[0].Output = output
		p.PendingTranslations = nil
		p.CreationAnchors = map[string]string{strconv.FormatInt(height, 10): anchor}
		p.LocatorRef = recipeStoreHash(data)
		if err := atomicWriteBytes(filepath.Join(reader.txioTranslationStore().dir, "commits", p.LocatorRef+".json"), data); err != nil {
			t.Fatal(err)
		}
		return b
	}

	publishBLookupTest(t, reopened, e, store, recipeVerifiedGenesis(t), nil)
	t.Run("sparse", func(t *testing.T) {
		// Block 9 is absent. Use block 1's single-output shape with the real
		// predecessor ID as a synthetic staged inventory for the positive case.
		raw := mainnetBlockOne(t)
		sum := hash256(raw[:80])
		one, err := parseBlockDetailed(1, reverseHex(sum[:]), raw[:80], raw, "block 1", false)
		if err != nil {
			t.Fatal(err)
		}
		publishBLookupTest(t, reopened, e, store, one, func(r *bTrackResult) {
			r.Transactions[0].ID = tx.Inputs[0].PrevTxID
			id := json.RawMessage(strconv.Quote(r.Transactions[0].ID))
			for _, row := range r.Rows {
				row.Fields["txid"] = id
				if string(row.Fields["bottle"]) == `"transaction_ids"` {
					row.Fields["value"] = id
				}
			}
		})
		ranges := []bTrackRange{{Start: 0, End: 1}, {Start: 170, End: 170}}
		for _, tc := range []struct {
			name string
			b    indexBatch
			want migration079SpendCoverage
			fail string
		}{
			{"unpositioned", legacy, migration079SpendCoverage{UnresolvedInputs: 1}, ""},
			{"unavailable", positioned(9), migration079SpendCoverage{FullyPositionedBlocks: 1, UnavailableFunding: 1}, ""},
			{"matched", positioned(1), migration079SpendCoverage{FullyPositionedBlocks: 1, MatchedFunding: 1}, ""},
			{"wrong Genesis position", positioned(0), migration079SpendCoverage{}, "funding position differs at height 0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				b := tc.b
				c := &b.Checkpoint
				if b.Spenders.CreationAnchors != nil {
					c.DependencyFingerprint = indexDigest(b.Spenders.CreationAnchors)
					c.RecordsHash = batchRecordsHash(b)
					c.Commitment = checkpointHash(*c)
					if err := atomicWriteJSON(filepath.Join(reader.dir, "commits", c.Commitment+".json"), b); err != nil {
						t.Fatal(err)
					}
				}
				var layer migration079ComparisonLayer
				check := &migration079SpendCheck{layer: &layer}
				beforeSource, beforeStage := migration079Files(t, old), migration079Files(t, a.dataDir)
				hit, n, err := migration079CompareHeight(reader, store, fields, migration079Member{Commit: c.Commitment}, headers, 170, ranges, check)
				if !reflect.DeepEqual(beforeSource, migration079Files(t, old)) || !reflect.DeepEqual(beforeStage, migration079Files(t, a.dataDir)) {
					t.Fatal("funding comparison changed source or stage")
				}
				if tc.fail != "" {
					if err == nil || !strings.Contains(err.Error(), tc.fail) {
						t.Fatalf("expected %q, got %v", tc.fail, err)
					}
					return
				}
				if err != nil || !hit || n != 1 || layer.SpendEvidence == nil || *layer.SpendEvidence != tc.want {
					t.Fatalf("sparse spend: hit=%v rows=%d evidence=%+v err=%v", hit, n, layer.SpendEvidence, err)
				}
			})
		}
	})

	// A native chain may begin at 170. Its predecessor is known by txid
	// without a resolved block position. Compare the spend in both cases,
	// even when the historical writer did not claim complete link coverage.
	t.Run("continuous", func(t *testing.T) {
		m := migration079Manifest{Source: old, Evidence: migration079Evidence{HeaderCount: 171, BodyCount: 1, BodyRanges: []bTrackRange{{Start: 170, End: 170}}}}
		dir := filepath.Join(old, "indexes", "txo-spender")
		compare := func(b indexBatch) (migration079ComparisonLayer, error) {
			t.Helper()
			c := &b.Checkpoint
			c.DependencyFingerprint = indexDigest(struct{ Block, Parser, Reference string }{c.BlockHash, "gateway-inscription-occurrence-v1", "03c9b87b14fe1e2c38191b860a08988345ec4e5f"})
			c.RecordsHash = batchRecordsHash(b)
			c.Commitment = checkpointHash(*c)
			head := indexHead{Commitment: c.Commitment, Retention: "ephemeral", TXIOLayersSchema: 1, TXIOLayersComplete: true}
			updateTXIOLayerCoverage(&head, b)
			head.TXIOLayersHash = txioLayerCoverageHash(head)
			if err := atomicWriteJSON(filepath.Join(dir, "commits", c.Commitment+".json"), b); err != nil {
				t.Fatal(err)
			}
			if err := atomicWriteJSON(filepath.Join(dir, "head.json"), head); err != nil {
				t.Fatal(err)
			}
			var layer migration079ComparisonLayer
			err := migration079Continuous("txo-spender", m, headers, store, fields, &layer)
			return layer, err
		}
		layer, err := compare(legacy)
		if err != nil || layer.State != "matched" || layer.ComparedBlocks != 1 || layer.ComparedRows != 1 || layer.SpendEvidence == nil || layer.SpendEvidence.UnresolvedInputs != 1 || layer.SpendEvidence.FullyPositionedBlocks != 0 {
			t.Fatalf("continuous pending spend: %+v evidence=%+v err=%v", layer, layer.SpendEvidence, err)
		}
		// Rehash both records and checkpoint so only the staged spend exposes
		// the false predecessor, rather than a stale commitment.
		var wrong indexBatch
		if err := json.Unmarshal([]byte(migration079Spender170), &wrong); err != nil {
			t.Fatal(err)
		}
		wrong.Spenders.PendingTranslations[0].PrevTxID = strings.Repeat("a", 64)
		if _, err := compare(wrong); err == nil || !strings.Contains(err.Error(), "spend differs at transaction 1 input 0") {
			t.Fatalf("expected staged predecessor mismatch, got %v", err)
		}

		layer, err = compare(positioned(9))
		if err != nil || layer.ComparedRows != 1 || layer.SpendEvidence == nil || layer.SpendEvidence.FullyPositionedBlocks != 1 || layer.SpendEvidence.UnresolvedInputs != 0 || layer.SpendEvidence.UnavailableFunding != 1 || layer.SpendEvidence.MatchedFunding != 0 {
			t.Fatalf("positioned spend without funding body: %+v evidence=%+v err=%v", layer, layer.SpendEvidence, err)
		}
		m.Evidence.BodyCount++
		m.Evidence.BodyRanges = append([]bTrackRange{{Start: 0, End: 0}}, m.Evidence.BodyRanges...)
		if _, err := compare(positioned(0)); err == nil || !strings.Contains(err.Error(), "funding position differs at height 0") {
			t.Fatalf("expected staged funding position mismatch, got %v", err)
		}
	})
	point := tx.Inputs[0].PrevTxID + ":0"
	for _, query := range []string{"outpoint=" + point, "height=170&tx_index=1&input_index=0"} {
		v := txioTestQuery(t, reopened, e, "from=170&to=170&"+query, 200)
		if v.Outpoint != point || v.State != "spent" || len(v.Spends) != 1 || len(v.Creations) != 0 || v.Spends[0].ID != tx.TxID || v.Spends[0].Input == nil || *v.Spends[0].Input != 0 {
			t.Fatal(v)
		}
	}
	for _, row := range result.Rows {
		if string(row.Fields["bottle"]) == "\"amounts\"" {
			row.Fields["value"] = json.RawMessage("\"0\"")
			break
		}
	}
	if migration079CheckRows(e, block, result) == nil {
		t.Fatal("accepted altered amount")
	}
}
