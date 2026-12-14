package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

type offLocatorFile struct {
	Digest string
	Bytes  int64
	MTime  int64
}

func offLocatorFiles(t *testing.T, dir string) map[string]offLocatorFile {
	t.Helper()
	files := map[string]offLocatorFile{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		digest := sha256.Sum256(data)
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[relative] = offLocatorFile{hex.EncodeToString(digest[:]), info.Size(), info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Retired consumers cannot even be selected in a new work plan. An empty
// prepared plan explicitly declines every owner, including archived ones.
func prepareNoLocatorWork064(t *testing.T, a *app, id string) {
	t.Helper()
	if _, err := normalizeIndexRunRequest(indexRunRequest{Consumers: []indexRunSelection{{Index: id, Armed: true}}}); err == nil || releaseFeatureAvailable(id) {
		t.Fatal("retired consumer became selectable", id)
	}
	if _, err := a.prepareIndexRun(indexRunRequest{}); err != nil {
		t.Fatal(err)
	}
}

func TestIndexLocatorOffBlockReadKeepsSavedInventoryWithoutRepair(t *testing.T) {
	a, store, _ := olderExplorerFixture064(t, "inscriptions", 2)
	oldest, err := store.readBatch(store.checkpoint.PreviousCommitment)
	if err != nil {
		t.Fatal(err)
	}
	prepareNoLocatorWork064(t, a, "inscriptions")
	if err = os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	before := offLocatorFiles(t, store.dir)
	ctx := context.Background()
	if err := store.ensureIndexLocators(ctx); !errors.Is(err, errIndexLocatorsReadOnly) {
		t.Fatal("incomplete acceleration allowed a repair", err)
	}
	batch, have, err := a.committedInscriptionBatch(ctx, oldest.Checkpoint.Height, oldest.Checkpoint.BlockHash)
	if err != nil || !have || batch.Checkpoint.Commitment != oldest.Checkpoint.Commitment || batch.Checkpoint.BlockHash != oldest.Checkpoint.BlockHash || !inscriptionBatchInventoryComplete(batch) {
		t.Fatal("Off read lost authenticated saved inventory", have, err)
	}
	if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
		t.Fatal("Off inventory read reconstructed or rewrote index sidecars", before, after)
	}
}

func TestIndexLocatorUnavailableBrowserPreservesArchiveChecks(t *testing.T) {
	a, store, id := olderExplorerFixture064(t, "inscriptions", 2)
	prepareNoLocatorWork064(t, a, "inscriptions")
	if indexBrowseAvailable("inscriptions") {
		t.Fatal("former browser is active")
	}
	ctx := context.Background()
	original, err := store.readBatch(store.checkpoint.PreviousCommitment)
	if err != nil {
		t.Fatal(err)
	}
	height, hash := original.Checkpoint.Height, original.Checkpoint.BlockHash
	if _, have, err := a.committedInscriptionBatch(ctx, height, indexDigest("different chain")); err != nil || have {
		t.Fatal("different block used unrelated receipt", have, err)
	}
	if _, have, err := a.committedInscriptionBatch(ctx, height-1, hash); err != nil || have {
		t.Fatal("out-of-range receipt", have, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, have, err := a.committedInscriptionBatch(cancelled, height-1, hash); !errors.Is(err, context.Canceled) || have {
		t.Fatal("missing receipt lost cancellation", have, err)
	}
	// Tamper with the older commit, leaving the newer head and the membership
	// table intact. Missing optional enrichment must never hide this damage.
	original.Inscriptions[0].Body = []byte("tampered")
	path := filepath.Join(store.dir, "commits", original.Checkpoint.Commitment+".json")
	if err = atomicWriteJSON(path, original); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"receipt", "history"} {
		if mode == "history" {
			if err = os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
				t.Fatal(err)
			}
		}
		before := offLocatorFiles(t, store.dir)
		if _, have, err := a.committedInscriptionBatch(ctx, height, hash); err == nil || have {
			t.Fatal(mode, "damaged history became available or silently missing", have, err)
		}
		if _, have, err := a.indexedInscription(ctx, id); err != nil || have {
			t.Fatal("public feature exposed private history", have, err)
		}
		if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
			t.Fatal(mode, "disabled read modified archived files")
		}
	}
}

func TestIndexLocatorOffKnownInscriptionReadDoesNotRepairShard(t *testing.T) {
	a, store, id := olderExplorerFixture064(t, "inscriptions", 2)
	prepareNoLocatorWork064(t, a, "inscriptions")
	digest := sha256.Sum256([]byte(id))
	shard, err := graphShardPath(store.dir, store.locatorKind(), hex.EncodeToString(digest[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(shard + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	before := offLocatorFiles(t, store.dir)
	ctx := context.Background()
	if _, err := store.bitcoinLocatorRecords(ctx, hex.EncodeToString(digest[:])); !errors.Is(err, errIndexLocatorsReadOnly) {
		t.Fatal("missing receipt must not trigger an Off repair", err)
	}
	occurrence, have, err := a.indexedInscriptionPositionContext(ctx, store.checkpoint.From, 1, 0)
	if err != nil || !have || occurrence.ID != id || occurrence.TxIndex != 1 || occurrence.Index != 0 {
		t.Fatal("Off read lost retained occurrence", occurrence.ID, have, err)
	}
	record, err := a.ordRecordFromOccurrence(occurrence, "local_occurrence_index")
	if err != nil || record.ID != id || record.Provider != "local_occurrence_index" || string(record.Envelope.Body) != "old retained content" {
		t.Fatal("Off read lost retained known content", record, err)
	}
	if _, have, err := a.indexedInscription(ctx, id); err != nil || have {
		t.Fatal("public resolver exposed a retired inscription", have, err)
	}
	if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
		t.Fatal("known content read rebuilt an Off index shard")
	}
}

func TestIndexLocatorOffTransactionReadDoesNotRepair(t *testing.T) {
	a, store, txid := olderExplorerFixture064(t, "tx-locator", 2)
	prepareNoLocatorWork064(t, a, "tx-locator")
	if err := os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	before := offLocatorFiles(t, store.dir)
	assertNoPublicTXLocator064(t, a, txid, -1)
	record, have, err := a.indexedInscriptionTransactionContext(context.Background(), txid, "")
	if err != nil || !have || record.TxID != txid || record.Height != 0 || record.BlockHash != genesisHashDisplay || record.TxIndex != 0 {
		t.Fatal("Off lookup lost an authenticated saved transaction", record, have, err)
	}
	if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
		t.Fatal("transaction read rebuilt an Off index")
	}
}

func TestIndexLocatorRepairRequiresCurrentOwnerConsent(t *testing.T) {
	for _, mode := range []string{"off", "armed", "read_only"} {
		t.Run(mode, func(t *testing.T) {
			// Use an active track to exercise explicit owner consent. The
			// archived tracks above have no arm control in this release.
			a, store, _ := olderExplorerFixture064(t, "blocks", 2)
			if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: mode != "off"}}}); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
				t.Fatal(err)
			}
			before := offLocatorFiles(t, store.dir)
			ctx := context.Background()
			if mode == "read_only" {
				ctx = context.WithValue(ctx, indexLocatorReadOnlyKey{}, true)
			}
			err := store.ensureIndexLocators(ctx)
			if mode == "armed" {
				if err != nil {
					t.Fatal("explicitly armed repair failed", err)
				}
				if _, ready, err := store.activeLocatorCommitContext(ctx, store.checkpoint.Height); err != nil || !ready {
					t.Fatal("armed repair did not authenticate its published acceleration", ready, err)
				}
			} else {
				if !errors.Is(err, errIndexLocatorsReadOnly) {
					t.Fatal("unarmed/read-only repair was not rejected", err)
				}
				if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
					t.Fatal("repair rejection changed saved files")
				}
			}
		})
	}
}

type offLocatorStartedContext struct {
	context.Context
	once    sync.Once
	started chan struct{}
}

func (c *offLocatorStartedContext) Err() error {
	c.once.Do(func() { close(c.started) })
	return c.Context.Err()
}

func TestIndexLocatorWaitingReadRechecksOffBeforeRepair(t *testing.T) {
	a, store, _ := olderExplorerFixture064(t, "blocks", 2)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	before := offLocatorFiles(t, store.dir)
	deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx := &offLocatorStartedContext{Context: deadline, started: make(chan struct{})}
	indexLocatorMu.Lock()
	locked := true
	defer func() {
		if locked {
			indexLocatorMu.Unlock()
		}
	}()
	done := make(chan error, 1)
	go func() { done <- store.ensureIndexLocators(ctx) }()
	select {
	case <-ctx.started:
	case <-deadline.Done():
		t.Fatal("lookup did not reach the publication gate")
	}
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: false}}}); err != nil {
		t.Fatal(err)
	}
	indexLocatorMu.Unlock()
	locked = false
	if err := <-done; !errors.Is(err, errIndexLocatorsReadOnly) {
		t.Fatal("waiting lookup ignored the latest Off choice", err)
	}
	if after := offLocatorFiles(t, store.dir); !reflect.DeepEqual(before, after) {
		t.Fatal("waiting lookup repaired after its owner was switched Off")
	}
}

func TestIndexLocatorOffTruncationCannotBlessEarlierPointMatch(t *testing.T) {
	a, store, point := archivedPointAndHistory064(t)
	txid := point.TxID
	var commits []string
	if err := store.walk(func(b indexBatch) error { commits = append(commits, b.Checkpoint.Commitment); return nil }); err != nil {
		t.Fatal(err)
	}
	// Valid JSON whitespace increases only the read extent, leaving both
	// authenticated native payloads unchanged. Two individually bounded files
	// exceed the total explorer budget without a slow 513-block fixture.
	padding := bytes.Repeat([]byte{' '}, 1<<20)
	for _, commit := range commits {
		f, err := os.OpenFile(filepath.Join(store.dir, "commits", commit+".json"), os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 33; i++ {
			if _, err = f.Write(padding); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	prepareNoLocatorWork064(t, a, "tx-locator")
	if err := os.Remove(store.locatorActivePath() + ".receipt.json"); err != nil {
		t.Fatal(err)
	}
	before := offLocatorFiles(t, filepath.Join(a.dataDir, "indexes"))
	if _, have, err := a.indexedInscriptionTransactionContext(context.Background(), txid, ""); have || !errors.Is(err, errIndexLookupIncomplete) {
		t.Fatal("point match concealed incomplete native uniqueness check", have, err)
	}
	if locations, err := a.readOnlyCommittedTransactionLocations(context.Background(), store, txid, ""); !errors.Is(err, errIndexLookupIncomplete) || len(locations) != 0 {
		t.Fatal("transaction lookup concealed unread native history", locations, err)
	}
	for _, height := range []int64{-1, point.Height} {
		assertNoPublicTXLocator064(t, a, txid, height)
	}
	if match, have, err := a.indexedInscriptionTransactionContext(context.Background(), txid, point.BlockHash); err != nil || !have || match != point {
		t.Fatal("exact containing-block point lost its authenticated identity", match, have, err)
	}
	if after := offLocatorFiles(t, filepath.Join(a.dataDir, "indexes")); !reflect.DeepEqual(before, after) {
		t.Fatal("bounded Off lookups changed saved files or mtimes")
	}
}
