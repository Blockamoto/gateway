package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Six sparse heights across three packs. Each contains 1,025 searchable
// scalar rows (three pages) and one full transaction. These deliberately
// synthetic results exercise storage and lookup, not chain verification.
func TestBLookupSparsePacks(t *testing.T) {
	ctx := context.Background()
	a, e, s, blocks := bLookupFixture(t)
	payload, err := a.evaluateBTrack(ctx, e, blocks[1])
	if err != nil {
		t.Fatal(err)
	}
	var r bTrackResult
	if err = json.Unmarshal(payload, &r); err != nil {
		t.Fatal(err)
	}
	tip := blocks[1].Hash
	const count = 2*bLookupPageSize + 1
	for h := int64(1); h <= 94; h++ {
		if h > 1 {
			tip = appendGraphTestHeader(t, a, tip, byte(h))
		}
		switch h {
		case 1, 30, 33, 62, 65, 94:
		default:
			continue
		}
		r.Height, r.Hash = h, tip
		r.Rows = r.Rows[:3]
		for _, row := range r.Rows {
			row.Fields["height"] = json.RawMessage(strconv.FormatInt(h, 10))
			row.Fields["from_height"] = row.Fields["height"]
			row.Fields["block_hash"] = json.RawMessage(strconv.Quote(tip))
		}
		if string(r.Rows[2].Fields["bottle"]) != `"ids"` {
			t.Fatal("missing fixture ID")
		}
		for i := 1; i < count; i++ {
			r.Rows = append(r.Rows, r.Rows[2])
		}
		body, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Publish(ctx, h, tip, body, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
	}
	q := bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "ids", Value: "absent", From: 0, To: 95, Limit: 1}
	run := func(label string, built, total int) {
		t.Helper()
		start := time.Now()
		v, err := a.lookupBTrack(ctx, q)
		t.Logf("%s: %s, %d builds", label, time.Since(start), v.Built)
		if err != nil || v.Built != built || v.Total != total || v.Covered != 6 || v.Missing != 90 || v.FirstMissing == nil || *v.FirstMissing != 0 {
			t.Fatal(label, err, v)
		}
	}
	run("cold miss", 3, 0)
	run("warm miss", 0, 0)
	q.Value = r.Transactions[0].ID
	q.Offset = 6*count - 1
	run("warm paged hit", 0, 6*count)
	// Compare exactly the same single-row page with and without its pin.
	// Both read all coverage metadata and materialize the selected source.
	fresh, err := a.lookupBTrack(ctx, q)
	if err != nil || fresh.digestPages != 18 || len(fresh.Matches) != 1 {
		t.Fatal(err, fresh)
	}
	q.Snapshot = fresh.Snapshot
	paged, err := a.lookupBTrack(ctx, q)
	if err != nil || paged.digestPages != 0 || paged.Total != fresh.Total || paged.Snapshot != fresh.Snapshot || len(paged.Matches) != 1 || paged.Matches[0].Row != fresh.Matches[0].Row {
		t.Fatal(err, paged)
	}
	t.Logf("exact digest pages read: fresh=%d pinned=%d", fresh.digestPages, paged.digestPages)
	q.Offset = 0
	paged, err = a.lookupBTrack(ctx, q)
	if err != nil || paged.digestPages != 0 || len(paged.Matches) != 1 || paged.Matches[0].Height != 1 {
		t.Fatal(err, paged)
	}
	// Damage a non-returned pack in place. Its data page must be checked
	// and rebuilt, even though it still has the original directory.
	path := lookupIndexPath(s, q, 32)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	changed := time.Now().Add(-time.Hour)
	if err = os.Chtimes(path, changed, changed); err != nil {
		t.Fatal(err)
	}
	repaired, err := a.lookupBTrack(ctx, q)
	if err != nil || repaired.Built != 1 || repaired.Total != fresh.Total || repaired.digestPages != 7 {
		t.Fatal(err, repaired)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if v, err := a.lookupBTrack(canceled, q); !errors.Is(err, context.Canceled) || v.Total != 0 {
		t.Fatal("canceled cached page", v, err)
	}
	fields, err := bTXIOSources(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, built := range []int{3, 0} {
		start := time.Now()
		v, err := a.lookupBTXIO(ctx, e, fields, bTXIOQuery{From: 0, To: 95, Outpoint: indexDigest("unseen") + ":0"})
		t.Logf("TXIO miss: %s, %d builds", time.Since(start), v.Built)
		if err != nil || v.Built != built || v.State != "unknown" || v.Covered != 6 || v.Missing != 90 {
			t.Fatal(err, v)
		}
	}
	// A pinned page still has to authenticate its returned source rows.
	idx, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.writeSlot(ctx, 0, idx.Slots[1].Offset, []byte("!"), false); err != nil {
		t.Fatal(err)
	}
	if v, err := a.lookupBTrack(ctx, q); err == nil || v.Total != 0 {
		t.Fatal("accepted damaged materialized result", v, err)
	}
	q.Offset = 6*count - 1
	if err = os.Truncate(s.groupPath(32, ".pack"), 0); err != nil {
		t.Fatal(err)
	}
	if v, err := a.lookupBTrack(ctx, q); err == nil || v.Covered != 0 {
		t.Error("warm miss claimed coverage for truncated pack", v, err)
	}
}

func TestBLookupAlternatingWindows(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	for i := int64(0); i <= 1; i++ {
		publishBLookupTest(t, a, e, s, blocks[i], nil)
	}
	for i, h := range []int64{0, 1, 0, 1} {
		q := bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "amounts", Value: "5000000000", From: h, To: h}
		got, err := a.lookupBTrack(context.Background(), q)
		if err != nil || got.Total != 1 || len(got.Matches) != 1 || got.Matches[0].Height != h || i >= 2 && got.Built != 0 {
			t.Fatal("alternating window", h, got, err)
		}
	}
}

// Interleave readers and writers across the eviction boundary. Counts must
// never be returned for the key that previously occupied a recycled slot.
func TestBLookupMemoBounded(t *testing.T) {
	var m bLookupMemo
	var workers sync.WaitGroup
	for n := 0; n < 4; n++ {
		workers.Add(1)
		go func(start int) {
			defer workers.Done()
			for i := start; i < bLookupMemoLimit+1000; i += 4 {
				var k [32]byte
				binary.LittleEndian.PutUint64(k[:8], uint64(i))
				var counts bLookupCounts
				counts.Present = true
				counts.Rows[31] = i + 1
				m.put(k, counts)
				if got, ok := m.get(k); ok && (!got.Present || got.Rows[31] != i+1) {
					t.Errorf("wrong memo key %d", i)
					return
				}
			}
		}(n)
	}
	workers.Wait()
	if len(m.index) != bLookupMemoLimit || len(m.ring) != bLookupMemoLimit || m.next != 1000 {
		t.Fatal(len(m.index), len(m.ring), m.next)
	}
	for key, i := range m.index {
		if m.ring[i].key != key {
			t.Fatal("stale memo index")
		}
	}
}
