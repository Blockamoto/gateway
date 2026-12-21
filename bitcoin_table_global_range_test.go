package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Count payload opens after the complete source has passed its normal seals,
// revision, selected-chain and content checks. Inspecting the directory to
// locate a block is fine. Decoding unrelated transaction columns is not.
func TestGlobalSegmentSelectionOpensOnlyIntersectingChunks(t *testing.T) {
	a := segmentFindFixture(t)
	service, h := tablePeerRoutes(a)
	saved := createSegment(t, h, 0, 2, []string{"header", "transactions", "outputs", "value_sats"})
	for range 3 {
		saved = segmentCall(t, h, segmentLimit(saved, 1), 200)
	}
	if saved.State != "ready" || saved.Segments != 3 {
		t.Fatal(saved)
	}
	src := secondarySource{Kind: "segments", ID: saved.ID, Revision: saved.Revision}
	checkSecondaryBitcoin(t, service, src, func(data secondaryData) {
		var opened []int
		for i := range data.Parts {
			batch := data.Parts[i].batch
			data.Parts[i].batch = func(ctx context.Context) (func(context.Context, string, string) (secondaryRows, error), error) {
				opened = append(opened, i)
				return batch(ctx)
			}
		}
		pin, err := a.pinTableStoreLocked()
		if err != nil {
			t.Fatal(err)
		}
		b := globalNative(src, "outputs", "value_sats", "position:height")
		one, two := int64(1), int64(2)
		headers, release, err := a.globalHeadersLocked(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		for _, order := range []string{"asc", "desc"} {
			// The header vector already locates every block. A body-only
			// column should be read for the one visible block, in either order.
			opened = nil
			q := globalRequest{Group: "blocks", Fields: []string{"blocks.height", "blocks.transaction_count"}, Limit: 1, Offset: 1, Order: order}
			if order == "desc" {
				q.Offset = headers.To - 1
			}
			out := globalPage{FieldCoverage: map[string][]bitcoinSpan{}}
			plan := newGlobalPlan(t.Context(), q, &out, pin)
			if err := plan.include(globalNative(secondarySource{}, "blocks", "height"), headers, nil); err != nil {
				t.Fatal(err)
			}
			if err := plan.include(globalNative(src, "blocks", "transaction_count"), data, nil); err != nil {
				t.Fatal(err)
			}
			if err := plan.run(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(opened, []int{1}) || out.Total != headers.To+1 || len(out.Rows) != 1 || out.Rows[0].Position["height"] != int64(1) || out.Rows[0].Values["blocks.transaction_count"] == nil {
				t.Errorf("%s header page decoded chunks %v for block 1, got %d matches", order, opened, out.Total)
			}
			for _, tc := range []struct {
				name     string
				from, to *int64
				where    []globalCondition
				want     []int
				count    int64
			}{
				{"middle", &one, &one, nil, []int{1}, 1},
				{"last", &two, nil, nil, []int{2}, 1},
				{"position", nil, nil, []globalCondition{globalExact("position:height", "integer", "1")}, []int{1}, 1},
				{"outside", nil, nil, []globalCondition{globalExact("position:height", "integer", "9007199254740993")}, nil, 0},
				{"typed", nil, nil, []globalCondition{globalExact("position:height", "text", "1")}, nil, 0},
				{"mixed", nil, nil, []globalCondition{globalExact("outputs.value_sats", "integer", "5000000000"), globalExact("position:height", "integer", "2")}, []int{2}, 1},
			} {
				opened = nil
				q := globalRequest{Group: "outputs", Fields: []string{"outputs.value_sats"}, Limit: 3, From: tc.from, To: tc.to, Order: order, Where: tc.where}
				out := globalPage{FieldCoverage: map[string][]bitcoinSpan{}}
				plan := newGlobalPlan(context.Background(), q, &out, pin)
				if err := plan.include(b, data, nil); err != nil {
					t.Fatal(err)
				}
				if err := plan.run(); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(opened, tc.want) || out.Total != tc.count || int64(len(out.Rows)) != tc.count {
					t.Errorf("%s %s opened %v for %d matches, want %v for %d", order, tc.name, opened, out.Total, tc.want, tc.count)
				}
				if tc.from == nil && !slices.Equal(out.Coverage, []bitcoinSpan{{0, 2}}) {
					t.Errorf("predicate changed coverage: %+v", out.Coverage)
				}
			}
		}
	})
}

func TestGlobalCancelWhileWaitingForSnapshot(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	service := newTableSegments(a)
	for name, lock := range map[string]*sync.RWMutex{"headers": &a.headerChainMu, "folder": &gatewayIndexFolderMu} {
		t.Run(name, func(t *testing.T) {
			lock.Lock()
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() {
				_, err := service.readGlobal(ctx, globalRequest{Group: "blocks", Limit: 1})
				done <- err
			}()
			deadline := time.Now().Add(3 * time.Second)
			for len(service.slot) == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			cancel()
			select {
			case err := <-done:
				lock.Unlock()
				if !errors.Is(err, context.Canceled) || len(service.slot) != 0 || len(tableRunSlot) != 0 {
					t.Fatal("did not release the canceled query", err)
				}
			case <-time.After(time.Second):
				lock.Unlock()
				<-done
				t.Error("canceled query held the service slots behind a writer")
			}
		})
	}
}

func TestGlobalDirectSearchLargeWitness(t *testing.T) {
	// A witness can contain a script far larger than the secondary key cap.
	// A direct search should still find a small match in the same column.
	large := strings.Repeat("a", (1<<19)+1)
	vals := []string{large, "ab"}
	d := secondaryData{Fields: map[string][]string{"witnesses": {"data"}}, Parts: []secondaryPart{{Open: func(context.Context, string, string) (secondaryRows, error) {
		return secondaryRows{Count: 2, At: func(i uint32) (any, error) { return vals[i], nil }, Locate: func(i uint32) (bitcoinRow, error) {
			return bitcoinRow{"height": 0, "block_hash": genesisHashDisplay, "tx_index": 0, "txid": findFunding, "input_index": 0, "item_index": i}, nil
		}}, nil
	}}}}
	key := "witnesses.data"
	for _, tc := range []struct {
		where globalCondition
		want  uint32
	}{
		{globalExact(key, "text", "ab"), 1},
		{globalCondition{Key: key, Lower: &secondaryValue{"text", "aa"}, Upper: &secondaryValue{"text", "aaz"}}, 0},
	} {
		q := globalRequest{Group: "witnesses", Limit: 1, Fields: []string{key}, Where: []globalCondition{tc.where}}
		p := globalPage{FieldCoverage: map[string][]bitcoinSpan{}}
		plan := newGlobalPlan(context.Background(), q, &p, tableStorePin{})
		if err := plan.include(globalNative(secondarySource{}, "witnesses", "data"), d, nil); err != nil {
			t.Fatal(err)
		}
		if err := plan.run(); err != nil {
			t.Error(err)
			continue
		}
		if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].Position["item_index"] != tc.want || p.Rows[0].Values[key] != vals[tc.want] {
			t.Errorf("unexpected saved witness, wanted item %d, got %d matches", tc.want, p.Total)
		}
	}
}

func TestGlobalDirectTextAndLookupOrderAgree(t *testing.T) {
	values := []string{"", "a", "ab", "a\u0000", "é", "\ud7ff", "\ue000", "\uffff", "\U00010000", "\U00010001", "\U00020000", "\U0010ffff"}
	q := globalRequest{Where: []globalCondition{{Key: "sample", Upper: &secondaryValue{"text", ""}}}}
	plan := newGlobalPlan(t.Context(), q, &globalPage{}, tableStorePin{})
	if ok, err := plan.matches(0, ""); err != nil || !ok {
		t.Error("empty string excluded by inclusive upper bound", err)
	}
	for _, a := range values {
		for _, b := range values {
			first, err := (secondaryValue{"text", a}).encode()
			if err != nil {
				t.Fatal(err)
			}
			second, err := (secondaryValue{"text", b}).encode()
			if err != nil {
				t.Fatal(err)
			}
			if compareGlobalText(a, b) != cmp.Compare(first, second) {
				t.Fatalf("different ordering for %q and %q", a, b)
			}
		}
	}
}

func TestGlobalBrowserValue(t *testing.T) {
	for _, raw := range []any{int64(-(1 << 53)), uint64(1 << 53), uint64(1<<64 - 1), json.Number("-18446744073709551617")} {
		original, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		tag, _ := globalBrowserValue(raw).(map[string]any)
		if tag["$integer"] != string(original) {
			t.Errorf("wanted exact %s, got %v", original, tag)
		}
	}
	for _, raw := range []any{int64(-(1 << 53) + 1), uint64(1<<53 - 1), json.Number("9007199254740991"), json.Number("1.5"), json.Number("1e5"), "9007199254740993", false, nil} {
		if globalBrowserValue(raw) != raw {
			t.Errorf("changed scalar %v", raw)
		}
	}
}

// A very long verified directory should still require only a handful of
// metadata probes for a sparse join, with no intermediate payload reads.
func TestGlobalPagedSegmentJoin(t *testing.T) {
	const parts = 1 << 19
	const first = 37
	const last = first + parts*2 - 1
	selected := []int64{first + 1, first + 2*tableSegmentPageSize, first + parts + 47, last - 2}
	for _, order := range []string{"asc", "desc"} {
		reads := 0
		var opened []int
		location := func(h int64) bitcoinRow {
			return bitcoinRow{"height": h, "block_hash": genesisHashDisplay, "tx_index": 0, "txid": findFunding, "output_index": 0, "token_index": 0}
		}
		dir := &secondarySequence{count: parts, at: func(i int) (secondaryPart, error) {
			reads++
			if reads > 100 {
				return secondaryPart{}, errors.New("linear walk of a large directory")
			}
			start := int64(first + 2*i)
			return secondaryPart{blocks: bitcoinSpan{start, start + 1}, Open: func(context.Context, string, string) (secondaryRows, error) {
				opened = append(opened, i)
				// Only input scripts had been saved by this one chunk.
				if start == selected[1] {
					return secondaryRows{}, nil
				}
				return secondaryRows{Count: 2, At: func(j uint32) (any, error) { return (start + int64(j)) % 256, nil }, Locate: func(j uint32) (bitcoinRow, error) { return location(start + int64(j)), nil }}, nil
			}}, nil
		}}
		native := secondaryData{Fields: map[string][]string{"operations": {"opcode"}}, From: first, To: last, sequence: dir}
		calculated := secondaryData{From: first, To: last, Fields: map[string][]string{"script": {"Keep"}}, Parts: []secondaryPart{{Open: func(context.Context, string, string) (secondaryRows, error) {
			return secondaryRows{Count: uint32(len(selected)), At: func(uint32) (any, error) { return true, nil }, Locate: func(j uint32) (bitcoinRow, error) { return location(selected[j]), nil }}, nil
		}}}}
		key := "custom:script:keep"
		q := globalRequest{Group: "script", Limit: 10, Fields: []string{"script.opcode"}, Order: order, Where: []globalCondition{globalExact(key, "boolean", "true")}}
		out := globalPage{FieldCoverage: map[string][]bitcoinSpan{}}
		plan := newGlobalPlan(t.Context(), q, &out, tableStorePin{})
		if err := plan.include(globalNative(secondarySource{Kind: "segments"}, "script", "opcode"), native, nil); err != nil {
			t.Fatal(err)
		}
		if err := plan.include(globalBinding{Table: "script", Columns: []globalColumn{{key, "Keep"}}}, calculated, nil); err != nil {
			t.Fatal(err)
		}
		if err := plan.run(); err != nil {
			t.Fatal(err)
		}
		if len(opened) != len(selected) || len(out.Rows) != len(selected) {
			t.Fatalf("%s opened %v for %d matches", order, opened, out.Total)
		}
		for i, row := range out.Rows {
			j := i
			if order == "desc" {
				j = len(selected) - i - 1
			}
			h := selected[j]
			value, found := row.Values["script.opcode"]
			if opened[i] != int((h-first)/2) || row.Position["height"] != h || found != (j != 1) || found && value != h%256 {
				t.Fatal(order, h, opened, row)
			}
		}
		t.Logf("%s inspected %d directory entries in %d chunks, opened %d", order, reads, parts, len(opened))
	}
}
