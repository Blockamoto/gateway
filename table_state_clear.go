package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"./internal/leveldb"
	"./internal/leveldb/opt"
)

// A retention review belongs to a particular logical checkpoint. A sibling
// flush or compaction can change every physical filename without changing
// the selection. Never use an inventory of the entire DB to clear an owner.
func (p tableStorePin) reviewStateFiles(ctx context.Context) (stateInventory, error) {
	if p.legacyTransactions {
		return inspectState(ctx, p)
	}
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	inv, e := inspectState(ctx, p)
	if e != nil || inv.root == nil {
		return inv, e
	}
	d, e := slot.borrow(ctx, p, false)
	if e != nil {
		return stateInventory{}, e
	}
	if d == nil {
		if slot.writer != nil && slot.writer.files.dir == statePath(p) {
			return stateInventory{}, nil
		}
		d, e = openTableState(ctx, p, false)
		if e != nil || d == nil {
			return stateInventory{}, e
		}
		defer d.close()
	}
	r, e := d.db.receipt()
	if e != nil || r.Revision == "" {
		return stateInventory{}, e
	}
	if !r.Clearing {
		h, e := d.head()
		if e != nil {
			return stateInventory{}, e
		}
		if !p.acceptsState(h) {
			return stateInventory{}, errStateData
		}
	}
	inv.scope = &r
	inv.Size = r.Bytes
	inv.Removing = r.Clearing
	return inv, nil
}

func (inv stateInventory) clearOwner(ctx context.Context, p tableStorePin) (err error) {
	if inv.scope == nil || inv.scope.Owner != p.owner() || p.legacyTransactions {
		return errStateChanged
	}
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.owners[p.owner()] {
		return fmt.Errorf("stop this state index before clearing it")
	}
	slot.preview = nil
	fresh, e := inspectState(ctx, p)
	if e != nil {
		return e
	}
	if fresh.Removing || fresh.root == nil || !os.SameFile(inv.root, fresh.root) {
		return errStateChanged
	}
	d, e := slot.borrow(ctx, p, true)
	if e != nil {
		return e
	}
	if d == nil {
		d, e = openTableState(ctx, p, true)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, d.close()); p.app.refreshIndexUsage() }()
	}
	if e = d.check(p); e != nil {
		return e
	}
	r, e := d.db.receipt()
	if e != nil {
		return e
	}
	if r != *inv.scope || len(d.db.prefix) == 0 {
		return errStateChanged
	}
	return d.clearPartition(ctx, p, r)
}

// A durable marker fences the whole owner before the first deletion. On
// interruption its data remain unavailable until a fresh confirmed review.
// Leave the end of the namespace and all neighbours to the database engine.
func (d *tableStateDB) clearPartition(ctx context.Context, p tableStorePin, r partitionReceipt) error {
	s := d.db
	if len(s.prefix) == 0 || s.owner != r.Owner || r.Owner != p.owner() {
		return errStateChanged
	}
	write := func(batch *leveldb.Batch) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := p.writable(); e != nil {
			return e
		}
		if e := d.check(p); e != nil {
			return e
		}
		if e := s.raw.Write(batch, &opt.WriteOptions{Sync: true}); e != nil {
			d.syncFailed.Store(true)
			return errors.Join(errStateSync, e)
		}
		return nil
	}
	if !r.Clearing {
		r.Clearing = true
		batch := new(leveldb.Batch)
		if e := s.record(batch, r); e != nil {
			return e
		}
		if e := write(batch); e != nil {
			return e
		}
	}
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		batch := new(leveldb.Batch)
		it := s.raw.NewIterator(s.bounds(nil), &opt.ReadOptions{Strict: opt.StrictAll, DontFillCache: true})
		// Release the snapshot between batches so compaction can proceed.
		more := it.First()
		for more && batch.Len() < 16384 {
			if e := ctx.Err(); e != nil {
				it.Release()
				return e
			}
			batch.Delete(it.Key())
			r.Bytes -= int64(len(it.Key()) + len(it.Value()))
			more = it.Next()
		}
		e := it.Error()
		it.Release()
		if e != nil {
			return e
		}
		if !more {
			batch.Delete(s.receiptKey())
		} else {
			if e = s.record(batch, r); e != nil {
				return e
			}
		}
		if e = write(batch); e != nil {
			return e
		}
		if !more {
			return nil
		}
	}
}
