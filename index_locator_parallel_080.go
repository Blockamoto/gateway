package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// Only independent files within one existing durability phase overlap. Each
// writer still syncs its file and receipt; every worker joins before the next
// phase, publication, error return or release of the locator mutex.
const indexLocatorPersistenceWorkers = 4

func runLocatorPersistence(ctx context.Context, count, workers int, write func(context.Context, int) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	workers = min(count, max(1, min(workers, indexLocatorPersistenceWorkers)))
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	var next atomic.Int64
	failures := make([]error, count)
	var joined sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		joined.Add(1)
		go func() {
			defer joined.Done()
			for work.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= count {
					return
				}
				if err := write(work, i); err != nil {
					failures[i] = err
					cancel()
					return
				}
			}
		}()
	}
	joined.Wait()
	// A Stop racing an in-flight disk error must not turn that real failure
	// into an ordinary Pause. All I/O has joined, so inspect every result.
	var interrupted error
	for _, err := range failures {
		if err == nil {
			continue
		}
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if interrupted == nil {
			interrupted = err
		}
	}
	if interrupted != nil {
		return interrupted
	}
	return ctx.Err()
}

func (s *indexLocatorWriteStats) add(other indexLocatorWriteStats) {
	s.BatchFlushes += other.BatchFlushes
	s.ShardAppends += other.ShardAppends
	s.ShardSyncs += other.ShardSyncs
	s.ReceiptWrites += other.ReceiptWrites
	s.ActiveWrites += other.ActiveWrites
	s.HeadWrites += other.HeadWrites
	s.CommitWrites += other.CommitWrites
	s.RecordsWritten += other.RecordsWritten
	s.BytesWritten += other.BytesWritten
	s.FlushNanoseconds += other.FlushNanoseconds
}
