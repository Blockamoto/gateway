package main

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"./internal/leveldb"
	"./internal/leveldb/util"
)

// Hide the concrete database to use the serialized fallback on exactly
// the same state and rows, regardless of the test machine's CPU count.
type serialStateReader struct{ stateReader }

// A full catch-up rewrites many more tables than survive at the tip. Once
// compaction drops the last coin, the table's cached filters and index should
// also disappear, even when the cache has spare capacity.
func TestStateReadRetiresObsoleteTables(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	fieldTest(t, a)
	p := windowPin(t, a)
	p.live = false
	store, err := openTableState(t.Context(), p, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	db := store.db
	cacheBytes := func() int {
		t.Helper()
		var s leveldb.DBStats
		if err := db.Stats(&s); err != nil {
			t.Fatal(err)
		}
		return s.BlockCacheSize
	}
	key := []byte("compaction-test")
	if err := db.Put(key, []byte("present"), nil); err != nil {
		t.Fatal(err)
	}
	if err := db.CompactRange(util.Range{}); err != nil {
		t.Fatal(err)
	}
	if got, err := db.Get(key, stateIngestRead); err != nil || string(got) != "present" || cacheBytes() == 0 {
		t.Fatalf("failed to warm table metadata, got %q, error %v", got, err)
	}
	if err := db.Delete(key, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.CompactRange(util.Range{}); err != nil {
		t.Fatal(err)
	}
	// LevelDB frees obsolete table references asynchronously.
	deadline := time.Now().Add(5 * time.Second)
	for cacheBytes() > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("retired tables still occupy %d cache bytes", cacheBytes())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStateReadResourceLimits(t *testing.T) {
	for _, c := range []struct {
		available         uint64
		limit             int64
		files             uint64
		wantMB, wantFiles int
	}{
		{0, -1, 256, 256, 128},
		{32 << 30, -1, 8192, 1536, 4096},
		{32 << 30, 1 << 30, 512, 128, 256},
		{2 << 30, 4 << 30, 65536, 256, 4096},
		{1 << 20, 0, 0, 32, 1},
	} {
		cache, files := stateWriterCache(c.available, c.limit, c.files)
		if cache != c.wantMB<<20 || files != c.wantFiles {
			t.Fatalf("bad budget for %+v: %d bytes, %d files", c, cache, files)
		}
	}
	group := &fieldProjectionGroup{state: &stateBatch{charge: 12 << 20}}
	if !group.full() {
		t.Fatal("ordinary turn staging bound lost")
	}
	group.bulkState = true
	if group.full() {
		t.Fatal("offline batch stopped too early")
	}
	group.state.charge = 24 << 20
	if !group.full() {
		t.Fatal("offline staging bound lost")
	}
	group.state.charge = 0
	group.rawBytes = 64 << 20
	if !group.full() {
		t.Fatal("raw byte bound lost")
	}
}

func TestStateReadOrder(t *testing.T) {
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)
	for _, flags := range []fieldRunTrack{{}, {Amounts: true}, {Scripts: true}, {Amounts: true, Scripts: true}} {
		db := stateMemory(t)
		policy := flags.coinPolicy()
		initial, err := newStateBatch(db, stateHead{}, policy)
		if err != nil {
			t.Fatal(err)
		}
		for i := int64(0); i <= 100; i++ {
			if err := stateRuleApply(initial, stateRuleBlock(i)); err != nil {
				t.Fatal(i, err)
			}
		}
		head := stateCommitTest(t, db, initial)
		block := stateRuleBlock(101)
		block.verifiedRaw = []byte{0x51, 0x6a}
		many := transactionView{Index: 1, TxID: stateTestID(5001), Inputs: []inputView{{PrevTxID: stateTestID(10)}}}
		// Across a read window, then two more spends inside the same
		// window. Include an ineligible output in the transaction total.
		for i := range stateReadWindow + 3 {
			many.Outputs = append(many.Outputs, outputView{N: i, ScriptPubKey: "51"})
		}
		many.Outputs[0].ValueSats = 3
		many.Outputs[1] = outputView{N: 1, ValueSats: 1, ScriptPubKey: "6a", scriptOffset: 1}
		second := transactionView{Index: 2, TxID: stateTestID(5002), Inputs: []inputView{{PrevTxID: many.TxID}}, Outputs: []outputView{{ValueSats: 2}}}
		third := transactionView{Index: 3, TxID: stateTestID(5003), Inputs: []inputView{{PrevTxID: second.TxID}}, Outputs: []outputView{{ValueSats: 1}}}
		block.Transactions = append(block.Transactions, many, second, third)
		block.InputCount, block.OutputCount = 4, len(many.Outputs)+3
		want, _ := newStateBatch(serialStateReader{db}, head, policy)
		got, _ := newStateBatch(db, head, policy)
		if got.readQueue(t.Context(), block.OutputCount).readers < 2 || want.readQueue(t.Context(), block.OutputCount).readers > 1 {
			t.Fatal("reader selection")
		}
		if err := stateRuleApply(want, block); err != nil {
			t.Fatal(err)
		}
		if err := stateRuleApply(got, block); err != nil {
			t.Fatal(err)
		}
		if got.head.digest() != want.head.digest() || !reflect.DeepEqual(got.dirty, want.dirty) || !bytes.Equal(got.logs[101], want.logs[101]) {
			t.Fatal("out-of-order state change", flags)
		}
		if err := got.rewind(t.Context()); err != nil || got.head.digest() != head.Revision {
			t.Fatal("rewind", err)
		}
		for _, test := range []struct {
			kind    string
			tx      transactionView
			message string
		}{
			{"double spend", transactionView{Index: 4, TxID: stateTestID(5004), Inputs: second.Inputs, Outputs: third.Outputs}, "spends it twice"},
			{"duplicate live output", transactionView{Index: 4, TxID: many.TxID, Inputs: []inputView{{PrevTxID: third.TxID}}, Outputs: []outputView{{}, {N: 1}, {N: 2}}}, "overwritten"},
			{"overdraft", transactionView{Index: 4, TxID: stateTestID(5004), Inputs: []inputView{{PrevTxID: third.TxID}}, Outputs: []outputView{{ValueSats: 2}}}, "spends more"},
		} {
			if test.kind == "overdraft" && !flags.Amounts {
				continue
			}
			bad := block
			bad.Transactions = append(bad.Transactions, test.tx)
			bad.InputCount++
			bad.OutputCount += len(test.tx.Outputs)
			batch, _ := newStateBatch(db, head, policy)
			if err := stateRuleApply(batch, bad); err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatal(test.kind, err)
			}
			if _, err := batch.encode(t.Context()); err == nil {
				t.Fatal("failed block was publishable")
			}
		}
	}
}

func TestStateReadCancellationAndErrors(t *testing.T) {
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)
	db := stateMemory(t)
	b, _ := newStateBatch(db, stateHead{}, fieldRunTrack{}.coinPolicy())
	key, _ := coinKey(stateTestID(0), 0)
	ctx, cancel := context.WithCancel(t.Context())
	q := b.readQueue(ctx, 400)
	ran := 0
	for range 200 {
		if err := q.add(key, func([]byte) error { ran++; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	if err := q.flush(); !errors.Is(err, context.Canceled) || ran != 0 {
		t.Fatalf("cancellation ran %d callbacks, err %v", ran, err)
	}
	if err := db.Put([]byte(key), []byte{}, nil); err != nil {
		t.Fatal(err)
	}
	q = b.readQueue(t.Context(), 400)
	for range 200 {
		if err := q.add(key, func([]byte) error { ran++; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.flush(); !errors.Is(err, errStateData) || ran != 0 {
		t.Fatal("damaged row accepted", err)
	}
}
