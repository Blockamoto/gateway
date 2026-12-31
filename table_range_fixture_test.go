package main

import (
	"os"
	"strings"
	"testing"
)

// Resolve the physical payload, not a loose RC11 filename. A mutation of
// an earlier chunk must leave later bytes, directory and timestamps intact.
type fixtureSection struct {
	path         string
	offset, size int
}

func fixtureBlob(t *testing.T, p tableStorePin, key string) fixtureSection {
	t.Helper()
	if file := p.segmentBlobPath(key); existingSize(file) > 0 {
		return fixtureSection{file, 0, int(existingSize(file))}
	}
	b, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	for _, part := range b.Ranges {
		d, e := p.volumeDirectory(part)
		if e != nil {
			t.Fatal(e)
		}
		if slot, ok := d.entries[key]; ok {
			path := p.rangePath(part)
			if _, e = os.Stat(path); e != nil {
				t.Fatal(e)
			}
			return fixtureSection{path, int(slot.offset) + txFrameBytes, int(slot.size)}
		}
	}
	t.Fatalf("fixture content %s was not published", key)
	return fixtureSection{}
}

func (f fixtureSection) change(t *testing.T, at int) {
	t.Helper()
	if at < 0 || at >= f.size {
		t.Fatal("outside saved section", at, f.size)
	}
	rewriteSegmentSameTime(t, f.path, f.offset+at)
}

func resultFixture(t *testing.T, a *app, id string, live bool) fixtureSection {
	t.Helper()
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = live
	b, err := pin.transactionBook()
	if err != nil {
		t.Fatal(err)
	}
	i, ok := b.resultAt(pin.runPrefix() + id)
	if !ok {
		t.Fatal("missing shared calculation", id)
	}
	ref := b.Results[i]
	chunk := fixtureBlob(t, pin, ref.Section)
	if chunk.offset == 0 || int64(chunk.size) != ref.Size {
		t.Fatal(chunk)
	}
	return chunk
}

func TestRC12ResultRemoval(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	input := createSegment(t, h, 0, 1, []string{"header"})
	input = segmentCall(t, h, input.step("advance"), 200)
	var results []tableRunSummary
	for _, name := range []string{"my first result", "another result"} {
		r := makeRunExample("fields", name, input.ToHash, 1)
		results = append(results, runCall(t, h, tableRunsRoute, requestSegmentRun(r, "", input), 200))
	}
	p := windowPin(t, a)
	p.live = false
	original, err := p.readHead(input.ID)
	if err != nil {
		t.Fatal(err)
	}
	history := fixtureBlob(t, p, original.Tail[0].Hash)
	for _, r := range results {
		part := resultFixture(t, a, r.ID, false)
		if part.path != history.path {
			t.Fatal("result outside its block range", part)
		}
	}
	svc := newTableSegments(a)
	req := retentionRequest{Action: "review", Results: []string{results[0].ID}}
	review, err := svc.retention(t.Context(), req)
	if err != nil || len(review.Blockers) > 0 {
		t.Fatal(review, err)
	}
	req.Action, req.Previous = "remove", review.Revision
	if _, err = svc.retention(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(history.path); !os.IsNotExist(err) {
		t.Fatal("previous generation still active", err)
	}
	again := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	runCall(t, again, results[0].route(), "", 404)
	current := segmentCall(t, again, input.step("resume"), 200)
	if current.State != "ready" || current.Revision != input.Revision {
		t.Fatal(current)
	}
	if row := runCall(t, again, results[1].route(), "", 200); row.State != "ready" || row.Values == nil {
		t.Fatal("sibling lost", row)
	}
}

func keyFixture(t *testing.T, p tableStorePin, key string) fixtureSection {
	t.Helper()
	b, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	i, ok := b.resultAt(key)
	if !ok {
		t.Fatal("missing lookup section", key)
	}
	return fixtureBlob(t, p, b.Results[i].Section)
}
func keyExists(t *testing.T, p tableStorePin, key string) bool {
	t.Helper()
	b, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	_, ok := b.resultAt(key)
	return ok
}
func keyNames(t *testing.T, p tableStorePin, m secondaryManifest) []string {
	t.Helper()
	b, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	var names []string
	for _, r := range b.Results {
		if strings.HasPrefix(r.Key, m.shardKey("")) || strings.HasPrefix(r.Key, m.pageKey("")) {
			names = append(names, r.Key+"/"+r.Section)
		}
	}
	return names
}

// Exhaust space only for the optional update, immediately after the
// primary range has written its new section.
func failLookupSpace(s *tableSegments, p tableStorePin) func(*testing.T) {
	calls := 0
	s.space = func(path string) (uint64, error) {
		if path == p.rangesRoot() {
			calls++
			if calls > 1 {
				return 0, nil
			}
		}
		return 1 << 33, nil
	}
	return func(t *testing.T) {
		s.space = nil
		if calls < 2 {
			t.Fatal("expected a blocked secondary write", calls)
		}
	}
}

func TestRC12SearchSharing(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	in := createSegment(t, h, 0, 1, []string{"header", "transactions", "outputs", "value_sats"})
	in = segmentCall(t, h, in.step("advance"), 200)
	ex := makeRunExample("fields", "range and lookup", in.ToHash, 1)
	// The calculation sample uses a nested object. Expose its exact
	// integer using the query engine's supported scalar encoding.
	ex.values = strings.Replace(ex.values, "$bigint", "$integer", 1)
	row := runCall(t, h, tableRunsRoute, requestSegmentRun(ex, "", in), 200)
	src := secondarySource{"segments", in.ID, in.Revision}
	result := secondarySource{"calculation", row.ID, row.Revision}
	queries := []secondaryRequest{
		{Action: "filter", Source: src, Table: "outputs", Field: "value_sats"},
		{Action: "filter", Source: src, Table: "transactions", Field: "txid"},
		{Action: "filter", Source: result, Table: "rows", Field: "text"},
		{Action: "filter", Source: result, Table: "rows", Field: "amount"},
	}
	var tags []string
	for _, q := range queries {
		i := secondaryBuildTest(t, h, q, "")
		if i.State != "ready" || i.Keys == 0 {
			t.Fatal("empty search", i)
		}
		tags = append(tags, i.ETag)
	}
	p := windowPin(t, a)
	p.live = false
	head, e := p.readHead(in.ID)
	if e != nil {
		t.Fatal(e)
	}
	history := fixtureBlob(t, p, head.Tail[0].Hash)
	if history.offset == 0 || resultFixture(t, a, row.ID, false).path != history.path {
		t.Fatal("primary and result in different files", history)
	}
	if _, e = os.Lstat(p.secondaryDir()); !os.IsNotExist(e) {
		t.Fatal("unexpected separate search store", e)
	}
	for _, q := range queries {
		m := secondaryManifest{Source: q.Source, Table: q.Table, Field: q.Field}
		f, err := loadSecondaryIndex(p, q.Source, m.id())
		if err != nil || f.broken || len(f.manifest.Pieces) != 1 {
			t.Fatal(f, err)
		}
		section := keyFixture(t, p, m.shardKey(f.manifest.Pieces[0].Shard.Digest))
		if section.path != history.path || keyFixture(t, p, m.indexKey()).path != history.path {
			t.Fatal("lookup outside shared range", q)
		}
	}
	r := queries[2]
	r.Action = "remove"
	r.Previous = tags[3]
	secondaryCall(t, h, r, 409, nil)
	r.Previous = tags[2]
	secondaryCall(t, h, r, 200, nil)
	if _, e = os.Stat(history.path); !os.IsNotExist(e) {
		t.Fatal("previous generation still active", e)
	}
	again := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	if r := segmentCall(t, again, in.step("resume"), 200); r.State != "ready" || r.Revision != in.Revision {
		t.Fatal(r)
	}
	for j, q := range queries {
		var page secondaryPage
		secondaryCall(t, again, q, 200, &page)
		if len(page.Rows) == 0 || (page.Mode == "index") != (j != 2) {
			t.Fatal(q, page)
		}
	}
	if got := runCall(t, again, row.route(), "", 200); got.Revision != row.Revision || got.State != "ready" {
		t.Fatal(got)
	}
}
