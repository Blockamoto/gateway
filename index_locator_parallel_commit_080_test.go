package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIndexLocatorParallelCommitFailureRetry080(t *testing.T) {
	ctx := context.Background()
	serial, parallel := locatorBatchTestStore(t), locatorBatchTestStore(t)
	seed := parallelLocatorBlock080(0, "")
	for _, store := range []*indexStore{serial, parallel} {
		if err := store.BeginLocatorBatch(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(store.AbortLocatorBatch)
		if err := store.appendBlock(seed, 0, "ephemeral"); err != nil {
			t.Fatal(err)
		}
		if err := store.flushLocatorBatchWorkers(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}
	oldFiles := parallelLocatorFiles080(t, parallel.dir)
	oldStats := parallel.LocatorWriteStats()
	oldHead := parallel.DurableCheckpoint().Commitment
	reader, err := indexStoreHead(parallel.profileRoot, "tx-locator")
	if err != nil {
		t.Fatal(err)
	}
	previous := seed.Hash
	for height := int64(1); height <= 3; height++ {
		block := parallelLocatorBlock080(height, previous)
		for _, store := range []*indexStore{serial, parallel} {
			if err := store.appendBlock(block, 0, "ephemeral"); err != nil {
				t.Fatal(err)
			}
		}
		previous = block.Hash
	}
	if err := serial.flushLocatorBatchWorkers(ctx, 1); err != nil {
		t.Fatal(err)
	}
	pending, pendingBytes, pendingRecords := parallel.LocatorBatchStats()
	expectedCommits := map[string]string{}
	for _, staged := range parallel.locatorBatch.commits {
		relative := filepath.Join("commits", staged.checkpoint.Commitment+".json")
		expectedCommits[relative] = string(staged.json)
		if _, exists := oldFiles[relative]; exists {
			t.Fatal("failure fixture unexpectedly reuses a durable commit", relative)
		}
	}
	// A real filesystem collision fails an immutable commit replacement before
	// the packed, active-table or head phases. Scheduling may let zero or more
	// siblings finish first, so physical accounting follows the files present.
	collision := filepath.Join(parallel.dir, "commits", parallel.locatorBatch.commits[0].checkpoint.Commitment+".json")
	if err := os.Mkdir(collision, 0700); err != nil {
		t.Fatal(err)
	}
	err = parallel.flushLocatorBatchWorkers(ctx, 4)
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("commit path collision did not retain its filesystem failure", err)
	}
	if info, err := os.Stat(collision); err != nil || !info.IsDir() {
		t.Fatal("commit failure replaced the owned collision directory", err)
	}
	if entries, err := os.ReadDir(collision); err != nil || len(entries) != 0 {
		t.Fatal("commit failure populated the owned collision directory", entries, err)
	}
	failedFiles := parallelLocatorFiles080(t, parallel.dir)
	for relative, expected := range oldFiles {
		if actual, exists := failedFiles[relative]; !exists || actual != expected {
			t.Fatal("commit failure changed prior durable bytes", relative)
		}
	}
	var succeeded int64
	for relative, actual := range failedFiles {
		if _, existed := oldFiles[relative]; existed {
			continue
		}
		if expected, staged := expectedCommits[relative]; !staged || actual != expected {
			t.Fatal("commit failure left a temporary, partial or non-commit file", relative)
		}
		succeeded++
	}
	failedStats := parallel.LocatorWriteStats()
	if failedStats.CommitWrites-oldStats.CommitWrites != succeeded {
		t.Fatal("commit failure lost successful sibling write accounting", succeeded, oldStats, failedStats)
	}
	before, failed := oldStats, failedStats
	before.CommitWrites, failed.CommitWrites = 0, 0
	before.FlushNanoseconds, failed.FlushNanoseconds = 0, 0
	if !reflect.DeepEqual(before, failed) {
		t.Fatal("commit failure entered a later persistence phase", oldStats, failedStats)
	}
	left, bytes, records := parallel.LocatorBatchStats()
	if left != pending || bytes != pendingBytes || records != pendingRecords || !parallel.locatorBatch.retry || parallel.locatorBatch.headWritten || parallel.DurableCheckpoint().Commitment != oldHead {
		t.Fatal("commit failure changed durable progress or discarded the retry stage")
	}
	current, err := indexStoreHead(parallel.profileRoot, "tx-locator")
	if err != nil || current.checkpoint == nil || current.checkpoint.Commitment != oldHead {
		t.Fatal("commit failure published a different head", current, err)
	}
	if rows, err := reader.bitcoinLocatorRecords(ctx, seed.Transactions[0].TxID); err != nil || len(rows) != 1 || rows[0].Commit != oldHead {
		t.Fatal("commit failure lost the prior approved lookup", rows, err)
	}
	// Remove only this explicit, owned, empty fixture directory; leave all
	// successfully written immutable siblings for the normal retry to handle.
	if err := os.Remove(collision); err != nil {
		t.Fatal(err)
	}
	if err := parallel.flushLocatorBatchWorkers(ctx, 4); err != nil {
		t.Fatal("commit collision could not be retried after its removal", err)
	}
	requireParallelLocatorFiles080(t, serial, parallel)
	finalStats, serialStats := parallel.LocatorWriteStats(), serial.LocatorWriteStats()
	if finalStats.CommitWrites != serialStats.CommitWrites+succeeded {
		t.Fatal("commit retry hid or duplicated immutable write accounting", succeeded, serialStats, finalStats)
	}
	finalStats.CommitWrites, serialStats.CommitWrites = 0, 0
	finalStats.FlushNanoseconds, serialStats.FlushNanoseconds = 0, 0
	if !reflect.DeepEqual(finalStats, serialStats) {
		t.Fatal("commit retry changed row or publication accounting", serialStats, finalStats)
	}
	if pending, _, _ := parallel.LocatorBatchStats(); pending != 0 || parallel.locatorBatch.retry || parallel.DurableCheckpoint().Commitment != serial.DurableCheckpoint().Commitment {
		t.Fatal("commit retry retained staging or changed the durable prefix")
	}
}
