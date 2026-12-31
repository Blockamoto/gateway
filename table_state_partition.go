package main

// A short prefix inside one database isolates each state owner, including
// its checkpoints, reverse log, verification headers and retained history.
// The shared catalogue assigns prefixes once. Never recycle one after a
// clear. Prefix zero is reserved for the per-owner commit receipts.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"./internal/leveldb"
	"./internal/leveldb/iterator"
	"./internal/leveldb/opt"
	"./internal/leveldb/util"
)

type stateOwner struct {
	ID     string
	Recipe string
}

func (p tableStorePin) owner() stateOwner {
	if x := p.customState(); x != nil {
		return stateOwner{x.id, x.hash}
	}
	return stateOwner{ID: coinTrack}
}

func (b *transactionsBook) validStates() bool {
	if len(b.States) > maxSavedStreams+1 {
		return false
	}
	seen := make(map[stateOwner]bool, len(b.States))
	for _, owner := range b.States {
		if seen[owner] || !statefulID(owner.ID) || (owner.Recipe == "" && owner.ID != coinTrack) || (owner.Recipe != "" && !recipeStoreHashValid(owner.Recipe)) {
			return false
		}
		seen[owner] = true
	}
	return true
}

func (p tableStorePin) statePrefix(ctx context.Context, write bool) ([]byte, error) {
	if p.legacyTransactions {
		return nil, nil
	}
	// The caller holds the folder lock. An older projection can still have
	// the history pinned to the instant before this owner was registered.
	p.book = nil
	b, err := p.transactionBook()
	if err != nil {
		return nil, err
	}
	owner := p.owner()
	n := slices.Index(b.States, owner)
	if n < 0 {
		if !write {
			return nil, nil
		}
		if len(b.States) >= maxSavedStreams+1 {
			return nil, fmt.Errorf("the shared state catalogue is full")
		}
		n = len(b.States)
		b.States = append(b.States, owner)
		if err = p.publishTransactions(ctx, &b); err != nil {
			return nil, err
		}
	}
	if owner.Recipe == "" {
		return []byte{1}, nil
	}
	return []byte{2 + byte(n>>8), byte(n)}, nil
}

type stateCursorReader interface {
	stateReader
	NewIterator(*util.Range, *opt.ReadOptions) iterator.Iterator
}

type statePartition struct {
	raw    *leveldb.DB
	prefix []byte
	owner  stateOwner
}

func (s *statePartition) key(k []byte) []byte {
	if len(s.prefix) == 0 {
		return k
	}
	b := make([]byte, len(s.prefix)+len(k))
	copy(b, s.prefix)
	copy(b[len(s.prefix):], k)
	return b
}
func (s *statePartition) Get(k []byte, r *opt.ReadOptions) ([]byte, error) {
	return s.raw.Get(s.key(k), r)
}
func (s *statePartition) Has(k []byte, r *opt.ReadOptions) (bool, error) {
	return s.raw.Has(s.key(k), r)
}
func (s *statePartition) Put(k, v []byte, w *opt.WriteOptions) error {
	return s.raw.Put(s.key(k), v, w)
}
func (s *statePartition) Delete(k []byte, w *opt.WriteOptions) error {
	return s.raw.Delete(s.key(k), w)
}
func (s *statePartition) Stats(stats *leveldb.DBStats) error { return s.raw.Stats(stats) }
func (s *statePartition) bounds(r *util.Range) *util.Range {
	if len(s.prefix) == 0 {
		return r
	}
	span := util.BytesPrefix(s.prefix)
	if r != nil {
		if r.Start != nil {
			span.Start = s.key(r.Start)
		}
		if r.Limit != nil {
			span.Limit = s.key(r.Limit)
		}
	}
	return span
}
func (s *statePartition) CompactRange(r util.Range) error { return s.raw.CompactRange(*s.bounds(&r)) }

type partitionCursor struct {
	iterator.Iterator
	scope *statePartition
}

func (i *partitionCursor) Seek(k []byte) bool { return i.Iterator.Seek(i.scope.key(k)) }
func (i *partitionCursor) Key() []byte {
	k := i.Iterator.Key()
	if !bytes.HasPrefix(k, i.scope.prefix) {
		return nil
	}
	return k[len(i.scope.prefix):]
}
func (s *statePartition) NewIterator(r *util.Range, o *opt.ReadOptions) iterator.Iterator {
	it := s.raw.NewIterator(s.bounds(r), o)
	if len(s.prefix) == 0 {
		return it
	}
	return &partitionCursor{it, s}
}

// The receipt travels in the same synchronous batch as the head. A valid
// digest alone cannot transfer a namespace between recipe revisions.
type partitionReceipt struct {
	Commit   string // A clear review expires even when a rebuild produces an identical tip.
	Owner    stateOwner
	Revision string
	Bytes    int64
	Clearing bool
	Checksum string
}

func (r partitionReceipt) digest() string    { r.Checksum = ""; return indexDigest(r) }
func (s *statePartition) receiptKey() []byte { return append([]byte{0}, s.prefix...) }
func (s *statePartition) receipt() (partitionReceipt, error) {
	result := partitionReceipt{Owner: s.owner}
	if len(s.prefix) == 0 {
		return result, nil
	}
	raw, e := s.raw.Get(s.receiptKey(), nil)
	if errors.Is(e, leveldb.ErrNotFound) {
		it := s.NewIterator(nil, &opt.ReadOptions{Strict: opt.StrictAll})
		defer it.Release()
		if it.First() || it.Error() != nil {
			return partitionReceipt{}, errStateData
		}
		return result, nil
	}
	if e != nil {
		return partitionReceipt{}, e
	}
	var r partitionReceipt
	if len(raw) > 1024 || json.Unmarshal(raw, &r) != nil || r.Owner != s.owner || !recipeStoreHashValid(r.Revision) || r.Bytes <= 0 || r.Bytes > 1<<60 || r.Commit == "" || r.Checksum != r.digest() {
		return partitionReceipt{}, errStateData
	}
	return r, nil
}
func (s *statePartition) record(b *leveldb.Batch, r partitionReceipt) error {
	if r.Owner != s.owner || r.Bytes <= 0 || r.Bytes > 1<<60 || !recipeStoreHashValid(r.Revision) {
		return errStateData
	}
	r.Commit = randomRequestID()
	r.Checksum = r.digest()
	raw, e := json.Marshal(r)
	if e == nil {
		b.Put(s.receiptKey(), raw)
	}
	return e
}

func (d *tableStateDB) head() (stateHead, error) {
	h, e := readStateHead(d.db)
	if e != nil || len(d.db.prefix) == 0 {
		return h, e
	}
	r, e := d.db.receipt()
	if e != nil {
		return stateHead{}, e
	}
	if r.Clearing {
		return stateHead{}, fmt.Errorf("this state removal was interrupted. Review the remaining result before retrying")
	}
	if r.Revision != h.Revision {
		return stateHead{}, errStateData
	}
	h.logicalBytes = r.Bytes
	return h, nil
}

// Prefix at encoding time to avoid retaining a second full recovery batch.
// Live value lengths are known at the first read of a mutation. Only small
// metadata and retired log entries need a previous size lookup.
type partitionBatch struct {
	scope *statePartition
	batch *leveldb.Batch
	width int
	bytes int64
	err   error
}

func (w *partitionBatch) account(key, value []byte) {
	if len(key) == w.width || w.err != nil {
		return
	}
	old, e := w.scope.Get(key, stateIngestRead)
	if e == nil {
		w.bytes -= int64(len(w.scope.prefix) + len(key) + len(old))
	} else if !errors.Is(e, leveldb.ErrNotFound) {
		w.err = e
		return
	}
	if value != nil {
		w.bytes += int64(len(w.scope.prefix) + len(key) + len(value))
	}
}
func (w *partitionBatch) Put(k, v []byte) {
	w.account(k, v)
	w.batch.Put(w.scope.key(k), v)
}
func (w *partitionBatch) Delete(k []byte) {
	w.account(k, nil)
	w.batch.Delete(w.scope.key(k))
}

func (s *statePartition) encode(ctx context.Context, p tableStorePin, b *stateBatch, old stateHead) (*leveldb.Batch, error) {
	batch := new(leveldb.Batch)
	var sink leveldb.BatchReplay = batch
	scoped := &partitionBatch{scope: s, batch: batch, width: b.head.Policy.KeyBytes}
	if len(s.prefix) > 0 {
		if b.base != s {
			return nil, errStateChanged
		}
		delta := int64(b.head.tip().Rows) - int64(old.tip().Rows)
		scoped.bytes = old.logicalBytes + b.valueDelta + delta*int64(scoped.width+len(s.prefix))
		sink = scoped
	}
	if err := b.encodeTo(ctx, sink); err != nil {
		return nil, err
	}
	if err := b.saveUndoHeaders(ctx, p, sink); err != nil {
		return nil, err
	}
	if scoped.err != nil {
		return nil, scoped.err
	}
	if len(s.prefix) > 0 {
		b.head.logicalBytes = scoped.bytes
		if err := s.record(batch, partitionReceipt{Owner: s.owner, Revision: b.head.Revision, Bytes: scoped.bytes}); err != nil {
			return nil, err
		}
	}
	return batch, nil
}

// Under slot.mu, create a scoped view of the open physical handle. The
// last owning runner closes it. Settings and status never steal ownership.
func (slot *tableStateSlot) borrow(ctx context.Context, p tableStorePin, write bool) (*tableStateDB, error) {
	d := slot.writer
	if d == nil || d.files.dir != statePath(p) {
		return nil, nil
	}
	if d.syncFailed.Load() {
		return nil, errStateSync
	}
	prefix, e := p.statePrefix(ctx, write)
	if e != nil {
		return nil, e
	}
	if !p.legacyTransactions && len(prefix) == 0 {
		return nil, nil
	}
	view := &tableStateDB{db: &statePartition{raw: d.db.raw, prefix: prefix, owner: p.owner()}, files: d.files, syncFailed: d.syncFailed}
	return view, view.check(p)
}
