package main

import (
	"./internal/leveldb"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestRetentionIncrementalCheckpoints(t *testing.T) {
	db := stateMemory(t)
	policy := fieldRunTrack{Amounts: true, Scripts: true}.coinPolicy()
	b, err := newStateBatch(db, stateHead{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	extend := func(i int64) {
		block := fmt.Sprintf("%064x", i)
		parent := b.head.tip().Hash
		if i == 0 {
			block, parent = genesisHashDisplay, zeroHashDisplay
		}
		tr, e := b.begin(i, block, parent)
		if e != nil {
			t.Fatal(e)
		}
		if i == 1 {
			// A valid live key can have the same prefix as a recovery frame.
			k := string(append(frameKey(12), make([]byte, 31)...))
			if e = tr.set(k, nil, []byte("test payload")); e != nil {
				t.Fatal(e)
			}
		}
		if e = tr.finish(); e != nil {
			t.Fatal(e)
		}
	}
	for i := int64(0); i <= 288; i++ {
		extend(i)
	}
	before := stateCommitTest(t, db, b)
	b, err = newStateBatch(db, before, policy)
	if err != nil {
		t.Fatal(err)
	}
	extend(289)
	var delta leveldb.Batch
	b.head.Revision = b.head.digest()
	if e := b.saveFrames(&delta); e != nil {
		t.Fatal(e)
	}
	old, _ := json.Marshal(b.head)
	if delta.Len() != 3 || len(delta.Dump()) > 512 {
		t.Fatalf("expected one frame out, one in, one manifest, got %d operations and %d bytes", delta.Len(), len(delta.Dump()))
	}
	t.Logf("289 checkpoints, prior head JSON=%d bytes, one-block replacement in batch=%d bytes", len(old), len(delta.Dump()))
	h := stateCommitTest(t, db, b)
	if _, e := db.Get(frameKey(0), nil); !errors.Is(e, leveldb.ErrNotFound) {
		t.Fatal("expired frame remains")
	}
	b, err = newStateBatch(db, h, policy)
	if err != nil {
		t.Fatal(err)
	}
	if e := b.rewind(t.Context()); e != nil {
		t.Fatal(e)
	}
	stateCommitTest(t, db, b)
	if _, e := db.Get(frameKey(289), nil); !errors.Is(e, leveldb.ErrNotFound) {
		t.Fatal("reverted frame remains")
	}
	raw, err := db.Get(frameKey(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	raw[3] ^= 1
	if err = db.Put(frameKey(1), raw, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = readStateHead(db); !errors.Is(err, errStateData) {
		t.Fatal("accepted different frame", err)
	}
	if err = db.Delete(frameKey(1), nil); err != nil {
		t.Fatal(err)
	}
	if _, err = readStateHead(db); !errors.Is(err, errStateData) {
		t.Fatal("accepted missing frame", err)
	}
}
