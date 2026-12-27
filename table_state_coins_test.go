package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"./internal/leveldb"
	"./internal/leveldb/opt"
	"./internal/leveldb/storage"
)

func stateMemory(t *testing.T) *leveldb.DB {
	t.Helper()
	db, e := leveldb.Open(storage.NewMemStorage(), &opt.Options{Strict: opt.StrictAll})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func stateCommitTest(t *testing.T, db *leveldb.DB, b *stateBatch) stateHead {
	t.Helper()
	q, e := b.encode(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Write(q, &opt.WriteOptions{Sync: true}); e != nil {
		t.Fatal(e)
	}
	h, e := readStateHead(db)
	if e != nil || h.Revision != b.head.Revision {
		t.Fatalf("state commit %s %v", h.Revision, e)
	}
	return h
}
func stateViewTest(t *testing.T, bodies [][]byte, h int64) *blockView {
	t.Helper()
	v, e := parseBlockAtTarget(columnTarget(h, bodies[h][:80]), bodies[h], "sample", false)
	if e != nil {
		t.Fatal(e)
	}
	return &v
}

func TestRetentionCapacityHintsDoNotChangeRecovery(t *testing.T) {
	p := statePolicy{ID: "custom.key", KeyBytes: 8, Depth: 288}
	var wantLog []byte
	var wantRevision string
	for _, hint := range []int{0, 32, 64, 500, 1<<16 + 1} {
		db := stateMemory(t)
		b, err := newStateBatch(db, stateHead{}, p)
		if err != nil {
			t.Fatal(err)
		}
		put := func(step *stateTransition, k string, v []byte) {
			t.Helper()
			prev, err := b.read(k)
			if err != nil {
				t.Fatal(err)
			}
			if err = step.set(k, prev, v); err != nil {
				t.Fatal(err)
			}
		}
		large := bytes.Repeat([]byte{3}, 1<<15)
		step, err := b.begin(0, genesisHashDisplay, zeroHashDisplay)
		if err != nil {
			t.Fatal(err)
		}
		step.reserve(hint)
		if hint > 1<<16 && cap(step.changes) != 0 {
			t.Fatal("large hint reserved unbounded space")
		}
		put(step, "base-key", large)
		if err = step.finish(); err != nil {
			t.Fatal(err)
		}
		step, err = b.begin(1, stateTestID(1), genesisHashDisplay)
		if err != nil {
			t.Fatal(err)
		}
		step.reserve(hint)
		put(step, "base-key", []byte("intermediate"))
		step.reserve(100) // A late estimate must never replace an existing change.
		put(step, "base-key", nil)
		for i := 0; i < 63; i++ {
			k := fmt.Sprintf("%08d", i)
			put(step, k, []byte{byte(i)})
			if i%2 == 0 {
				put(step, k, nil)
			}
		}
		if err = step.finish(); err != nil {
			t.Fatal(err)
		}
		head := stateCommitTest(t, db, b)
		if hint == 0 {
			wantLog, wantRevision = b.logs[1], head.Revision
		}
		if !bytes.Equal(wantLog, b.logs[1]) || wantRevision != head.Revision || head.tip().Rows != 31 {
			t.Fatalf("hint %d changed the saved state", hint)
		}
		b, err = newStateBatch(db, head, p)
		if err != nil || b.rewind(t.Context()) != nil {
			t.Fatalf("hint %d failed recovery", hint)
		}
		if got, err := b.read("base-key"); err != nil || !bytes.Equal(got, large) || b.head.tip().Rows != 1 {
			t.Fatalf("hint %d failed to restore original row", hint)
		}
	}
}

func TestRetentionCrossBlockNetWrite(t *testing.T) {
	db := stateMemory(t)
	p := statePolicy{ID: "custom.key", KeyBytes: 8, Depth: 288}
	apply := func(b *stateBatch, n int64, value []byte) {
		t.Helper()
		id, parent := stateTestID(n), b.head.tip().Hash
		if n == 0 {
			id, parent = genesisHashDisplay, zeroHashDisplay
		}
		step, err := b.begin(n, id, parent)
		if err != nil {
			t.Fatal(err)
		}
		old, err := b.read("test-key")
		if err != nil || step.set("test-key", old, value) != nil || step.finish() != nil {
			t.Fatal("apply", n, err)
		}
	}
	b, _ := newStateBatch(db, stateHead{}, p)
	apply(b, 0, nil)
	apply(b, 1, []byte("transient"))
	apply(b, 2, nil)
	if len(b.dirty) != 0 || len(b.logs) != 2 {
		t.Fatal("an uncommitted creation and retirement need only the two rollback records")
	}
	h := stateCommitTest(t, db, b)
	b, _ = newStateBatch(db, h, p)
	if err := b.rewind(t.Context()); err != nil {
		t.Fatal(err)
	}
	h = stateCommitTest(t, db, b)
	b, _ = newStateBatch(db, h, p)
	if got, err := b.read("test-key"); err != nil || string(got) != "transient" {
		t.Fatal("could not recover intermediate value", got, err)
	}
	apply(b, 2, []byte("replacement"))
	apply(b, 3, nil)
	if len(b.dirty) != 1 {
		t.Fatal("missing deletion for previously committed row")
	}
	stateCommitTest(t, db, b)
	if _, err := db.Get([]byte("test-key"), nil); err != leveldb.ErrNotFound {
		t.Fatal("previous row survived replacement and removal", err)
	}
}

func TestRetentionNativeFourSelections(t *testing.T) {
	ctx := context.Background()
	_, _, bodies := readyFixture(t, 170)
	for mode := 0; mode < 4; mode++ {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			p := fieldRunTrack{Amounts: mode&1 != 0, Scripts: mode&2 != 0}.coinPolicy()
			db := stateMemory(t)
			b, e := newStateBatch(db, stateHead{}, p)
			if e != nil {
				t.Fatal(e)
			}
			origin := stateViewTest(t, bodies, 9).Transactions[0]
			k, _ := coinKey(origin.TxID, 0)
			var start stateHead
			var locs []*locatorBatch
			for _, id := range locatorIDs {
				locs = append(locs, &locatorBatch{ID: id})
			}
			for i := int64(0); i <= 170; i++ {
				v := stateViewTest(t, bodies, i)
				c, e := b.coins(v)
				if e != nil {
					t.Fatal(i, e)
				}
				if e = projectCheckedBlock(ctx, v, locs, c); e != nil {
					t.Fatal(i, e)
				}
				frame := b.head.tip()
				want := uint64(i)
				if i == 170 {
					want++
				}
				var total uint64
				if p.Amounts {
					total = uint64(i) * 5000000000
				}
				if frame.Rows != want || frame.Total != total {
					t.Fatal(i, frame)
				}
				if i == 169 {
					start = stateCommitTest(t, db, b)
					b, e = newStateBatch(db, start, p)
					if e != nil {
						t.Fatal(e)
					}
				}
			}
			h := stateCommitTest(t, db, b)
			if row, e := db.Get([]byte(k), nil); e != leveldb.ErrNotFound || len(row) != 0 {
				t.Fatal("still present", e)
			}
			it := db.NewIterator(nil, nil)
			var count, size int
			digest := sha256.New()
			for it.Next() {
				if len(it.Key()) == 36 {
					count++
					size += len(it.Key()) + len(it.Value())
					coin, e := decodeCurrentCoin(p, it.Value(), 170)
					if e != nil {
						t.Fatal(e)
					}
					if p.Amounts && p.Scripts {
						writeCoinDigest(digest, it.Key(), coin)
					}
				}
			}
			if e := it.Error(); e != nil {
				t.Fatal(e)
			}
			it.Release()
			if count != 171 {
				t.Fatal(count)
			}
			// Bitcoin Core 32.1, fresh mainnet chainstate fed the same
			// blocks 1..170 offline, gettxoutsetinfo hash_serialized_3.
			if p.Amounts && p.Scripts {
				sum := sha256.Sum256(digest.Sum(nil))
				if got := reverseHex(sum[:]); got != "7105b60f83d299f471759ec2c7900a2f15b61573b94dea3c94060e925fcf1417" {
					t.Fatalf("whole set differs from Bitcoin Core at 170: %s", got)
				}
			}
			t.Logf("mode=%d rows=%d live key and value bytes=%d", mode, count, size)
			back, e := newStateBatch(db, h, p)
			if e != nil {
				t.Fatal(e)
			}
			if e = back.rewind(ctx); e != nil {
				t.Fatal(e)
			}
			h = stateCommitTest(t, db, back)
			if h.Revision != start.Revision {
				t.Fatal("undo failed")
			}
			raw, e := db.Get([]byte(k), nil)
			if e != nil {
				t.Fatal(e)
			}
			coin, e := decodeCurrentCoin(p, raw, 169)
			if e != nil || coin.Height != 9 || coin.Tx != 0 || p.Amounts != (coin.Amount == 5000000000) || p.Scripts != (hex.EncodeToString(coin.Script) == origin.Outputs[0].ScriptPubKey) {
				t.Fatal(e, coin)
			}
			for _, l := range locs {
				if len(l.Blocks) != 171 {
					t.Fatal(l.ID)
				}
			}
		})
	}
}

// A second, non-coin application of the same lifecycle. Changing the latest
// note repeatedly has one before-image. A transient tag has no history.
func TestRetentionCustomKeysAndBoundaries(t *testing.T) {
	ctx := context.Background()
	db := stateMemory(t)
	p := statePolicy{ID: "custom.last-note", KeyBytes: 8, Depth: 288}
	b, _ := newStateBatch(db, stateHead{}, p)
	for i := int64(0); i <= 289; i++ {
		hash := fmt.Sprintf("%064x", i)
		parent := b.head.tip().Hash
		if i == 0 {
			hash = genesisHashDisplay
			parent = zeroHashDisplay
		}
		tr, e := b.begin(i, hash, parent)
		if e != nil {
			t.Fatal(e)
		}
		prior, e := b.read("lastnote")
		if e != nil {
			t.Fatal(e)
		}
		if e = tr.set("lastnote", prior, []byte("first")); e != nil {
			t.Fatal(e)
		}
		if e = tr.set("lastnote", []byte("first"), []byte(fmt.Sprint(i))); e != nil {
			t.Fatal(e)
		}
		if e = tr.set("shorttag", nil, []byte("yes")); e != nil {
			t.Fatal(e)
		}
		if e = tr.set("shorttag", []byte("yes"), nil); e != nil {
			t.Fatal(e)
		}
		if e = tr.finish(); e != nil {
			t.Fatal(e)
		}
		if i > 0 && bytes.Contains(b.logs[i], []byte("shorttag")) {
			t.Fatal("transient key leaked into undo")
		}
	}
	h := stateCommitTest(t, db, b)
	if len(h.Frames) != 289 || h.Frames[0].Height != 1 || h.tip().Rows != 1 {
		t.Fatal(h.tip())
	}
	if exists, _ := db.Has(undoKey(1), nil); exists {
		t.Fatal("expired undo retained")
	}
	b, _ = newStateBatch(db, h, p)
	for i := 0; i < 288; i++ {
		if e := b.rewind(ctx); e != nil {
			t.Fatal(e)
		}
	}
	if e := b.rewind(ctx); e != errStateBranch {
		t.Fatal("accepted block 289", e)
	}
	if v, e := b.read("lastnote"); e != nil || string(v) != "1" {
		t.Fatal("incorrect first-touch restore", string(v), e)
	}
	if e := db.Put(undoKey(289), []byte("bad"), nil); e != nil {
		t.Fatal(e)
	}
	b, _ = newStateBatch(db, h, p)
	if e := b.rewind(ctx); e != errStateData {
		t.Fatal("damaged undo was trusted")
	}
}
