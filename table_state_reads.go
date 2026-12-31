package main

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"./internal/leveldb"
)

// Only the lookups in a transition can run concurrently. A short queue lets
// the shared row traversal supply keys once, including those for the absence
// checks on creates. All callbacks, undo construction and writes stay ordered.
type stateReadStep struct {
	key    string
	apply  func([]byte) error
	before []byte
	err    error
}

type stateReadQueue struct {
	ctx     context.Context
	batch   *stateBatch
	readers int
	steps   []stateReadStep
}

const stateReadWindow = 2048

func (b *stateBatch) readQueue(ctx context.Context, rows int) *stateReadQueue {
	q := &stateReadQueue{ctx: ctx, batch: b}
	// Only the engine's database reader guarantees concurrent reads. Tiny
	// transitions and alternate readers use the ordinary synchronous path.
	_, local := b.base.(*leveldb.DB)
	_, scoped := b.base.(*statePartition)
	if (local || scoped) && rows >= 128 {
		q.readers = min(8, runtime.GOMAXPROCS(0))
		if q.readers > 1 {
			q.steps = make([]stateReadStep, 0, min(rows, stateReadWindow))
		}
	}
	return q
}

// An empty key marks an ordered check, such as verifying a transaction's
// totals after all of its inputs. It has no associated database read.
func (q *stateReadQueue) add(key string, apply func([]byte) error) error {
	if q.readers <= 1 {
		if key == "" {
			return apply(nil)
		}
		v, err := q.batch.read(key)
		if err != nil {
			return err
		}
		return apply(v)
	}
	q.steps = append(q.steps, stateReadStep{key: key, apply: apply})
	if len(q.steps) == stateReadWindow {
		return q.flush()
	}
	return nil
}

func (q *stateReadQueue) flush() error {
	if len(q.steps) == 0 {
		return q.ctx.Err()
	}
	// Each worker owns disjoint ranges of the queue. No one mutates the
	// batch or advances the checkpoint while these reads are in flight.
	const chunk = 32
	var next atomic.Int32
	worker := func() {
		for q.ctx.Err() == nil {
			i := int(next.Add(chunk)) - chunk
			if i >= len(q.steps) {
				return
			}
			for j := i; j < min(i+chunk, len(q.steps)); j++ {
				s := &q.steps[j]
				if s.key != "" {
					s.before, s.err = q.batch.read(s.key)
				}
			}
		}
	}
	var wg sync.WaitGroup
	for i := 1; i < min(q.readers, (len(q.steps)+chunk-1)/chunk); i++ {
		wg.Go(worker)
	}
	worker()
	wg.Wait()
	for i := range q.steps {
		if err := q.ctx.Err(); err != nil {
			return err
		}
		s := &q.steps[i]
		if s.err != nil {
			return s.err
		}
		// A preceding transaction may have created this coin, or spent it
		// already. A staged deletion (nil) also overrides a successful read.
		if v, ok := q.batch.dirty[s.key]; ok {
			s.before = v.value
		}
		if err := s.apply(s.before); err != nil {
			return err
		}
	}
	clear(q.steps)
	q.steps = q.steps[:0]
	return nil
}
