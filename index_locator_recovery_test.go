package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nextLocatorBlock064(t *testing.T, a *app, s *indexStore) blockView {
	t.Helper()
	v, err := a.fetchAndDecode("0")
	if err != nil {
		t.Fatal(err)
	}
	v.Height = s.checkpoint.Height + 1
	v.PreviousBlockHash = s.checkpoint.BlockHash
	header := make([]byte, 80)
	header[0] = 71
	hash := hash256(header)
	v.Hash = reverseHex(hash[:])
	f, err := os.OpenFile(a.headersPath, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(header, v.Height*80)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	a.status.HeaderCount = v.Height + 1
	a.status.HeaderHeight = v.Height
	v.Transactions = append([]transactionView(nil), v.Transactions...)
	v.Transactions[0].TxID = strings.Repeat("b", 64)
	v.verifiedRaw, v.verifiedRawProof = nil, nil // synthetic decoded storage fixture
	return v
}

// Exercise physical recovery using a checked archived transaction locator.
// The Raw branch only constructs decoded fixtures for separate migration tests.
func appendLegacyLocatorBlock064(s *indexStore, v blockView) error {
	if s.definition.ID == "tx-locator" {
		return archiveLocatorBlock064(s, v)
	}
	ids := make([]string, len(v.Transactions))
	for i, tx := range v.Transactions {
		ids[i] = tx.TxID
	}
	return s.commitPreparedIndexBatch(indexBatch{PreviousBlockHash: v.PreviousBlockHash, Bitcoin: &bitcoinIndexBlock{VerifierVersion: blockVerifierVersion, TxIDs: ids, Transactions: v.Transactions}}, v.Height, v.Hash, 0, "ephemeral")
}

func TestIndexLocatorPartialFirstRecordWithExistingHeadRecovers(t *testing.T) {
	for _, acknowledged := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing_receipt", true: "empty_receipt"}[acknowledged], func(t *testing.T) {
			a, s, oldID := olderExplorerFixture064(t, "tx-locator", 1)
			oldHead, err := os.ReadFile(filepath.Join(s.dir, "head.json"))
			if err != nil {
				t.Fatal(err)
			}
			next := nextLocatorBlock064(t, a, s)
			path, err := graphShardPath(s.dir, s.locatorKind(), next.Transactions[0].TxID)
			if err != nil {
				t.Fatal(err)
			}
			oldPath, _ := graphShardPath(s.dir, s.locatorKind(), oldID)
			if path == oldPath {
				t.Fatal("fixture did not introduce a new shard")
			}
			if err = s.makeLocatorDirectories(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
			if acknowledged {
				indexLocatorMu.Lock()
				err = s.appendBitcoinLocatorRecords(path, nil)
				indexLocatorMu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, _ := encodeIndexLocator(indexLocatorRecord{TxID: next.Transactions[0].TxID, Commit: strings.Repeat("c", 64), Height: 1, TxIndex: 0})
			if err = os.WriteFile(path, raw[:17], 0600); err != nil {
				t.Fatal(err)
			}
			// The old active table is ready, which formerly caused ensure to skip
			// a partial first shard forever. Append itself must repair this state.
			if err = s.ensureIndexLocators(context.Background()); err != nil {
				t.Fatal(err)
			}
			if current, _ := os.ReadFile(filepath.Join(s.dir, "head.json")); string(current) != string(oldHead) {
				t.Fatal("repair admission changed head")
			}
			if err = appendLegacyLocatorBlock064(s, next); err != nil {
				t.Fatal("first-record retry remained blocked", err)
			}
			records, err := s.bitcoinLocatorRecords(context.Background(), next.Transactions[0].TxID)
			if err != nil || len(records) != 1 || records[0].Commit != s.head.Commitment {
				t.Fatal("orphan bytes became a committed row", records, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Size() != indexLocatorRecordBytes {
				t.Fatal("partial tail survived", info, err)
			}
			for _, file := range []struct{ dir, ext string }{{"raw", ".block"}, {"json", ".json"}, {"hex", ".hex"}} {
				if err = os.Remove(filepath.Join(a.dataDir, "blocks", file.dir, "0-"+genesisHashDisplay+file.ext)); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			restarted := restartExplorerFixture064(t, a)
			loc, found, err := restarted.indexedInscriptionTransactionContext(context.Background(), oldID, "")
			if err != nil || !found || loc.Height != 0 || loc.BlockHash != genesisHashDisplay || loc.TxIndex != 0 || loc.TxID != oldID {
				t.Fatal("older approved coverage was lost", loc, found, err)
			}
			// A location survives eviction. It cannot prove bytes on its own.
			if r, err := restarted.verifyTxLocation(oldID, loc, "archived locator"); err == nil || r.TransactionVerified {
				t.Fatal("eviction invented verified transaction bytes", r, err)
			}
			assertNoPublicTXLocator064(t, restarted, oldID, -1)
		})
	}
}

func TestIndexLocatorReceiptDirectoryFailureKeepsPriorHead(t *testing.T) {
	a, s, oldID := olderExplorerFixture064(t, "tx-locator", 1)
	before, err := os.ReadFile(filepath.Join(s.dir, "head.json"))
	if err != nil {
		t.Fatal(err)
	}
	next := nextLocatorBlock064(t, a, s)
	path, _ := graphShardPath(s.dir, s.locatorKind(), next.Transactions[0].TxID)
	failure := errors.New("injected receipt-directory flush failure")
	s.locatorSyncDirectory = func(dir string) error {
		if dir == filepath.Dir(path) {
			if receipt, err := readIndexLocatorReceipt(path); err == nil && receipt.Bytes > 0 {
				return failure
			}
		}
		return nil
	}
	if err = appendLegacyLocatorBlock064(s, next); !errors.Is(err, failure) {
		t.Fatal("receipt flush failure was swallowed", err)
	}
	after, _ := os.ReadFile(filepath.Join(s.dir, "head.json"))
	if string(before) != string(after) {
		t.Fatal("failed receipt publication advanced head")
	}
	if r, found, err := a.indexedInscriptionTransactionContext(context.Background(), oldID, ""); err != nil || !found || r.Height != 0 || r.TxID != oldID || r.BlockHash != genesisHashDisplay {
		t.Fatal("old head coverage unavailable after failure", r, found, err)
	}
	if _, found, err := a.indexedInscriptionTransactionContext(context.Background(), next.Transactions[0].TxID, ""); err != nil || found {
		t.Fatal("unpublished pointer became visible", found, err)
	}
	assertNoPublicTXLocator064(t, a, oldID, -1)
	s.locatorSyncDirectory = nil
	if err = appendLegacyLocatorBlock064(s, next); err != nil {
		t.Fatal("receipt failure could not be retried", err)
	}
	if loc, found, err := a.indexedInscriptionTransactionContext(context.Background(), next.Transactions[0].TxID, ""); err != nil || !found || loc.Height != next.Height || loc.BlockHash != next.Hash {
		t.Fatal("retried pointer unavailable from saved head", loc, found, err)
	}
}

func TestIndexLocatorParentFlushFailureIsRetried(t *testing.T) {
	a := prepareLiveTestApp063(t)
	v, err := a.fetchAndDecode("0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := indexStoreHead(a.dataDir, "tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	indexes := filepath.Dir(s.dir)
	failure := errors.New("injected parent-directory flush failure")
	attempts := 0
	s.locatorSyncDirectory = func(dir string) error {
		if dir == indexes {
			attempts++
			if attempts == 1 {
				return failure
			}
		}
		return nil
	}
	if err = appendLegacyLocatorBlock064(s, v); !errors.Is(err, failure) {
		t.Fatal("parent flush failure swallowed", err)
	}
	if s.checkpoint != nil {
		t.Fatal("failed hierarchy publication advanced checkpoint")
	}
	if _, err = os.Stat(filepath.Join(s.dir, "head.json")); !os.IsNotExist(err) {
		t.Fatal("failed hierarchy published head", err)
	}
	if err = appendLegacyLocatorBlock064(s, v); err != nil {
		t.Fatal("retry failed", err)
	}
	if attempts != 2 || s.checkpoint == nil {
		t.Fatal("existing unacknowledged parent was not flushed on retry", attempts)
	}
	if !s.locatorDirectoriesSynced[filepath.Clean(a.dataDir)] {
		t.Fatal("enclosing profile entry chain was not acknowledged")
	}
}

func TestIndexLocatorMissingReceiptRebuildKeepsOriginalOnValidationFailure(t *testing.T) {
	_, s, key := olderExplorerFixture064(t, "tx-locator", 1)
	path, _ := graphShardPath(s.dir, s.locatorKind(), key)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.dir, "commits", s.head.Commitment+".json"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	indexLocatorMu.Lock()
	err = s.rebuildIndexLocatorShard(context.Background(), path)
	indexLocatorMu.Unlock()
	if err == nil {
		t.Fatal("invalid committed history authorized repair")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(original) {
		t.Fatal("failed reconstruction removed approved acceleration")
	}
}

func TestIndexLocatorExistingEmptyShardWithoutReceiptRestoresOlderRows(t *testing.T) {
	for _, entry := range []string{"lookup", "append"} {
		t.Run(entry, func(t *testing.T) {
			_, s, key := olderExplorerFixture064(t, "tx-locator", 1)
			prior := s.head.Commitment
			path, _ := graphShardPath(s.dir, s.locatorKind(), key)
			if err := os.Truncate(path, 0); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path + ".receipt.json"); err != nil {
				t.Fatal(err)
			}
			if entry == "append" {
				newKey := key[:4] + strings.Repeat("c", 60)
				raw, _ := encodeIndexLocator(indexLocatorRecord{TxID: newKey, Commit: strings.Repeat("d", 64), Height: 1})
				indexLocatorMu.Lock()
				err := s.appendBitcoinLocatorRecords(path, [][]byte{raw})
				indexLocatorMu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			records, err := s.bitcoinLocatorRecords(context.Background(), key)
			if err != nil || len(records) != 1 || records[0].Commit != prior || s.head.Commitment != prior {
				t.Fatal("empty receipt-less shard lost committed rows", records, err)
			}
		})
	}
}

func TestIndexLocatorStaleRepairCannotDropNewCommittedRows(t *testing.T) {
	for _, kind := range []string{"shard", "active_table"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _ := olderExplorerFixture064(t, "tx-locator", 1)
			stale, err := indexStoreHead(a.dataDir, "tx-locator")
			if err != nil {
				t.Fatal(err)
			}
			next := nextLocatorBlock064(t, a, s)
			if err = appendLegacyLocatorBlock064(s, next); err != nil {
				t.Fatal(err)
			}
			path, _ := graphShardPath(s.dir, s.locatorKind(), next.Transactions[0].TxID)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "shard" {
				if err = os.Remove(path + ".receipt.json"); err != nil {
					t.Fatal(err)
				}
				_, err = stale.bitcoinLocatorRecords(context.Background(), next.Transactions[0].TxID)
			} else {
				if err = os.Remove(s.locatorActivePath() + ".receipt.json"); err != nil {
					t.Fatal(err)
				}
				err = stale.ensureIndexLocators(context.Background())
			}
			if err == nil || !strings.Contains(err.Error(), "head changed") {
				t.Fatal("stale snapshot authorized repair", err)
			}
			after, _ := os.ReadFile(path)
			if string(before) != string(after) {
				t.Fatal("stale repair dropped newer rows")
			}
			current, err := indexStoreHead(a.dataDir, "tx-locator")
			if err != nil {
				t.Fatal(err)
			}
			if current.head.Commitment != s.head.Commitment {
				t.Fatal("stale repair changed real head")
			}
			if err = current.ensureIndexLocators(context.Background()); err != nil {
				t.Fatal("fresh table repair failed", err)
			}
			records, err := current.bitcoinLocatorRecords(context.Background(), next.Transactions[0].TxID)
			if err != nil || len(records) != 1 || records[0].Commit != current.head.Commitment {
				t.Fatal("fresh retry did not preserve new coverage", records, err)
			}
		})
	}
}
