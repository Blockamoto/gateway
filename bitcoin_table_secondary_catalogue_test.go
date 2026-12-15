package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func sequenceTestData(t testing.TB, n int) (tableStorePin, secondaryManifest, secondaryData, *int) {
	t.Helper()
	a, _, _ := tableHashFixture(t)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	src := secondarySource{Kind: "segments", ID: secondaryHash("test-source"), Revision: secondaryHash("snapshot", strconv.Itoa(n))}
	m := secondaryManifest{Source: src, Table: "header", Field: "height"}
	opens := 0
	seq := &secondarySequence{count: n, pages: make([]string, n/tableSegmentPageSize)}
	for i := range seq.pages {
		seq.pages[i] = secondaryHash("primary", strconv.Itoa(i))
	}
	seq.at = func(i int) (secondaryPart, error) {
		return secondaryPart{Revision: secondaryHash("part", strconv.Itoa(i)), Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
			opens++
			if table != m.Table || field != m.Field {
				return secondaryRows{}, errSecondaryShard
			}
			return secondaryRows{Count: 2, At: func(row uint32) (any, error) {
				if row == 0 {
					return i, nil
				}
				return nil, nil
			}, Locate: func(row uint32) (bitcoinRow, error) {
				return bitcoinRow{"height": int64(i)}, nil
			}}, ctx.Err()
		}}, nil
	}
	return pin, m, secondaryData{From: 0, To: int64(n - 1), Fields: map[string][]string{m.Table: {m.Field}}, sequence: seq}, &opens
}

func readSequenceTest(t testing.TB, pin tableStorePin, m secondaryManifest) secondaryFile {
	t.Helper()
	f, err := loadSecondaryIndex(pin, m.Source, m.id())
	if err != nil || f.broken || !recipeStoreHashValid(f.tag) {
		t.Fatal("reload failed", f.tag, err)
	}
	return f
}

func TestSecondarySequenceRestartAndInterruptedCommit(t *testing.T) {
	const n = tableSegmentPageSize + 1
	pin, m, d, opens := sequenceTestData(t, n)
	ctx := context.Background()
	var prior secondaryFile
	for i := secondaryBuildBatch; i < tableSegmentPageSize; i += secondaryBuildBatch {
		if err := m.build(ctx, pin, d, prior, false); err != nil {
			t.Fatal(err)
		}
		prior = readSequenceTest(t, pin, m)
		if report := prior.info(m.Source, d); report.State != "updating" || report.Parts != i ||
			report.Rows != int64(i)*2 || report.Keys != int64(i) || *opens != i {
			t.Fatal(report, *opens)
		}
	}
	names := func() []string {
		entries, err := os.ReadDir(m.shardDir(pin))
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	before := names()
	for _, diskFull := range []bool{false, true} {
		// Fail after publishing the page but before replacing the manifest.
		trial, cancel := context.WithCancel(ctx)
		wrong := pin
		writes := 0
		wrong.space = func(string) (uint64, error) {
			writes++
			if writes == 2 {
				if diskFull {
					return 0, nil
				}
				cancel()
			}
			return 1 << 30, nil
		}
		err := m.build(trial, wrong, d, prior, false)
		cancel()
		if writes != 2 || diskFull && !tableStorageFull(err) || !diskFull && !errors.Is(err, context.Canceled) ||
			readSequenceTest(t, pin, m).tag != prior.tag || !slices.Equal(before, names()) {
			t.Fatal("interrupted page replaced old head or leaked new objects", writes, len(names()), err)
		}
	}
	if err := m.build(ctx, pin, d, prior, false); err != nil {
		t.Fatal(err)
	}
	prior = readSequenceTest(t, pin, m)
	if prior.manifest.Directory.pages() != 1 || len(prior.manifest.Pieces) != 0 || !prior.manifest.Paused {
		t.Fatal("unsealed directory")
	}
	beforeTail := *opens
	if err := m.build(ctx, pin, d, prior, false); err != nil {
		t.Fatal(err)
	}
	current := readSequenceTest(t, pin, m)
	now := current.manifest
	if report := current.info(m.Source, d); report.State != "ready" || report.Parts != n || report.Rows != 2*n ||
		report.Keys != n || *opens != beforeTail+1 || !slices.Equal(report.Types, []string{"integer"}) {
		t.Fatal(report)
	}
	key, err := (secondaryValue{"integer", "255"}).encode()
	if err != nil {
		t.Fatal(err)
	}
	if skip, missing, err := now.skip(ctx, pin, d, 0, secondarySeek{Lower: key}); err != nil || skip != 0 || missing != 0 {
		t.Fatal(skip, missing, err)
	}
	if skip, missing, err := now.skip(ctx, pin, d, 0, secondarySeek{Lower: key, LowerOpen: true}); err != nil || skip != tableSegmentPageSize || missing != tableSegmentPageSize {
		t.Fatal(skip, missing, err)
	}
	for _, i := range []int{0, 255, 256} {
		p, err := now.piece(ctx, pin, i)
		if err != nil || p.Revision != secondaryHash("part", strconv.Itoa(i)) || p.outside(secondarySeek{Lower: key}) != (i < 255) {
			t.Fatal(i, p, err)
		}
	}
	for _, descending := range []bool{false, true} {
		q := secondaryRequest{Action: "filter", Table: m.Table, Field: m.Field, Source: m.Source, Lower: &secondaryValue{"integer", "255"}, Limit: 1, Reverse: descending}
		for i := 0; i < 2; i++ {
			scan, err := q.filter(ctx, pin, d, nil)
			if err != nil {
				t.Fatal(err)
			}
			indexed, err := q.filter(ctx, pin, d, &now)
			if err != nil || indexed.Mode != "index" || indexed.Total != 2 || indexed.Missing != n || len(indexed.Rows) != 1 {
				t.Fatal(indexed, err)
			}
			indexed.Mode = "scan"
			if !reflect.DeepEqual(indexed, scan) {
				t.Fatal("different scan and index", indexed, scan)
			}
			q.Cursor = indexed.Next
			if (q.Cursor == "") != (i == 1) {
				t.Fatal(q.Cursor)
			}
		}
	}
	old := d.sequence.pages[0]
	d.sequence.pages[0] = secondaryHash("changed")
	if current.info(m.Source, d).State != "damaged" {
		t.Fatal("wrong primary prefix accepted")
	}
	if _, _, err = now.skip(ctx, pin, d, 0, secondarySeek{Lower: key, LowerOpen: true}); err == nil {
		t.Fatal("skipped a replaced page")
	}
	d.sequence.pages[0] = old
	path := now.cataloguePath(pin, now.Directory.Pages[0].Digest)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rewriteSegmentSameTime(t, path, 30)
	if _, err = readSequenceTest(t, pin, m).manifest.piece(ctx, pin, 0); err == nil {
		t.Fatal("read damaged directory page")
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	// Removing one bounded index must not walk through unrelated files.
	extra := filepath.Join(now.shardDir(pin), "unowned")
	if err = os.WriteFile(extra, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = readSequenceTest(t, pin, m).manifest.drop(ctx, pin); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"unowned"}) {
		t.Fatal(got)
	}
}

func syntheticSequencePiece(i int) secondaryPiece {
	return secondaryPiece{Revision: secondaryHash("part", strconv.Itoa(i)), Rows: 2, Types: []string{"integer"},
		Shard: secondaryShard{Digest: secondaryHash("shard", strconv.Itoa(i)), Count: 1, Bytes: 88}}
}

func TestSecondarySequenceAllUnknownPage(t *testing.T) {
	const n = tableSegmentPageSize
	pin, m, d, _ := sequenceTestData(t, n)
	m.Version = 2
	m.Directory = &secondaryCatalogue{}
	for i := 0; i < n; i++ {
		p := syntheticSequencePiece(i)
		p.Shard.Count = 0
		p.Types = nil
		m.Pieces = append(m.Pieces, p)
	}
	ctx := context.Background()
	if err := m.sealPages(ctx, pin, d, &secondaryPending{}); err != nil {
		t.Fatal(err)
	}
	if err := m.save(ctx, pin); err != nil {
		t.Fatal(err)
	}
	after := readSequenceTest(t, pin, m).manifest
	q := secondaryRequest{Action: "filter", Table: m.Table, Field: m.Field, Source: m.Source}
	page, err := q.filter(ctx, pin, d, &after)
	if err != nil || page.Missing != 2*n || page.Total != 0 || len(page.Rows) != 0 || page.Mode != "index" {
		t.Fatal("unknown values treated as searchable", page, err)
	}
}

func TestSecondarySequenceRepairAfterRestart(t *testing.T) {
	const n = secondaryBuildBatch + 3
	pin, m, d, _ := sequenceTestData(t, n)
	ctx := context.Background()
	var original secondaryFile
	for i := 0; i < 2; i++ {
		if err := m.build(ctx, pin, d, original, false); err != nil {
			t.Fatal(err)
		}
		original = readSequenceTest(t, pin, m)
	}
	if err := m.build(ctx, pin, d, original, true); err != nil {
		t.Fatal(err)
	}
	reload := readSequenceTest(t, pin, m)
	if !reload.manifest.Paused || reload.manifest.Directory.RepairBase == "" || reload.manifest.pieceCount() != secondaryBuildBatch {
		t.Fatal("repair lost its backup directory")
	}
	trial, cancel := context.WithCancel(ctx)
	defer cancel()
	broken := pin
	broken.space = func(string) (uint64, error) { cancel(); return 1 << 30, nil }
	if err := m.build(trial, broken, d, reload, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	retried := readSequenceTest(t, pin, m)
	if retried.tag != reload.tag {
		t.Fatal("cancelled repair advanced the saved head")
	}
	for _, piece := range original.manifest.Pieces {
		if _, err := os.Stat(secondaryShardPath(m.shardDir(pin), piece.Shard.Digest)); err != nil {
			t.Fatal("cancelled repair unlinked a retained shard", err)
		}
	}
	if err := m.build(ctx, pin, d, retried, false); err != nil {
		t.Fatal(err)
	}
	completed := readSequenceTest(t, pin, m)
	if completed.tag != original.tag {
		t.Fatal("repaired manifest is not reproducible")
	}
	if _, err := os.Stat(m.cataloguePath(pin, reload.manifest.Directory.RepairBase)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("backup left behind", err)
	}
	if err := m.build(ctx, pin, d, completed, true); err != nil {
		t.Fatal(err)
	}
	if err := readSequenceTest(t, pin, m).manifest.drop(ctx, pin); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.shardDir(pin)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("removing a paused repair left owned files behind", err)
	}
}

func TestSecondarySequencePromotesLegacyManifest(t *testing.T) {
	const old = 2 * tableSegmentPageSize
	pin, m, d, opens := sequenceTestData(t, old+1)
	ctx := context.Background()
	legacy := m
	legacy.Source.Revision = secondaryHash("previous")
	legacy.Version = 1
	for i := 0; i < old; i++ {
		legacy.Pieces = append(legacy.Pieces, syntheticSequencePiece(i))
	}
	if err := legacy.save(ctx, pin); err != nil {
		t.Fatal(err)
	}
	prior := readSequenceTest(t, pin, m)
	if prior.info(m.Source, d).State != "stale" {
		t.Fatal("expected older version")
	}
	if err := maintainSecondaryIndexes(ctx, pin, m.Source, d); err != nil {
		t.Fatal(err)
	}
	f := readSequenceTest(t, pin, m)
	if r := f.info(m.Source, d); r.State != "ready" || r.Parts != old+1 || f.manifest.Version != 2 || *opens != 1 {
		t.Fatal(r, *opens)
	}
	for _, i := range []int{0, 255, 256, 511} {
		p, err := f.manifest.piece(ctx, pin, i)
		if err != nil || !reflect.DeepEqual(p, legacy.Pieces[i]) {
			t.Fatal(i, p, err)
		}
	}
	// Migrated pages have no bounds and must never be silently skipped.
	if skip, _, err := f.manifest.skip(ctx, pin, d, 0, secondarySeek{Lower: "3"}); err != nil || skip != 0 {
		t.Fatal(skip, err)
	}
	*opens = 0
	d.sequence.count++
	m.Source.Revision = secondaryHash("next")
	if err := maintainSecondaryIndexes(ctx, pin, m.Source, d); err != nil {
		t.Fatal(err)
	}
	if got := readSequenceTest(t, pin, m).info(m.Source, d); got.State != "ready" || got.Parts != old+2 || *opens != 1 {
		t.Fatal(got, *opens)
	}
}

// Exercise the highest supported ordinal without writing a million shards
// on a routine smoke-test run. The opt-in benchmark below writes all 4,096
// immutable directory pages and checks their contents after a restart.
func TestSecondarySequenceMaximumOrdinal(t *testing.T) {
	const n = tableSegmentPageSize * tableSegmentMaxPages
	pin, m, d, _ := sequenceTestData(t, n)
	c := &secondaryCatalogue{Keys: n - tableSegmentPageSize, Rows: 2 * (n - tableSegmentPageSize), Bytes: 88 * (n - tableSegmentPageSize), Types: []string{"integer"}}
	for g := 0; g < tableSegmentMaxPages/secondaryGroupSize-1; g++ {
		c.Groups = append(c.Groups, secondaryHash("group", strconv.Itoa(g)))
	}
	for i := c.pages(); i < tableSegmentMaxPages-1; i++ {
		c.Pages = append(c.Pages, secondaryCataloguePage{Digest: secondaryHash("page", strconv.Itoa(i)), Primary: d.sequence.pages[i], Missing: tableSegmentPageSize})
	}
	m.Version, m.Directory = 2, c
	for i := n - tableSegmentPageSize; i < n; i++ {
		m.Pieces = append(m.Pieces, syntheticSequencePiece(i))
	}
	ctx := context.Background()
	if err := m.sealPages(ctx, pin, d, &secondaryPending{}); err != nil {
		t.Fatal(err)
	}
	if err := m.save(ctx, pin); err != nil {
		t.Fatal(err)
	}
	f := readSequenceTest(t, pin, m)
	if r := f.info(m.Source, d); r.State != "ready" || r.Rows != 2*n || r.Parts != n || r.Keys != n || r.Bytes != 88*n {
		t.Fatal(r)
	}
	last, err := f.manifest.piece(ctx, pin, n-1)
	if err != nil || !reflect.DeepEqual(last, syntheticSequencePiece(n-1)) {
		t.Fatal(last, err)
	}
	if _, err := f.manifest.piece(ctx, pin, n); err == nil {
		t.Fatal("accepted outside the last part")
	}
	if _, err := f.manifest.piece(ctx, pin, 0); err == nil {
		t.Fatal("missing group passed")
	}
	if raw, _ := json.Marshal(f.manifest); len(raw) > 8192 {
		t.Fatalf("expected a bounded head, got %d bytes", len(raw))
	}
	// A cached group is local to a single request. A new request must
	// detect changed directory contents even with an unchanged timestamp.
	lastGroup := f.manifest.Directory.Groups[len(f.manifest.Directory.Groups)-1]
	rewriteSegmentSameTime(t, m.cataloguePath(pin, lastGroup), 20)
	if _, err := readSequenceTest(t, pin, m).manifest.piece(ctx, pin, n-1); err == nil {
		t.Fatal("used a damaged group")
	}
}

func BenchmarkSecondaryMillionChunkCatalogue(b *testing.B) {
	const n = tableSegmentPageSize * tableSegmentMaxPages
	ctx := context.Background()
	for run := 0; run < b.N; run++ {
		pin, m, d, _ := sequenceTestData(b, n)
		d.sequence.proofs = extendSecondaryProofs(nil, d.sequence.pages)
		m.Version = 2
		m.Directory = &secondaryCatalogue{}
		largest := 0
		for page := 0; page < tableSegmentMaxPages; page++ {
			if page%tableSegmentPageSize == 0 {
				b.Logf("writing directory page %d", page)
			}
			for i := 0; i < tableSegmentPageSize; i++ {
				p := syntheticSequencePiece(page*tableSegmentPageSize + i)
				k := fmt.Sprintf("2%09d", page*tableSegmentPageSize+i)
				p.Low, p.High = []byte(k), []byte(k)
				m.Pieces = append(m.Pieces, p)
			}
			if err := m.sealPages(ctx, pin, d, &secondaryPending{}); err != nil {
				b.Fatal(err)
			}
			m.Paused = page < tableSegmentMaxPages-1
			if err := m.save(ctx, pin); err != nil {
				b.Fatal(err)
			}
			f := readSequenceTest(b, pin, m)
			m = f.manifest
			if !m.prefixOf(d) || m.pieceCount() != (page+1)*tableSegmentPageSize {
				b.Fatal(page)
			}
			raw, _ := json.Marshal(m)
			largest = max(largest, len(raw))
		}
		f := readSequenceTest(b, pin, m)
		if r := f.info(m.Source, d); r.State != "ready" || r.Rows != 2*n || r.Keys != n || r.Parts != n {
			b.Fatal(r)
		}
		for i := 0; i < n; i++ {
			p, err := f.manifest.piece(ctx, pin, i)
			if err != nil || p.Revision != secondaryHash("part", strconv.Itoa(i)) ||
				p.Shard.Digest != secondaryHash("shard", strconv.Itoa(i)) {
				b.Fatal(i, p, err)
			}
		}
		b.ReportMetric(float64(n), "pieces/scan")
		b.ReportMetric(float64(largest), "max-head-bytes")
	}
}

// Opt-in integration run using only the first 515 archived headers. Start a
// secondary lookup during a paused primary, extend it after two appends,
// then start a fresh service and check the same filtered primary location.
func BenchmarkSecondarySavedHeaderSequence(b *testing.B) {
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		b.Skip("provide GATEWAY_TABLE_TEST_HEADERS")
	}
	const end = 2*tableSegmentPageSize + 2
	source, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	raw := make([]byte, 80*(end+1))
	_, err = io.ReadFull(source, raw)
	source.Close()
	if err != nil {
		b.Fatal(err)
	}
	for range b.N {
		a, _, _ := tableHashFixture(b)
		if err = os.WriteFile(a.headersPath, raw, 0600); err != nil {
			b.Fatal(err)
		}
		open := func() http.Handler {
			s, h := tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			h.HandleFunc(tableSecondaryRoute, s.handleSecondary)
			return h
		}
		h := open()
		run := createSegment(b, h, 0, end, []string{"header"})
		for range end - 1 {
			run = segmentCall(b, h, segmentLimit(run, 1), 200)
		}
		if !run.secondaryPrefix() || run.Through != end-2 {
			b.Fatal(run)
		}
		q := secondaryRequest{Action: "build", Table: "header", Field: "height", Source: secondarySource{Kind: "segments", ID: run.ID, Revision: run.Revision}}
		for part := 0; part < run.Segments; part += secondaryBuildBatch {
			var result secondaryDescription
			secondaryCall(b, h, q, 200, &result)
			if len(result.Indexes) != 1 || result.Indexes[0].Parts != min(part+secondaryBuildBatch, run.Segments) || !result.Partial {
				b.Fatal(result)
			}
			q.Previous = result.Indexes[0].ETag
		}
		q.Action, q.Previous = "filter", ""
		q.Lower = &secondaryValue{"integer", "512"}
		q.Upper = q.Lower
		check := func() {
			q.Source.Revision = run.Revision
			var result secondaryPage
			secondaryCall(b, h, q, 200, &result)
			if result.Mode != "index" || result.Partial != (run.Through < end) || result.To != run.Through ||
				result.Total != 1 || len(result.Rows) != 1 || result.Rows[0].Part != 512 || result.Rows[0].Key.Value != "512" {
				b.Fatal("incorrect secondary result", result)
			}
		}
		check()
		for range 2 {
			run = segmentCall(b, h, segmentLimit(run, 1), 200)
			check()
		}
		h = open()
		run = segmentCall(b, h, "?id="+run.ID, 200)
		for run.State == "resume" {
			run = segmentCall(b, h, resumeBatch(run, 32), 200)
		}
		if run.State != "ready" || run.Segments != end+1 {
			b.Fatal(run)
		}
		check()
	}
}
