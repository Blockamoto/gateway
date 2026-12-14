package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func positionalInscriptionFixture(t *testing.T, root, mode string, height int64, hash, previous string, populated bool) (*indexStore, indexBatch, blockView) {
	t.Helper()
	b := inscriptionTestBlock()
	if populated {
		script := inscriptionTestScript(nil, []byte("body retained only in Full"))
		reveal := inscriptionTestTx(append(append([]byte{}, script...), script...))
		for i := 1; i <= 500; i++ {
			tx := transactionView{Index: i, TxID: indexDigest(fmt.Sprintf("tx-%d", i))}
			if i == 12 || i == 500 {
				tx = reveal
				tx.Index, tx.TxID = i, indexDigest(fmt.Sprintf("reveal-%d", i))
			}
			b.Transactions = append(b.Transactions, tx)
		}
		b.TransactionCount = uint64(len(b.Transactions))
	}
	b.Height, b.Hash, b.PreviousBlockHash = height, hash, previous
	s, err := openIndexStore(root, "inscriptions")
	if err != nil {
		t.Fatal(err)
	}
	s.head.Mode = mode
	s.numberingValues = func(transactionView, int64) ([]uint64, error) {
		t.Fatal("implicit numbering/input-history work")
		return nil, nil
	}
	// This fixture tests saved positional/ID codecs using deliberately
	// synthetic decoded transactions, not current raw-source admission.
	if err = archiveLocatorBlock064(s, b); err != nil {
		t.Fatal(err)
	}
	batch, err := s.readBatch(s.head.Commitment)
	if err != nil {
		t.Fatal(err)
	}
	return s, batch, b
}

func TestPositionalInscriptionLeanFullAndAuthentication(t *testing.T) {
	for _, mode := range []string{"lean", "full"} {
		t.Run(mode, func(t *testing.T) {
			s, batch, _ := positionalInscriptionFixture(t, t.TempDir(), mode, 840000, strings.Repeat("a", 64), strings.Repeat("b", 64), true)
			want := []string{"12i0.840000", "12i1.840000", "500i0.840000", "500i1.840000"}
			if indexDigest(batch.InscriptionCoordinates) != indexDigest(want) || batch.InscriptionBlock.TransactionCount != 501 || batch.Numbering != nil {
				t.Fatalf("wrong committed positions/count: %+v", batch)
			}
			if mode == "lean" && (len(batch.Inscriptions) != 0 || len(batch.Diagnostics) != 0) || mode == "full" && len(batch.Inscriptions) != 4 {
				t.Fatal("depth not enforced")
			}
			raw, err := os.ReadFile(filepath.Join(s.dir, "commits", batch.Checkpoint.Commitment+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var persisted struct {
				Inscriptions []string `json:"inscriptions"`
			}
			if err = json.Unmarshal(raw, &persisted); err != nil {
				t.Fatal(err)
			}
			if indexDigest(persisted.Inscriptions) != indexDigest(want) || mode == "lean" && (strings.Contains(string(raw), `"body"`) || strings.Contains(string(raw), "body retained")) {
				t.Fatalf("unexpected payload shape: %s", raw)
			}
			original := batch.Checkpoint.RecordsHash
			batch.InscriptionBlock.TransactionCount++
			if batchRecordsHash(batch) == original {
				t.Fatal("denominator not authenticated")
			}
			batch.InscriptionBlock.TransactionCount--
			batch.InscriptionCoordinates[0] = "13i0.840000"
			if batchRecordsHash(batch) == original {
				t.Fatal("coordinate not authenticated")
			}
		})
	}
}

func TestPositionalInscriptionEmptyCoverageAndStrictPositions(t *testing.T) {
	_, empty, _ := positionalInscriptionFixture(t, t.TempDir(), "lean", firstMainnetInscriptionHeight, strings.Repeat("a", 64), "", false)
	if len(empty.InscriptionCoordinates) != 0 || empty.InscriptionBlock.TransactionCount != 1 {
		t.Fatal("empty evaluated coverage lost its denominator")
	}
	missing := empty
	missing.InscriptionBlock = nil
	if validateInscriptionPayload(missing) == nil {
		t.Fatal("new recipe accepted an unauthenticated denominator/depth")
	}
	for _, coordinates := range [][]string{{"0i0.767430"}, {"1.i0.767430"}, {"1i1.767430"}, {"1i0.767430", "1i0.767430"}, {"2i0.767430", "1i0.767430"}} {
		bad := empty
		meta := *empty.InscriptionBlock
		meta.TransactionCount = 3
		bad.InscriptionBlock = &meta
		bad.InscriptionCoordinates = coordinates
		if validateInscriptionPayload(bad) == nil {
			t.Fatal("invalid committed coordinates accepted", coordinates)
		}
	}
}

func TestSparseTransactionNewCompletePayloadAndDenseBlocksStability(t *testing.T) {
	a := prepareLiveTestApp063(t)
	block, err := a.fetchAndDecode("0")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tx-locator", "blocks"} {
		s, err := openIndexStore(a.dataDir, id)
		if err != nil {
			t.Fatal(err)
		}
		s.head.Mode = "lean"
		if id == "tx-locator" {
			err = archiveLocatorBlock064(s, block)
		} else {
			err = s.appendBlock(block, 0, "ephemeral")
		}
		if err != nil {
			t.Fatal(err)
		}
		batch, err := s.readBatch(s.head.Commitment)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(batch)
		if err != nil {
			t.Fatal(err)
		}
		if id == "tx-locator" {
			payload := batch.TransactionLocator
			if batch.Bitcoin != nil || payload == nil || payload.Completeness != "complete" || payload.Selection != "all" || payload.Block.TransactionCount == nil || *payload.Block.TransactionCount != 1 || payload.Block.Transactions[0].TxIndex != 0 || !strings.Contains(string(raw), `"tx count":1`) {
				t.Fatal("complete transaction payload changed positions/scope", batch)
			}
		} else {
			wantHash := indexDigest(struct {
				Previous string
				Bitcoin  *bitcoinIndexBlock
			}{block.PreviousBlockHash, batch.Bitcoin})
			if batch.TransactionLocator != nil || batch.Bitcoin == nil || batch.Bitcoin.BodySchema != 3 || batch.Bitcoin.RawBody == nil || batch.Bitcoin.TransactionCount != 1 || len(batch.Bitcoin.Transactions) != 0 || len(batch.Bitcoin.TxIDs) != 0 || batch.Checkpoint.RecordsHash != wantHash || strings.Contains(string(raw), `"inscription_block"`) || strings.Contains(string(raw), `"tx count"`) {
				t.Fatal("body-only Raw contract retained transaction locators or lost block metadata", batch)
			}
		}
	}
}

func TestSparseInscriptionInterruptedCheckpointRetryDoesNotDuplicatePointers(t *testing.T) {
	root := t.TempDir()
	sourceStore, source, block := positionalInscriptionFixture(t, root, "lean", firstMainnetInscriptionHeight, strings.Repeat("a", 64), "", true)
	s, err := openIndexStore(root, inscriptionLocatorIndex)
	if err != nil {
		t.Fatal(err)
	}
	s.head.Mode = "lean"
	path, err := graphShardPath(s.dir, s.locatorKind(), block.Transactions[12].TxID)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("injected related locator receipt flush failure")
	s.locatorSyncDirectory = func(dir string) error {
		if dir == filepath.Dir(path) {
			if receipt, err := readIndexLocatorReceipt(path); err == nil && receipt.Bytes > 0 {
				return failure
			}
		}
		return nil
	}
	if err = archiveRelatedLocator064(s, source, &block); !errors.Is(err, failure) || s.checkpoint != nil {
		t.Fatal("failed related checkpoint became visible", err, s.checkpoint)
	}
	if reopened, err := indexStoreHead(root, "inscriptions"); err != nil || reopened.head.Commitment != sourceStore.head.Commitment {
		t.Fatal("related failure advanced/lost primary coverage", reopened, err)
	}
	s, err = openIndexStore(root, inscriptionLocatorIndex)
	if err != nil {
		t.Fatal(err)
	}
	s.head.Mode = "lean"
	if err = archiveRelatedLocator064(s, source, &block); err != nil {
		t.Fatal(err)
	}
	records, err := s.bitcoinLocatorRecords(context.Background(), block.Transactions[12].TxID)
	if err != nil || len(records) != 1 || records[0].Commit != s.head.Commitment {
		t.Fatal("retry duplicated or exposed orphan pointers", records, err)
	}
}

func TestSparseInscriptionLookupAmbiguityAndSourceBinding(t *testing.T) {
	a := prepareLiveTestApp063(t)
	var hashes [2]string
	var previous string
	for height := int64(0); height < 2; height++ {
		header := make([]byte, 80)
		binary.LittleEndian.PutUint64(header[72:], uint64(941+height))
		hash := hash256(header)
		hashes[height] = reverseHex(hash[:])
		f, err := os.OpenFile(a.headersPath, os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteAt(header, (firstMainnetInscriptionHeight+height)*80)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		_, source, block := positionalInscriptionFixture(t, a.dataDir, "lean", firstMainnetInscriptionHeight+height, hashes[height], previous, true)
		s, err := openIndexStore(a.dataDir, inscriptionLocatorIndex)
		if err != nil {
			t.Fatal(err)
		}
		s.head.Mode = "lean"
		if err = archiveRelatedLocator064(s, source, &block); err != nil {
			t.Fatal(err)
		}
		previous = hashes[height]
	}
	a.status.HeaderCount, a.status.HeaderHeight = firstMainnetInscriptionHeight+2, firstMainnetInscriptionHeight+1
	txid := indexDigest("reveal-12")
	if _, found, err := a.indexedInscriptionTransactionContext(context.Background(), txid, ""); !found || err == nil {
		t.Fatal("duplicate historical TXID lost ambiguity", found, err)
	}
	location, found, err := a.indexedInscriptionTransactionContext(context.Background(), txid, hashes[0])
	if err != nil || !found || location.Height != firstMainnetInscriptionHeight || location.TxIndex != 12 {
		t.Fatal("explicit containing block did not disambiguate", location, found, err)
	}
	// The related store cannot outlive the active inscription source it binds.
	s, err := openIndexStore(a.dataDir, "inscriptions")
	if err != nil {
		t.Fatal(err)
	}
	archivedLocatorRewind064(t, s, func(int64) (string, error) { return strings.Repeat("f", 64), nil }, "")
	if _, found, err = a.indexedInscriptionTransactionContext(context.Background(), txid, hashes[0]); err != nil || found {
		t.Fatal("orphaned source commitment remained usable", found, err)
	}
}

func TestSparseInscriptionTransactionsAbsolutePositionsDedupAndRepair(t *testing.T) {
	a := prepareLiveTestApp063(t)
	header := make([]byte, 80)
	binary.LittleEndian.PutUint64(header[72:], 872)
	hash := hash256(header)
	blockHash := reverseHex(hash[:])
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt(header, firstMainnetInscriptionHeight*80); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	a.status.HeaderCount, a.status.HeaderHeight = firstMainnetInscriptionHeight+1, firstMainnetInscriptionHeight
	_, source, block := positionalInscriptionFixture(t, a.dataDir, "lean", firstMainnetInscriptionHeight, blockHash, "", true)
	s, err := openIndexStore(a.dataDir, inscriptionLocatorIndex)
	if err != nil {
		t.Fatal(err)
	}
	s.head.Mode = "lean"
	if err = archiveRelatedLocator064(s, source, &block); err != nil {
		t.Fatal(err)
	}
	batch, err := s.readBatch(s.head.Commitment)
	if err != nil {
		t.Fatal(err)
	}
	entries := batch.TransactionLocator.Block.Transactions
	if len(entries) != 2 || entries[0].TxIndex != 12 || entries[1].TxIndex != 500 {
		t.Fatalf("dense offsets substituted for sparse positions: %+v", entries)
	}
	raw, _ := json.Marshal(batch.TransactionLocator)
	if !strings.Contains(string(raw), `"tx count":501`) || !strings.Contains(string(raw), `{"500":`) {
		t.Fatal(string(raw))
	}
	for i, entry := range entries {
		location, found, err := a.indexedInscriptionTransactionContext(context.Background(), entry.TxID, "")
		if err != nil || !found || location.TxIndex != int(entry.TxIndex) || location.BlockHash != blockHash {
			t.Fatal(location, found, err)
		}
		if _, found, err = a.publishedInscriptionTransactionContext(context.Background(), entry.TxID, ""); err != nil || found {
			t.Fatal("private sparse locators escaped publication", found, err)
		}
		path, err := graphShardPath(s.dir, s.locatorKind(), entry.TxID)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(path + ".receipt.json"); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err = s.bitcoinLocatorRecords(context.Background(), entry.TxID); !errors.Is(err, errIndexLocatorsReadOnly) {
				t.Fatal("repaired without an archived owner choice", err)
			}
			if _, err = os.Stat(path + ".receipt.json"); !os.IsNotExist(err) {
				t.Fatal("unsolicited receipt write", err)
			}
			// Simulate a pre-existing, paused profile which explicitly retained
			// these sidecars. No live job or release capability is enabled.
			policy := indexLivePolicy{Index: "inscriptions", Paused: true, Retention: "ephemeral", ConventionalIDs: boolPointer(true)}
			if err = a.writeIndexLivePolicy(policy); err != nil {
				t.Fatal(err)
			}
			if releaseFeatureAvailable(inscriptionLocatorIndex) || indexRunOptionalWorkAllowed(a.dataDir, inscriptionLocatorIndex) {
				t.Fatal("saved repair preference authorized new indexing")
			}
		}
		records, err := s.bitcoinLocatorRecords(context.Background(), entry.TxID)
		if err != nil || len(records) != 1 || records[0].Commit != s.head.Commitment || records[0].TxIndex != i {
			t.Fatal("repair lost or duplicated saved position", records, err)
		}
		loc, found, err := a.indexedInscriptionTransactionContext(context.Background(), entry.TxID, "")
		if err != nil || !found || loc != location {
			t.Fatal("repair changed absolute transaction position", loc, found, err)
		}
	}
	// Exercise actual raw-cache eviction independently of committed locators.
	cachePath := filepath.Join(a.dataDir, "blocks", "raw", "sparse-fixture.block")
	if err = os.WriteFile(cachePath, make([]byte, 2<<20), 0600); err != nil {
		t.Fatal(err)
	}
	a.settings.CacheBlocks, a.settings.StorageCapMB = true, 1
	a.enforceCacheLimit()
	if _, err = os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatal("fixture source was not evicted", err)
	}
	a.cacheIndex = newCacheIndex()
	if _, found, err := a.indexedInscriptionTransactionContext(context.Background(), entries[1].TxID, ""); err != nil || !found {
		t.Fatal(found, err)
	}
}

func TestSparseRetroFullEmptyAndLeanSourceRequirements(t *testing.T) {
	for _, mode := range []string{"lean", "full"} {
		_, source, block := positionalInscriptionFixture(t, t.TempDir(), mode, firstMainnetInscriptionHeight, strings.Repeat("a", 64), "", true)
		payload, err := sparseTransactionsFromInscription(source, nil)
		if mode == "lean" && err == nil || mode == "full" && (err != nil || len(payload.Block.Transactions) != 2) {
			t.Fatal(mode, payload, err)
		}
		payload, err = sparseTransactionsFromInscription(source, &block)
		if err != nil || len(payload.Block.Transactions) != 2 {
			t.Fatal(mode, payload, err)
		}
		if err = validateSparseInscriptionSource(payload, source); err != nil {
			t.Fatal(err)
		}
		payload.Block.Transactions[0].TxIndex = 13
		if validateSparseInscriptionSource(payload, source) == nil {
			t.Fatal("related locator substituted an unrelated source position")
		}
		block.Hash = strings.Repeat("b", 64)
		if _, err = sparseTransactionsFromInscription(source, &block); err == nil {
			t.Fatal("wrong source block accepted")
		}
	}
	_, empty, _ := positionalInscriptionFixture(t, t.TempDir(), "lean", firstMainnetInscriptionHeight, strings.Repeat("a", 64), "", false)
	payload, err := sparseTransactionsFromInscription(empty, nil)
	if err != nil || len(payload.Block.Transactions) != 0 || payload.Block.TransactionCount == nil {
		t.Fatal(payload, err)
	}
}

func TestSparseTransactionCountCompletenessAndCommitment(t *testing.T) {
	count := uint32(501)
	payload := &transactionLocatorPayload{Block: transactionLocatorBlock{Height: 0, TransactionCount: &count, Transactions: []transactionLocatorEntry{{12, strings.Repeat("a", 64)}, {500, strings.Repeat("b", 64)}}}, Completeness: "sparse", Selection: "inscription_reveals", SourceCommitment: strings.Repeat("c", 64)}
	b := indexBatch{TransactionLocator: payload, Checkpoint: indexCheckpoint{Height: 0}}
	if err := validateTransactionPayload(b, inscriptionLocatorIndex); err != nil {
		t.Fatal(err)
	}
	original := batchRecordsHash(b)
	payload.Completeness = "complete"
	if validateTransactionPayload(b, inscriptionLocatorIndex) == nil || batchRecordsHash(b) == original {
		t.Fatal("scope/completeness not validated/authenticated")
	}
	payload.Completeness = "sparse"
	payload.Block.Transactions[1].TxIndex = 501
	if validateTransactionPayload(b, inscriptionLocatorIndex) == nil {
		t.Fatal("position exceeds denominator")
	}
	var entry transactionLocatorEntry
	for _, raw := range []string{`{"1":"bad"}`, `{"01":"` + strings.Repeat("a", 64) + `"}`, `{"1":"` + strings.Repeat("a", 64) + `","2":"` + strings.Repeat("b", 64) + `"}`} {
		if json.Unmarshal([]byte(raw), &entry) == nil {
			t.Fatal("invalid sparse row accepted", raw)
		}
	}
}

func Test073InscriptionLocatorStageChoiceIsolation(t *testing.T) {
	a := prepareLiveTestApp063(t)
	zero := firstMainnetInscriptionHeight
	plan, err := a.planIndexBuild(indexBuildRequest{Index: "inscriptions", From: &zero, To: &zero, ConventionalIDs: boolPointer(true)})
	if err != nil || !plan.ConventionalIDs || len(plan.Outputs) != 2 {
		t.Fatal(plan, err)
	}
	if _, err = a.planIndexBuild(indexBuildRequest{Index: "inscriptions", Outputs: []string{inscriptionLocatorIndex}}); err == nil {
		t.Fatal("raw internal output accepted")
	}
	on := indexBuildRequest{Index: "inscriptions", From: &zero, ConventionalIDs: boolPointer(true)}
	off := cloneIndexBuildRequest(on)
	*off.ConventionalIDs = false
	if !*on.ConventionalIDs || sameIndexWork(on, off) {
		t.Fatal("choice cloning/queue coalescing lost explicit off")
	}
	j := cloneIndexJob(indexJob{ConventionalIDs: on.ConventionalIDs})
	*j.ConventionalIDs = false
	if !*on.ConventionalIDs {
		t.Fatal("job snapshot aliases user preference")
	}
	view, err := a.setIndexLivePolicy(indexLiveRequest{Index: "inscriptions", Action: "enable", ConventionalIDs: boolPointer(true)})
	if err != nil || !view.Enabled || !view.On || view.State == "locked" {
		t.Fatal("transaction-stage live enrichment unavailable", view, err)
	}
	policies, err := a.indexLivePolicies()
	if err != nil || policies["inscriptions"].ConventionalIDs == nil || !*policies["inscriptions"].ConventionalIDs {
		t.Fatal("related preference did not persist", policies, err)
	}
}

func Test073InscriptionLeanBuildPersistsExplicitOffAndKnownEmptyQuery(t *testing.T) {
	a := prepareLiveTestApp063(t)
	zero := firstMainnetInscriptionHeight
	// Exercise the current producer with owned empty Bitcoin bytes in a local
	// eligible scheduler slot; this is not a claim about mainnet at this height.
	block := parcelOwnedProtocolSlot080(t, a, zero, 0)
	a.blockBaseAcquire = func(ctx context.Context, target blockTarget, _ appSettings) (blockView, error) {
		if target.Height != block.Height || target.HashDisplay != block.Hash {
			return blockView{}, fmt.Errorf("unexpected fixture block")
		}
		return block, ctx.Err()
	}
	if _, err := a.startIndexBuild(indexBuildRequest{Index: "inscriptions", From: &zero, To: &zero, ConventionalIDs: boolPointer(false)}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	j, err := a.waitIndexBuild(ctx)
	if err != nil || j.State != "complete" || j.ConventionalIDs == nil || *j.ConventionalIDs {
		t.Fatal(j, err)
	}
	s, err := indexStoreHead(a.dataDir, "inscriptions")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.readBatch(s.head.Commitment)
	if err != nil {
		t.Fatal(err)
	}
	if s.head.Mode != "lean" || b.InscriptionBlock.TransactionCount != 1 || b.Numbering != nil || len(b.Inscriptions) != 0 {
		t.Fatal("default scan retained content/history", b)
	}
	if _, err = os.Stat(filepath.Join(a.dataDir, "indexes", inscriptionLocatorIndex)); !os.IsNotExist(err) {
		t.Fatal("explicit-off scan wrote related locators", err)
	}
	value, err := a.indexQueryBlock(ctx, "inscriptions", zero, 1000)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(map[string]any)
	if result["known"] != true || result["scanned"] != true || result["transaction_count_known"] != true || result["total"] != 0 {
		t.Fatal(result)
	}
	value, err = a.indexQueryBlock(ctx, "inscriptions", zero+1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if value.(map[string]any)["known"] != false {
		t.Fatal("unscanned block presented as empty", value)
	}
	policies, err := a.indexLivePolicies()
	if err != nil {
		t.Fatal(err)
	}
	if policies["inscriptions"].ConventionalIDs == nil || *policies["inscriptions"].ConventionalIDs {
		t.Fatal("off choice did not persist")
	}
}

func TestSparseInscriptionCheckpointReorgAndTemporaryFailure(t *testing.T) {
	root := t.TempDir()
	firstHash, secondHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	_, source, block := positionalInscriptionFixture(t, root, "lean", firstMainnetInscriptionHeight, firstHash, "", true)
	s, err := openIndexStore(root, inscriptionLocatorIndex)
	if err != nil {
		t.Fatal(err)
	}
	s.head.Mode = "lean"
	if err = archiveRelatedLocator064(s, source, &block); err != nil {
		t.Fatal(err)
	}
	first := s.head.Commitment
	_, source, block = positionalInscriptionFixture(t, root, "lean", firstMainnetInscriptionHeight+1, secondHash, firstHash, false)
	if err = archiveRelatedLocator064(s, source, nil); err != nil {
		t.Fatal(err)
	}
	last := s.head.Commitment
	if err = s.reconcile(func(int64) (string, error) { return "", fmt.Errorf("temporarily offline") }); err == nil || s.head.Commitment != last {
		t.Fatal("unavailable evidence rewound derived knowledge", err)
	}
	archivedLocatorRewind064(t, s, func(h int64) (string, error) {
		if h == firstMainnetInscriptionHeight {
			return firstHash, nil
		}
		return strings.Repeat("c", 64), nil
	}, first)
	if active, ready, err := s.activeLocatorCommit(firstMainnetInscriptionHeight); err != nil || !ready || active != first {
		t.Fatal("rewound source omitted the common checkpoint", active, ready, err)
	}
	if active, ready, err := s.activeLocatorCommit(firstMainnetInscriptionHeight + 1); err != nil || !ready || active != "" {
		t.Fatal("rewound source retained disconnected membership", active, ready, err)
	}
	if _, err = os.Stat(filepath.Join(s.dir, "commits", last+".json")); err != nil {
		t.Fatal("reorg removed audit evidence", err)
	}
}

func TestInscriptionStorageInspectionSeparatesContentAndSources(t *testing.T) {
	a := prepareLiveTestApp063(t)
	if exposed, err := a.indexStorage(context.Background(), "inscriptions"); err == nil || exposed != nil {
		t.Fatal("retired storage inspector available before fixture", err)
	}
	beforeValue, err := a.inspectInscriptionStorage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before := beforeValue.(indexStorageReport).Bytes["source_block_cache"]
	_, _, _ = positionalInscriptionFixture(t, a.dataDir, "full", firstMainnetInscriptionHeight, strings.Repeat("a", 64), "", true)
	if err := os.MkdirAll(filepath.Join(a.dataDir, "blocks", "raw"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.dataDir, "blocks", "raw", "fixture.block"), []byte("source bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.ordRoot(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.ordRoot(), "fixture.bin"), []byte("content bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if exposed, err := a.indexStorage(context.Background(), "inscriptions"); err == nil || exposed != nil {
		t.Fatal("retired storage inspector exposed saved data", err)
	}
	value, err := a.inspectInscriptionStorage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	report := value.(indexStorageReport)
	if report.State != "complete" || report.Bytes["coordinates"] == 0 || report.Bytes["full_reveal_records"] == 0 || report.Bytes["source_block_cache"] != before+12 || report.Bytes["resolved_content_cache"] != 13 {
		t.Fatal(report)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	value, err = a.inspectInscriptionStorage(ctx)
	if err != nil || value.(indexStorageReport).State != "partial" {
		t.Fatal(value, err)
	}
}
