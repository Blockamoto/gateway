package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A withdrawn consumer cannot publish a new index. Model a private, already
// saved index in the test's temporary directory instead. The codec, chain of
// commitments, on-disk reader, locator writers and flush hooks are real.
// No scheduler, profile preference, release flag or live writer is involved.
func archiveLocatorBatch064(s *indexStore, batch indexBatch, height int64, hash string) error {
	d := s.definition
	switch d.ID {
	case "tx-locator", "inscriptions", inscriptionLocatorIndex:
	case "txo-spender":
		if batch.Spenders == nil || !errors.Is(checkIndexConsumerPublication(context.Background(), s.profileRoot, d.ID), errIndexRunConsumerStopped) {
			return errors.New("expected an archived spend batch with the live writer disabled")
		}
	default:
		return fmt.Errorf("unexpected locator fixture %q", d.ID)
	}
	c := indexCheckpoint{Schema: d.CheckpointSchema, Definition: d.ID, Version: d.Version,
		RuleHash: d.RuleHash, Network: d.Network, From: height, Height: height, BlockHash: hash,
		RecordsHash:           batchRecordsHash(batch),
		DependencyFingerprint: indexDigest(struct{ Block, Parser, Reference string }{hash, inscriptionParserProfile, inscriptionReferenceCommit})}
	if rows := batch.TransactionLocator; rows != nil {
		c.DependencyFingerprint = indexDigest(struct{ Block, Selection, Source string }{hash, rows.Selection, rows.SourceCommitment})
	}
	if prior := s.checkpoint; prior != nil {
		if prior.Height+1 != height || prior.BlockHash != batch.PreviousBlockHash {
			return errors.New("discontinuous archived locator fixture")
		}
		c.From, c.PreviousCommitment = prior.From, prior.Commitment
	}
	c.Commitment = checkpointHash(c)
	batch.Checkpoint = c
	path := filepath.Join(s.dir, "commits", c.Commitment+".json")
	_, statErr := os.Stat(path)
	s.locatorReplay = statErr == nil
	if os.IsNotExist(statErr) {
		if err := atomicWriteJSON(path, batch); err != nil {
			return err
		}
	} else if statErr != nil {
		return statErr
	}
	stored, err := s.readBatch(c.Commitment)
	if err != nil {
		return err
	}
	if err = s.writeIndexLocators(stored); err != nil {
		return err
	}
	head := indexHead{Commitment: c.Commitment, Retention: "ephemeral", Mode: s.head.Mode}
	if d.ID == "txo-spender" {
		head = cloneTXIOLayerCoverage(s.head)
		head.Commitment, head.Retention = c.Commitment, "ephemeral"
		updateTXIOLayerCoverage(&head, stored)
		head.TXIOLayersHash = txioLayerCoverageHash(head)
	}
	if err = atomicWriteJSON(filepath.Join(s.dir, "head.json"), head); err != nil {
		return err
	}
	reopened, err := indexStoreHead(s.profileRoot, d.ID)
	if err != nil {
		return err
	}
	if reopened.checkpoint == nil || reopened.checkpoint.Commitment != c.Commitment || reopened.head.Published {
		return errors.New("saved fixture failed checkpoint verification")
	}
	s.head, s.checkpoint = reopened.head, reopened.checkpoint
	return nil
}

func archiveLocatorBlock064(s *indexStore, block blockView) error {
	mode := s.head.Mode
	if mode == "" {
		mode = "full"
	}
	choice := indexRunSelection{Index: s.definition.ID, indexRunOptions: indexRunOptions{Mode: mode, ConventionalIDs: boolPointer(false)}}
	var inventory *inscriptionBlockResult
	if s.definition.ID == "inscriptions" {
		extracted, err := extractInscriptionOccurrences(block)
		if err != nil {
			return err
		}
		inventory = &extracted
	}
	batch, err := singletonBrowseBatchMode(choice, block, inventory)
	if err != nil {
		return err
	}
	return archiveLocatorBatch064(s, batch, block.Height, block.Hash)
}

func archiveRelatedLocator064(s *indexStore, source indexBatch, block *blockView) error {
	point, err := sparseTransactionsFromInscription(source, block)
	if err != nil {
		return err
	}
	if err = validateSparseInscriptionSource(point, source); err != nil {
		return err
	}
	return archiveLocatorBatch064(s, indexBatch{PreviousBlockHash: source.PreviousBlockHash, TransactionLocator: point}, source.Checkpoint.Height, source.Checkpoint.BlockHash)
}

// A disabled writer cannot change a saved head, even on a confirmed fork.
// Check that fence first. Then model opening a second archived generation
// whose owner had already rewound it, using only an authenticated ancestor.
func archivedLocatorRewind064(t *testing.T, s *indexStore, hashAt func(int64) (string, error), want string) {
	t.Helper()
	before := s.head.Commitment
	prior := offLocatorFiles(t, s.dir)
	if err := s.reconcile(hashAt); !errors.Is(err, errIndexRunConsumerStopped) || s.head.Commitment != before {
		t.Fatal("retired producer attempted to change active membership", err, s.head)
	}
	if !reflect.DeepEqual(prior, offLocatorFiles(t, s.dir)) {
		t.Fatal("declined rewind mutated saved files")
	}
	var common *indexCheckpoint
	if err := s.walk(func(b indexBatch) error {
		hash, err := hashAt(b.Checkpoint.Height)
		if err != nil {
			return err
		}
		if common == nil && hash == b.Checkpoint.BlockHash {
			common = cloneLocatorCheckpoint(&b.Checkpoint)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if common == nil && want != "" || common != nil && common.Commitment != want {
		t.Fatal("fixture ancestor mismatch", common, want)
	}
	if err := s.writeActiveLocatorHead(common); err != nil {
		t.Fatal(err)
	}
	head := s.head
	head.Commitment = want
	if err := atomicWriteJSON(filepath.Join(s.dir, "head.json"), head); err != nil {
		t.Fatal(err)
	}
	reopened, err := indexStoreHead(s.profileRoot, s.definition.ID)
	if err != nil || reopened.head.Commitment != want {
		t.Fatal("archived rewind did not reopen", err)
	}
	s.head, s.checkpoint = reopened.head, reopened.checkpoint
}

func archiveRevealPoint064(t *testing.T, a *app, oldest indexBatch) *indexStore {
	t.Helper()
	if len(oldest.Inscriptions) != 1 {
		t.Fatal("expected one source-bound point")
	}
	sparse, err := indexStoreHead(a.dataDir, inscriptionLocatorIndex)
	if err != nil {
		t.Fatal(err)
	}
	sparse.head.Mode = "lean"
	if err = archiveRelatedLocator064(sparse, oldest, nil); err != nil {
		t.Fatal(err)
	}
	return sparse
}

// A private sparse reveal point is consulted before complete TXID history.
// It provides a real independently anchored match without activating the
// retired browsing consumer. The complete history starts at the same block.
func archivedPointAndHistory064(t *testing.T) (*app, *indexStore, txLocation) {
	t.Helper()
	a, source, _ := olderExplorerFixture064(t, "inscriptions", 2)
	oldest, err := source.readBatch(source.checkpoint.PreviousCommitment)
	if err != nil {
		t.Fatal(err)
	}
	tip, err := source.readBatch(source.head.Commitment)
	if err != nil {
		t.Fatal(err)
	}
	archiveRevealPoint064(t, a, oldest)
	ctx := context.Background()
	row := oldest.Inscriptions[0]
	loc, found, err := a.indexedInscriptionTransactionContext(ctx, row.TxID, "")
	if err != nil || !found || loc.TxID != row.TxID || loc.BlockHash != oldest.Checkpoint.BlockHash || loc.Height != oldest.Checkpoint.Height || loc.TxIndex != row.TxIndex {
		t.Fatal("independent sparse point unavailable", loc, found, err)
	}

	store, err := indexStoreHead(a.dataDir, "tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []indexBatch{oldest, tip} {
		block := bitmapTestBlock(b.Checkpoint.Height, b.Checkpoint.BlockHash, b.PreviousBlockHash, "old retained content")
		if b.Checkpoint.Height == tip.Checkpoint.Height {
			block.Transactions = block.Transactions[:1]
			block.TransactionCount = 1
			block.Transactions[0].TxID = indexDigest(b.Checkpoint.Height)
		}
		if err = archiveLocatorBlock064(store, block); err != nil {
			t.Fatal(err)
		}
	}
	if full, err := a.readOnlyCommittedTransactionLocations(ctx, store, loc.TxID, ""); err != nil || len(full) != 1 || full[0] != loc {
		t.Fatal("complete history did not agree with point", full, err)
	}
	return a, store, loc
}

func assertNoPublicTXLocator064(t *testing.T, a *app, txid string, beforeHeight int64) {
	t.Helper()
	r, found, err := a.indexedTransactionBeforeContext(context.Background(), txid, beforeHeight)
	if err != nil || found || r.TxID != "" || r.TransactionVerified || r.LocatorVerified {
		t.Fatal("retired TXID resolver exposed archived evidence", r, found, err)
	}
	if releaseFeatureAvailable("tx-locator") {
		t.Fatal("standalone locator unexpectedly active")
	}
	if r, err := a.resolveTransactionViaOverlayContext(context.Background(), txid); err == nil || r.TransactionVerified || r.LocatorVerified || r.TxID != "" {
		t.Fatal("public transaction lookup promoted private history", r, err)
	}
}
