package main

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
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
	q.Value = "absent"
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
