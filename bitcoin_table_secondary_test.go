package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func secondaryCall(t testing.TB, h http.Handler, q secondaryRequest, status int, out any) {
	t.Helper()
	b, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	w := indexInterfaceCall(h, "POST", tableSecondaryRoute, string(b))
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: expected %d, got %d: %.340s", q.Action, q.Field, status, w.Code, w.Body.String())
	}
	if status == 200 && out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}

func secondaryBuildTest(t testing.TB, h http.Handler, q secondaryRequest, prior string) secondaryInfo {
	t.Helper()
	var d secondaryDescription
	b := secondaryRequest{Action: "build", Source: q.Source, Table: q.Table, Field: q.Field, Previous: prior}
	secondaryCall(t, h, b, 200, &d)
	for _, i := range d.Indexes {
		if i.Table == q.Table && i.Field == q.Field && recipeStoreHashValid(i.ETag) {
			return i
		}
	}
	t.Fatalf("missing index for %s", q.Field)
	return secondaryInfo{}
}

func TestSecondaryFilterLifecycle(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, fields, ""), 200)
	src := secondarySource{Kind: "bitcoin", Revision: first.Revision}
	amount := secondaryValue{"integer", "5000000000"}
	q := secondaryRequest{Action: "filter", Source: src, Table: "outputs", Field: "value_sats", Lower: &amount, Upper: &amount, Limit: 1}
	var before, after secondaryPage
	secondaryCall(t, h, q, 200, &before)
	if before.Mode != "scan" || len(before.Rows) != 1 || before.Rows[0].Location["height"] != float64(0) || before.Rows[0].Key != amount {
		t.Fatal(before)
	}
	list := struct {
		Sources []secondaryOption `json:"sources"`
	}{}
	secondaryCall(t, h, secondaryRequest{Action: "sources"}, 200, &list)
	if len(list.Sources) != 1 || list.Sources[0].secondarySource != src {
		t.Fatal(list)
	}
	i := secondaryBuildTest(t, h, q, "")
	if i.State != "ready" || i.Rows != 1 || i.Keys != 1 || i.Bytes < 1 {
		t.Fatal(i)
	}
	// The index must outlive the handler that created it. No user-visible
	// order, pointer identity or value should depend on its presence.
	h = indexInterfaceHandler(a)
	secondaryCall(t, h, q, 200, &after)
	if after.Mode != "index" || !reflect.DeepEqual(before.Rows, after.Rows) || before.Query != after.Query {
		t.Fatal("filter changed with index", after)
	}
	secondaryCall(t, h, secondaryRequest{Action: "build", Source: src, Table: q.Table, Field: q.Field}, 409, nil)
	remove := secondaryRequest{Action: "remove", Source: src, Table: q.Table, Field: q.Field, Previous: i.ETag}
	data := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, fields, src.Revision), 200)
	secondaryCall(t, h, q, 409, nil)
	q.Source.Revision = data.Revision
	var page1, page2 secondaryPage
	secondaryCall(t, h, q, 200, &page1)
	if page1.Mode != "index" || len(page1.Rows) != 1 || page1.Next == "" || page1.Rows[0].Location["height"] != float64(0) {
		t.Fatal(page1)
	}
	q.Cursor = page1.Next
	secondaryCall(t, h, q, 200, &page2)
	if page2.Mode != "index" || len(page2.Rows) != 1 || page2.Next != "" || page2.Rows[0].Location["height"] != float64(1) {
		t.Fatal(page2)
	}
	q.Reverse = true
	secondaryCall(t, h, q, 409, nil)
	q.Cursor = ""
	var desc secondaryDescription
	secondaryCall(t, h, secondaryRequest{Action: "describe", Source: q.Source}, 200, &desc)
	if len(desc.Indexes) != 1 || desc.Indexes[0].Keys != 2 || desc.Indexes[0].ETag == i.ETag {
		t.Fatal(desc)
	}
	remove.Source = q.Source
	secondaryCall(t, h, remove, 409, nil)
	remove.Previous = desc.Indexes[0].ETag
	secondaryCall(t, h, remove, 200, nil)
	var scanned secondaryPage
	secondaryCall(t, h, q, 200, &scanned)
	if scanned.Mode != "scan" || len(scanned.Rows) != 1 || scanned.Rows[0].Location["height"] != float64(1) {
		t.Fatal(scanned)
	}
	if unchanged := bitcoinFieldsCall(t, h, "", "", 200); unchanged.Revision != data.Revision {
		t.Fatal("removing keys changed the primary")
	}
}

func TestSecondaryFilterTypes(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	digest := hash256(headers[80:160])
	anchor := reverseHex(digest[:])
	r := makeRunExample("fields", "custom amounts", anchor, 1)
	r.values = fmt.Sprintf(`{"head":{"height":1,"block_hash":%q},"tables":{"outputs":{"layout":"columns","length":14,"parents":[{"start":0,"height":0,"block_hash":%q},{"start":4,"height":1,"block_hash":%q}],"fields":{"output_index":[0,1,2,3,0,1,2,3,4,5,6,7,8,9],"Test":[{"$integer":"999999999999999999999999999999"},-1,0,420,"00420","420","",false,null,420,-55,"😀","\ue011",true]}},"records":[{"id":"007","occurrence":0},{"id":"008","occurrence":1}]},"summary":{}}`, anchor, genesisHashDisplay, anchor)
	saved := runCall(t, h, tableRunsRoute, r.request("", primary.Revision), 200)
	src := secondarySource{Kind: "calculation", ID: saved.ID, Revision: saved.Revision}
	q := secondaryRequest{Action: "filter", Source: src, Table: "outputs", Field: "Test", Limit: 2}
	read := func(q secondaryRequest, mode string) []uint32 {
		t.Helper()
		var out []uint32
		for n := 0; n < 20; n++ {
			var page secondaryPage
			secondaryCall(t, h, q, 200, &page)
			if page.Mode != mode || len(page.Rows) > q.Limit || page.Source != src || page.Missing != 1 || page.Total < int64(len(page.Rows)) {
				t.Fatal("bad page", page)
			}
			for _, e := range page.Rows {
				if e.PartRevision != saved.Revision || e.Location["output_index"] == nil || e.Location["block_hash"] == nil {
					t.Fatal(e)
				}
				out = append(out, e.Row)
			}
			if page.Next == "" {
				if page.Total != int64(len(out)) {
					t.Fatalf("total %d differs from paged length %d", page.Total, len(out))
				}
				return out
			}
			q.Cursor = page.Next
		}
		t.Fatal("cursor did not advance")
		return nil
	}
	order := []uint32{10, 1, 2, 3, 9, 0, 6, 4, 5, 11, 12, 7, 13}
	if got := read(q, "scan"); !slices.Equal(got, order) {
		t.Fatal(got)
	}
	i := secondaryBuildTest(t, h, q, "")
	if i.Rows != 14 || i.Keys != 13 || len(i.Types) != 3 {
		t.Fatal(i)
	}
	if got := read(q, "index"); !slices.Equal(got, order) {
		t.Fatal(got)
	}
	q.Reverse = true
	slices.Reverse(order)
	if got := read(q, "index"); !slices.Equal(got, order) {
		t.Fatal(got)
	}
	for _, test := range []struct {
		kind, value string
		want        []uint32
	}{
		{"integer", "420", []uint32{9, 3}}, {"text", "420", []uint32{5}}, {"text", "00420", []uint32{4}},
		{"integer", "0", []uint32{2}}, {"boolean", "false", []uint32{7}}, {"text", "", []uint32{6}},
		{"integer", "999999999999999999999999999999", []uint32{0}}, {"text", "missing", nil},
	} {
		q.Lower = &secondaryValue{test.kind, test.value}
		q.Upper = q.Lower
		if got := read(q, "index"); !slices.Equal(got, test.want) {
			t.Errorf("%s %s gave %v", test.kind, test.value, got)
		}
	}
	q.Lower = &secondaryValue{"integer", "0"}
	q.Upper = nil
	q.LowerOpen = true
	if got := read(q, "index"); !slices.Equal(got, []uint32{0, 9, 3}) {
		t.Fatal(got)
	}
	q.Lower = nil
	q.LowerOpen = false
	q.Upper = &secondaryValue{"text", "420"}
	q.UpperOpen = true
	if got := read(q, "index"); !slices.Equal(got, []uint32{4, 6}) {
		t.Fatal(got)
	}
	q = secondaryRequest{Action: "filter", Source: src, Table: "records", Field: "id"}
	secondaryBuildTest(t, h, q, "")
	var first secondaryPage
	secondaryCall(t, h, q, 200, &first)
	if first.Mode != "index" || len(first.Rows) != 2 || first.Rows[0].Key.Value != "007" || first.Rows[1].Location["occurrence"] != float64(1) {
		t.Fatal(first)
	}
	r.values = strings.Replace(r.values, "007", "009", 1)
	replaced := runCall(t, h, tableRunsRoute, r.request(saved.Revision, primary.Revision), 200)
	secondaryCall(t, h, q, 409, nil)
	q.Source.Revision = replaced.Revision
	var second secondaryPage
	secondaryCall(t, h, q, 200, &second)
	if second.Mode != "index" || len(second.Rows) != 2 || second.Rows[1].Key.Value != "009" {
		t.Fatal(second)
	}
}

func TestSecondaryFilterCrossChunk(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	run := createSegment(t, h, 0, 1, []string{"header", "transactions", "outputs", "value_sats"})
	run = segmentCall(t, h, segmentLimit(run, 1), 200)
	run = segmentCall(t, h, segmentLimit(run, 1), 200)
	if run.Segments != 2 || run.State != "ready" {
		t.Fatal(run)
	}
	src := secondarySource{"segments", run.ID, run.Revision}
	q := secondaryRequest{Action: "filter", Source: src, Table: "outputs", Field: "value_sats", Limit: 1}
	for _, indexed := range []bool{false, true} {
		if indexed {
			secondaryBuildTest(t, h, q, "")
		}
		for _, reverse := range []bool{false, true} {
			q.Reverse = reverse
			q.Cursor = ""
			for j := 0; j < 2; j++ {
				var out secondaryPage
				secondaryCall(t, h, q, 200, &out)
				expect := j
				if reverse {
					expect = 1 - j
				}
				if (out.Mode == "index") != indexed || out.Total != 2 || len(out.Rows) != 1 || out.Rows[0].Part != expect || out.Rows[0].Row != 0 || (out.Next == "") != (j == 1) {
					t.Fatal("lost duplicate across parts", out)
				}
				q.Cursor = out.Next
			}
		}
	}
}

func TestSecondaryFilterDamageAndRepair(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	data := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	src := secondarySource{Kind: "bitcoin", Revision: data.Revision}
	q := secondaryRequest{Action: "filter", Source: src, Table: "header", Field: "previous_hash"}
	build := secondaryRequest{Action: "build", Source: src, Table: q.Table, Field: q.Field, Repair: true}
	first := secondaryBuildTest(t, h, q, "")
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	m := secondaryManifest{Source: src, Table: q.Table, Field: q.Field}
	prior, err := loadSecondaryIndex(pin, src, m.id())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{secondaryShardPath(m.shardDir(pin), prior.manifest.Pieces[0].Shard.Digest), m.path(pin)} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(path)
		b[len(b)-2] ^= 1
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
		secondaryCall(t, h, q, 409, nil)
		var desc secondaryDescription
		secondaryCall(t, h, secondaryRequest{Action: "describe", Source: src}, 200, &desc)
		if len(desc.Indexes) != 1 {
			t.Fatal(desc)
		}
		build.Previous = desc.Indexes[0].ETag
		var report secondaryDescription
		secondaryCall(t, h, build, 200, &report)
		if report.Indexes[0].ETag != first.ETag {
			t.Fatal("repair did not reproduce original index")
		}
		var row secondaryPage
		secondaryCall(t, h, q, 200, &row)
		if row.Mode != "index" || len(row.Rows) != 1 || row.Rows[0].Key.Value != strings.Repeat("0", 64) {
			t.Fatal(row)
		}
	}
}

func TestSecondaryFilterGuards(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	w := indexInterfaceCall(h, "GET", tableSecondaryRoute, "")
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	for _, raw := range []string{`{"action":"sources","action":"filter"}`, `{"Action":"sources"}`, `{"action":"sources","ACTION":"sources"}`, `{"action":"sources","extra":true}`, `{"action":"sources"}{}`, `{"action":"remove"}`, `{"action":"build","source":{"kind":"bitcoin","revision":"../test"}}`} {
		if w := indexInterfaceCall(h, "POST", tableSecondaryRoute, raw); w.Code != 400 {
			t.Fatalf("bad body: %d", w.Code)
		}
	}
	r := httptest.NewRequest("POST", tableSecondaryRoute, strings.NewReader(`{"action":"sources"}`))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Host = "127.0.0.1:8843"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://example.org")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	for _, s := range []string{"00042", "-0", " 42", "1.1", "1e2", "0x10", ""} {
		if _, err := (secondaryValue{"integer", s}).encode(); err == nil {
			t.Fatal(s)
		}
	}
	data := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	src := secondarySource{Kind: "bitcoin", Revision: data.Revision}
	q := secondaryRequest{Action: "filter", Source: src, Table: "outputs", Field: "value_sats"}
	secondaryCall(t, h, q, 409, nil)
	q.Table = "header"
	q.Field = "height"
	q.Limit = 51
	secondaryCall(t, h, q, 400, nil)
	q.Limit = 1
	q.Cursor = "unsupported"
	secondaryCall(t, h, q, 409, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	m := secondaryManifest{Source: src, Table: q.Table, Field: q.Field}
	if err = m.build(ctx, pin, secondaryData{}, secondaryFile{}, false); err == nil {
		t.Fatal("published cancelled lookup")
	}
	if _, err := os.Stat(m.path(pin)); !os.IsNotExist(err) {
		t.Fatal("unexpected publication", err)
	}
}

// A paused build keeps its published pieces. A failed follow-up must clean
// up only its own new files, including when repair rewrites an older piece.
func TestSecondaryBuildResumeAndCancellation(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	src := secondarySource{Kind: "segments", ID: secondaryHash("run"), Revision: secondaryHash("revision")}
	m := secondaryManifest{Source: src, Table: "outputs", Field: "value_sats"}
	d := secondaryData{Fields: map[string][]string{m.Table: {m.Field}}}
	for i := range secondaryBuildBatch + 2 {
		d.Parts = append(d.Parts, secondaryPart{
			Revision: secondaryHash(fmt.Sprint(i)),
			Open: func(context.Context, string, string) (secondaryRows, error) {
				return secondaryRows{Count: 1, At: func(uint32) (any, error) { return i, nil }}, nil
			},
		})
	}
	ctx := context.Background()
	read := func() secondaryFile {
		f, err := loadSecondaryIndex(pin, src, m.id())
		if err != nil || f.broken {
			t.Fatal("read catalogue", err)
		}
		return f
	}
	files := func() []string {
		items, err := os.ReadDir(m.shardDir(pin))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var names []string
		for _, item := range items {
			names = append(names, item.Name())
		}
		return names
	}
	cancelAt := func(n int, repair bool) {
		t.Helper()
		before, names := read(), files()
		trial, cancel := context.WithCancel(ctx)
		defer cancel()
		saved := d.Parts[n].Open
		d.Parts[n].Open = func(ctx context.Context, _, _ string) (secondaryRows, error) {
			cancel()
			return secondaryRows{}, ctx.Err()
		}
		err := m.build(trial, pin, d, before, repair)
		d.Parts[n].Open = saved
		if !errors.Is(err, context.Canceled) || read().tag != before.tag || !slices.Equal(files(), names) {
			t.Fatalf("cancelled at %d, changed published files or lost cancellation: %v", n, err)
		}
	}
	cancelAt(1, false)
	if err = m.build(ctx, pin, d, read(), false); err != nil {
		t.Fatal(err)
	}
	if f := read(); f.info(src, d).State != "updating" || len(files()) != secondaryBuildBatch {
		t.Fatal("first batch did not pause")
	}
	cancelAt(secondaryBuildBatch+1, false)
	cancelAt(1, true)
	if err = m.build(ctx, pin, d, read(), false); err != nil {
		t.Fatal(err)
	}
	if f := read(); f.info(src, d).State != "ready" || len(files()) != len(d.Parts) {
		t.Fatal("resume did not preserve all parts")
	}
}
