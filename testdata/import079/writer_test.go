// Run only in a disposable checkout of tag v0.7.9. This builds genuine
// legacy stores from the public fixtures. The importer never calls this code.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWrite079Profile(t *testing.T) {
	base := os.Getenv("GATEWAY_079_TEST_OUT")
	if base == "" {
		t.Skip("set GATEWAY_079_TEST_OUT to a new directory")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(base, 0700))
	ctx := context.Background()
	record := func(d indexDefinition) {
		fmt.Println("RULE", d.ID, d.RuleHash, d.Version, d.CheckpointSchema, d.StartHeight, d.ArbitraryStart, d.Network)
		if d.Version == 2 && (d.ID == "inscriptions" || d.ID == "tx-locator") {
			fmt.Println("LEGACY", d.ID, legacyIndexDefinition(d).RuleHash)
		}
	}
	for _, d := range indexDefinitions() {
		record(d)
	}
	for _, id := range []string{inscriptionLocatorIndex, "inscription-numbering"} {
		d, err := findIndexDefinition(id)
		must(err)
		record(d)
	}
	create := func(name string, headers []byte) *app {
		dir := filepath.Join(base, name)
		must(os.MkdirAll(filepath.Join(dir, "headers"), 0700))
		head := filepath.Join(dir, "headers", "headers.bin")
		must(os.WriteFile(head, headers, 0600))
		a := &app{dataDir: dir, headersPath: head, cacheIndex: newCacheIndex(), settings: appSettings{NetworkDisabled: true, CoreDisabled: true, CoreMountDisabled: true}}
		a.primeHeaderStatus()
		if a.getStatus().HeaderCount != int64(len(headers)/80) {
			t.Fatal("old release did not load checked header file")
		}
		return a
	}
	store := func(a *app, id string) *indexStore {
		s, err := openIndexStoreContext(ctx, a.dataDir, id)
		must(err)
		return s
	}
	sample, err := os.ReadFile(os.Getenv("GATEWAY_079_SAMPLE"))
	must(err)
	if fmt.Sprintf("%x", sha256.Sum256(sample)) != "5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f" {
		t.Fatal("wrong mainnet fixture")
	}
	blockID := func(b []byte) string { h := hash256(b); return reverseHex(h[:]) }
	var header []byte
	var views []blockView
	for len(sample) > 0 {
		length := binary.LittleEndian.Uint32(sample[4:8])
		b := sample[8 : 8+length]
		sample = sample[8+length:]
		header = append(header, b[:80]...)
		v, err := parseBlockDetailed(int64(len(views)), blockID(b[:80]), b[:80], b, "test fixture", false)
		must(err)
		views = append(views, v)
	}
	app079 := create("mainnet", header)
	partial := create("sparse", header)
	root := app079.dataDir
	b, tx, sp, sat := store(app079, "blocks"), store(app079, "tx-locator"), store(app079, "txo-spender"), store(app079, "sat-state")
	tx.head.Mode = "lean"
	sp.retainOutputValues, sp.retainOutputScripts = true, true
	sat.retainSatHistory = true
	coin, err := openUTXOStoreContext(ctx, root)
	must(err)
	payment, err := openAddressHistoryStoreContext(ctx, root)
	must(err)
	hashAt := func(n int64) (string, error) { return views[n].Hash, nil }
	for _, v := range views {
		for _, s := range []*indexStore{b, tx, sp, sat} {
			if err := s.appendBlock(v, 0, "ephemeral"); err != nil {
				t.Fatalf("%s at %d: %v", s.definition.ID, v.Height, err)
			}
		}
		must(coin.ApplyBlock(ctx, v))
		must(payment.CommitBlockContext(ctx, v, hashAt))
		if v.Height < 4 || v.Height == 9 || v.Height == 170 {
			_, err := retainVerifiedRawBlock(ctx, partial.dataDir, v, nil)
			must(err)
		}
	}
	must(app079.writeIndexLivePolicy(indexLivePolicy{Index: "utxo-state", Enabled: true, Retention: "pruned"}))
	_, err = buildAddressStateContext(ctx, root, nil)
	must(err)
	t.Log("wrote Bitcoin and Sat data", len(views))
	// Browse-only transaction locators can use old leaves or packed
	// windows. Neither requires ongoing retention of the block body.
	browse := create("points", header)
	_, err = browse.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "tx-locator", Armed: true}}})
	must(err)
	single := browse.newBrowseStore("tx-locator")
	var window indexBrowseTXPointWindow
	for _, height := range []int{0, 9, 170} {
		v := views[height]
		locator, err := singletonBrowseBatch("tx-locator", v, nil)
		must(err)
		_, err = browse.persistBrowseBatch(ctx, "tx-locator", locator)
		must(err)
		point, found, err := readBrowseTXPoint(ctx, browse.dataDir, v.Height)
		must(err)
		if !found {
			t.Fatal("saved point missing", height)
		}
		if height > 0 {
			base := v.Height / indexLocatorBatchBlocks * indexLocatorBatchBlocks
			if len(window.Points) > 0 && base != window.Window {
				must(writeBrowseTXPointWindow(ctx, single, window))
				window = indexBrowseTXPointWindow{}
			}
			window.Window = base
			mergeBrowseTXWindowPoint(&window, point)
		}
	}
	must(writeBrowseTXPointWindow(ctx, single, window))
	t.Log("wrote isolated lookup points and packed window")
	must(browse.ingestSparseOutputLayer(ctx, "txio-values", views[9]))
	must(browse.ingestSparseOutputLayer(ctx, "txio-scripts", views[170]))
	// Legacy display-only trace format. Use the real Genesis position as
	// a bounded record with no continuation and no network lookups.
	first := uint64(0)
	originPoint := satlinePoint{TxID: views[0].Transactions[0].TxID, Height: 0, BlockHash: views[0].Hash, TxIndex: 0}
	must(browse.saveSatlineRecord("sat", "0", "0", satlineResult{Mode: "sat", SatNumber: &first, BirthSatpoint: &originPoint, State: "GENESIS_UNSPENDABLE", Snapshot: &chainSnapshot{Network: "bitcoin-mainnet", Height: 170, Hash: views[170].Hash}, Hops: []satlineHop{}}))
	t.Log("wrote independent value and script selections with a saved Satline trace")
	if os.Getenv("GATEWAY_079_HEADERS") == "" {
		return
	}
	chain, err := os.ReadFile(os.Getenv("GATEWAY_079_HEADERS"))
	must(err)
	const origin = 792435
	if len(chain) < (origin+1)*80 {
		t.Fatal("include checked mainnet headers through height 792435")
	}
	a := create("reveals", chain[:(origin+1)*80])
	raw, err := os.ReadFile(os.Getenv("GATEWAY_079_REVEALS"))
	must(err)
	h := chain[origin*80 : (origin+1)*80]
	block, err := parseBlockDetailed(origin, blockID(h), h, raw, "test fixture", false)
	must(err)
	_, err = retainVerifiedRawBlock(ctx, a.dataDir, block, nil)
	must(err)
	records := store(a, "inscriptions")
	records.head.Mode = "full"
	must(records.appendBlock(block, origin, "ephemeral"))
	batch, err := records.readBatch(records.head.Commitment)
	must(err)
	loc := store(a, inscriptionLocatorIndex)
	must(loc.appendInscriptionLocators(batch, &block, origin, "ephemeral"))
	for _, id := range []string{bitmapStandardDistrictID, bitmapReplayParcelID} {
		svc, err := openBitmapRunConsumer(ctx, a, id)
		must(err)
		err = svc.Apply(ctx, block, nil)
		must(err)
		svc.Close()
	}
	t.Log("wrote inscription and Bitmap data", len(batch.InscriptionCoordinates))
	lean := create("lean", chain[:(origin+1)*80])
	_, err = lean.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "inscriptions", Armed: true}}})
	must(err)
	showIDs := false
	observed, err := singletonBrowseBatchMode(indexRunSelection{Index: "inscriptions", Mode: "lean", ConventionalIDs: &showIDs}, block, nil)
	must(err)
	_, err = lean.persistBrowseBatch(ctx, "inscriptions", observed)
	must(err)
	t.Log("wrote lean coordinate-only observations", len(observed.InscriptionCoordinates))
	// A detached parent proof is genuine evidence, but doesn't grant the
	// absent District history or require a 51,267-block download.
	dir := filepath.Join(filepath.Dir(os.Getenv("GATEWAY_079_REVEALS")), "parcel-0-0")
	if _, err := os.Stat(dir); os.IsNotExist(err) || len(chain) < (843701+1)*80 {
		t.Log("skipping optional Parcel evidence. Supply checked mainnet headers through 843701 and public fixtures")
		return
	}
	proof := create("parcel", chain[:(843701+1)*80])
	blocks := []blockView{block}
	parent := "86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0"
	child := "fc7856f1f55a4451c87a1148400e2e6dae160ef15a590e21b607288721b7c8cbi0"
	selected := func(n int64) (string, error) {
		if n < 0 || n > 843701 {
			return "", fmt.Errorf("outside sample")
		}
		return blockID(chain[n*80 : (n+1)*80]), nil
	}
	for _, height := range []int64{835660, 835664, 835677, 835678, 835690, 835702, 837271, 841922, 843701} {
		hash, err := selected(height)
		must(err)
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%d-%s.raw", height, hash)))
		must(err)
		v, err := parseBlockDetailed(height, hash, chain[height*80:(height+1)*80], data, "public test fixture", false)
		must(err)
		if !integrityVerified(v) {
			t.Fatal("bad fixture", height)
		}
		blocks = append(blocks, v)
	}
	const p, c = "953i0.792435", "1362i0.843701"
	id, err := storeParcelReplay079(ctx, proof.dataDir, parent, child, p, c, "verified", blocks, selected)
	must(err)
	must(loadParcelReplay079(ctx, proof.dataDir, id, parent, child, p, c, "verified", selected))
	_, err = retainVerifiedRawBlock(ctx, proof.dataDir, blocks[len(blocks)-1], nil)
	must(err)
	t.Log("positive detached Parcel parent proof", id)
}
