package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These deliberately synthetic decoded blocks test storage only. They do not
// claim Bitcoin validation. Multiple outer and inner prefixes exercise the
// physical workers while the existing immutable batch format remains fixed.
func parallelLocatorBlock080(height int64, previous string) blockView {
	b := locatorBatchTestBlock(height, previous, 16)
	for i := range b.Transactions {
		b.Transactions[i].TxID = fmt.Sprintf("%02x%02x", i%8, (i/8+int(height))%4) + b.Transactions[i].TxID[4:]
	}
	return b
}

func parallelLocatorFiles080(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[relative] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func requireParallelLocatorFiles080(t *testing.T, serial, parallel *indexStore) {
	t.Helper()
	want, got := parallelLocatorFiles080(t, serial.dir), parallelLocatorFiles080(t, parallel.dir)
	if len(want) != len(got) {
		t.Fatalf("serial and parallel file sets differ: %d != %d", len(want), len(got))
	}
	for path, expected := range want {
		if actual, exists := got[path]; !exists || actual != expected {
			t.Fatalf("serial and parallel persistent bytes differ: %s", path)
		}
	}
}

func waitParallelLocatorSignal080(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(30 * time.Second):
		t.Fatal("bounded locator worker did not reach its gate")
	}
}

func TestIndexLocatorPersistenceWorkerBounds080(t *testing.T) {
	for _, test := range []struct{ requested, jobs, expected int }{{0, 7, 1}, {2, 7, 2}, {100, 7, 4}, {100, 2, 2}} {
		t.Run(fmt.Sprintf("workers_%d_jobs_%d", test.requested, test.jobs), func(t *testing.T) {
			entered := make(chan struct{}, test.jobs)
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			var active, peak, completed atomic.Int32
			seen := make([]atomic.Int32, test.jobs)
			done := make(chan error, 1)
			go func() {
				done <- runLocatorPersistence(context.Background(), test.jobs, test.requested, func(ctx context.Context, i int) error {
					n := active.Add(1)
					defer active.Add(-1)
					for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
					}
					seen[i].Add(1)
					entered <- struct{}{}
					<-release
					completed.Add(1)
					return ctx.Err()
				})
			}()
			defer unblock()
			for i := 0; i < test.expected; i++ {
				waitParallelLocatorSignal080(t, entered)
			}
			if got := active.Load(); got != int32(test.expected) {
				t.Fatalf("wrong simultaneous worker count: %d != %d", got, test.expected)
			}
			select {
			case <-entered:
				t.Fatal("worker limit was exceeded")
			case <-done:
				t.Fatal("persistence returned while workers were blocked")
			case <-time.After(20 * time.Millisecond):
			}
			unblock()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if active.Load() != 0 || peak.Load() != int32(test.expected) || completed.Load() != int32(test.jobs) {
				t.Fatal("workers did not join or job count changed", active.Load(), peak.Load(), completed.Load())
			}
			for i := range seen {
				if seen[i].Load() != 1 {
					t.Fatal("job was omitted or duplicated", i, seen[i].Load())
				}
			}
		})
	}
}

func TestIndexLocatorPersistenceCancellationRetainsIOFailure080(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{}, 2)
	cancelledWorker := make(chan struct{})
	releaseIO := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(releaseIO) }) }
	defer unblock()
	fault := errors.New("late non-cancellation persistence failure")
	var active atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runLocatorPersistence(ctx, 2, 2, func(work context.Context, i int) error {
			active.Add(1)
			defer active.Add(-1)
			entered <- struct{}{}
			if i == 0 {
				<-work.Done()
				close(cancelledWorker)
				return work.Err()
			}
			<-releaseIO // Models a file operation which cannot be cancelled in flight.
			return fault
		})
	}()
	waitParallelLocatorSignal080(t, entered)
	waitParallelLocatorSignal080(t, entered)
	cancel()
	waitParallelLocatorSignal080(t, cancelledWorker)
	select {
	case err := <-done:
		t.Fatal("cancellation returned before the in-flight file operation joined", err)
	case <-time.After(20 * time.Millisecond):
	}
	unblock()
	if err := <-done; !errors.Is(err, fault) || active.Load() != 0 {
		t.Fatal("cancellation masked an I/O failure or left a worker running", err, active.Load())
	}
}

func TestIndexLocatorParallelFlushExactSerialBytes080(t *testing.T) {
	ctx := context.Background()
	serial, parallel := locatorBatchTestStore(t), locatorBatchTestStore(t)
	for _, store := range []*indexStore{serial, parallel} {
		if err := store.BeginLocatorBatch(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(store.AbortLocatorBatch)
	}
	previous := ""
	var blocks []blockView
	for height := int64(0); height < 5; height++ {
		block := parallelLocatorBlock080(height, previous)
		blocks = append(blocks, block)
		for _, store := range []*indexStore{serial, parallel} {
			if err := store.appendBlock(block, 0, "ephemeral"); err != nil {
				t.Fatal(err)
			}
		}
		previous = block.Hash
		if height != 1 && height != 4 {
			continue
		}
		if err := serial.flushLocatorBatchWorkers(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if err := parallel.flushLocatorBatchWorkers(ctx, 4); err != nil {
			t.Fatal(err)
		}
		requireParallelLocatorFiles080(t, serial, parallel)
		left, right := serial.LocatorWriteStats(), parallel.LocatorWriteStats()
		left.FlushNanoseconds, right.FlushNanoseconds = 0, 0
		if !reflect.DeepEqual(left, right) {
			t.Fatal("parallel flush changed physical-operation accounting", left, right)
		}
	}
	reopened, err := openIndexStore(parallel.profileRoot, "tx-locator")
	if err != nil || reopened.checkpoint == nil || reopened.checkpoint.Commitment != serial.checkpoint.Commitment {
		t.Fatal("parallel prefix did not reopen exactly", reopened, err)
	}
	for _, block := range blocks {
		for i, tx := range block.Transactions {
			rows, err := reopened.bitcoinLocatorRecords(ctx, tx.TxID)
			if err != nil || len(rows) != 1 || rows[0].Height != block.Height || rows[0].TxIndex != i {
				t.Fatal("parallel lookup changed a committed position", block.Height, i, rows, err)
			}
			commit, ready, err := reopened.activeLocatorCommit(block.Height)
			if err != nil || !ready || commit != rows[0].Commit {
				t.Fatal("parallel lookup lost active membership", commit, ready, err)
			}
		}
	}
}

func TestIndexLocatorParallelFlushFailureCancelRetry080(t *testing.T) {
	for _, mode := range []string{"receipt_failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			serial, parallel := locatorBatchTestStore(t), locatorBatchTestStore(t)
			seed := parallelLocatorBlock080(0, "")
			for _, store := range []*indexStore{serial, parallel} {
				if err := store.BeginLocatorBatch(context.Background()); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(store.AbortLocatorBatch)
				if err := store.appendBlock(seed, 0, "ephemeral"); err != nil {
					t.Fatal(err)
				}
				if err := store.flushLocatorBatchWorkers(context.Background(), 1); err != nil {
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
			if err := serial.flushLocatorBatchWorkers(context.Background(), 1); err != nil {
				t.Fatal(err)
			}
			packedDir := filepath.Join(parallel.dir, "locators-packed-v1")
			entered := make(chan struct{}, 8)
			releaseFailure, releasePeers := make(chan struct{}), make(chan struct{})
			var failureOnce, peersOnce sync.Once
			unblockFailure := func() { failureOnce.Do(func() { close(releaseFailure) }) }
			unblockPeers := func() { peersOnce.Do(func() { close(releasePeers) }) }
			var hookCalls, activeHooks atomic.Int32
			fault := errors.New("injected parallel receipt directory acknowledgement failure")
			parallel.locatorSyncDirectory = func(dir string) error {
				if err := syncDirectory(dir); err != nil || dir != packedDir {
					return err
				}
				n := hookCalls.Add(1)
				activeHooks.Add(1)
				defer activeHooks.Add(-1)
				entered <- struct{}{}
				if n == 1 && mode == "receipt_failure" {
					<-releaseFailure
					return fault
				}
				<-releasePeers
				return nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			joined := false
			go func() { done <- parallel.flushLocatorBatchWorkers(ctx, 4) }()
			defer func() {
				cancel()
				unblockFailure()
				unblockPeers()
				if !joined {
					<-done
				}
				parallel.locatorSyncDirectory = nil
			}()
			for i := 0; i < 4; i++ {
				waitParallelLocatorSignal080(t, entered)
			}
			// Every worker is past its receipt replacement but before that
			// receipt's directory acknowledgement. Head and membership stay old.
			for _, relative := range []string{"head.json", filepath.Join("locators-v1", "active-packed-commits.bin"), filepath.Join("locators-v1", "active-packed-commits.bin.receipt.json")} {
				raw, err := os.ReadFile(filepath.Join(parallel.dir, relative))
				if err != nil || string(raw) != oldFiles[relative] {
					t.Fatal("in-flight buckets changed prior head or membership", relative, err)
				}
			}
			current, err := indexStoreHead(parallel.profileRoot, "tx-locator")
			if err != nil || current.checkpoint == nil || current.checkpoint.Commitment != oldHead {
				t.Fatal("in-flight flush exposed a new durable head", current, err)
			}
			readCtx, stopRead := context.WithTimeout(context.Background(), 80*time.Millisecond)
			_, readErr := reader.bitcoinLocatorRecords(readCtx, seed.Transactions[0].TxID)
			stopRead()
			if !errors.Is(readErr, context.DeadlineExceeded) {
				t.Fatal("reader bypassed publication lock or ignored cancellation", readErr)
			}
			if mode == "receipt_failure" {
				unblockFailure()
			} else {
				cancel()
			}
			select {
			case err := <-done:
				joined = true
				t.Fatal("flush returned before blocked sibling I/O joined", err)
			case <-time.After(20 * time.Millisecond):
			}
			unblockPeers()
			err = <-done
			joined = true
			want := fault
			if mode == "cancel" {
				want = context.Canceled
			}
			if !errors.Is(err, want) || activeHooks.Load() != 0 || hookCalls.Load() != 4 {
				t.Fatal("failed flush did not join precisely the admitted workers", err, activeHooks.Load(), hookCalls.Load())
			}
			parallel.locatorSyncDirectory = nil
			failedStats := parallel.LocatorWriteStats()
			if parallel.DurableCheckpoint().Commitment != oldHead || failedStats.HeadWrites != oldStats.HeadWrites || failedStats.ActiveWrites != oldStats.ActiveWrites || failedStats.BatchFlushes != oldStats.BatchFlushes || !parallel.locatorBatch.retry {
				t.Fatal("failed parallel flush advanced durable accounting", oldStats, failedStats)
			}
			if failedStats.RecordsWritten-oldStats.RecordsWritten != 24 || failedStats.ShardAppends-oldStats.ShardAppends != 4 || failedStats.ReceiptWrites-oldStats.ReceiptWrites != 4 {
				t.Fatal("failed parallel workers lost their physical counters", oldStats, failedStats)
			}
			if rows, err := reader.bitcoinLocatorRecords(context.Background(), seed.Transactions[0].TxID); err != nil || len(rows) != 1 || rows[0].Commit != oldHead {
				t.Fatal("prior approved lookup was lost after partial failure", rows, err)
			}
			if err := parallel.flushLocatorBatchWorkers(context.Background(), 4); err != nil {
				t.Fatal("parallel failure did not retry safely", err)
			}
			requireParallelLocatorFiles080(t, serial, parallel)
			finalStats, serialStats := parallel.LocatorWriteStats(), serial.LocatorWriteStats()
			if finalStats.RecordsWritten != serialStats.RecordsWritten || finalStats.BytesWritten != serialStats.BytesWritten || finalStats.ShardAppends != serialStats.ShardAppends || finalStats.HeadWrites != serialStats.HeadWrites || finalStats.ActiveWrites != serialStats.ActiveWrites || finalStats.CommitWrites != serialStats.CommitWrites+3 {
				t.Fatal("retry duplicated rows, changed publication counts or hid commit retries", serialStats, finalStats)
			}
			if pending, _, _ := parallel.LocatorBatchStats(); pending != 0 || parallel.DurableCheckpoint().Commitment != serial.DurableCheckpoint().Commitment {
				t.Fatal("retry retained staging or changed the selected prefix")
			}
		})
	}
}
