package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func callGlobalHeaderPage(t testing.TB, h http.Handler, q globalRequest) (globalPage, int) {
	t.Helper()
	b, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	w := indexInterfaceCall(h, "POST", tableGlobalRoute, string(b))
	var p globalPage
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Group != q.Group || p.Offset != q.Offset || p.Rows == nil {
		t.Fatalf("%s offset %d got %d: %.350s", q.Group, q.Offset, w.Code, w.Body.String())
	}
	return p, w.Body.Len()
}

// Fill the middle height only. Clipping the page to height 1 must leave
// row 1 of the header vector aligned with row 0 of the count vector.
func TestGlobalHeadersSparseBlockOverlap(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	checkGlobalHeaderOverlap(t, h, 3)
}

func checkGlobalHeaderOverlap(t testing.TB, h http.Handler, count int64) {
	t.Helper()
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	sparse := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, []string{"header", "transactions"}, first.Revision), 200)
	src := secondarySource{Kind: "bitcoin", Revision: sparse.Revision}
	q := globalRequest{Group: "blocks", Limit: 3, Fields: []string{"blocks.height", "blocks.transaction_count", "blocks.header_length"},
		Sources: []globalBinding{{Source: src, Table: "header", Columns: []globalColumn{
			{"blocks.height", "height"}, {"blocks.transaction_count", "transaction_count"},
		}}}}
	p, _ := callGlobalHeaderPage(t, h, q)
	if p.Total != count || len(p.Rows) != 3 || !slices.Equal(p.Coverage, []bitcoinSpan{{0, count - 1}}) ||
		!slices.Equal(p.FieldCoverage["blocks.transaction_count"], []bitcoinSpan{{1, 1}}) {
		t.Fatalf("merged coverage: %+v", p)
	}
	for i, row := range p.Rows {
		v, ok := row.Values["blocks.transaction_count"]
		if row.Position["height"] != float64(i) || row.Values["blocks.height"] != float64(i) || ok != (i == 1) || ok && v != float64(1) {
			t.Fatal("incorrect coverage at height", i, row)
		}
	}
	one := int64(1)
	q.From, q.To = &one, &one
	p, _ = callGlobalHeaderPage(t, h, q)
	if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].Values["blocks.transaction_count"] != float64(1) {
		t.Fatal("lost sparse value on clipped page", p)
	}
	q.From, q.To = nil, nil
	q.Order, q.Focus = "desc", "blocks.transaction_count"
	p, _ = callGlobalHeaderPage(t, h, q)
	if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].Position["height"] != float64(1) || p.Rows[0].Values["blocks.header_length"] != float64(80) {
		t.Fatal("focus did not join the synced row", p)
	}
	secondaryBuildTest(t, h, secondaryRequest{Source: src, Table: "header", Field: "transaction_count"}, "")
	wanted := &secondaryValue{Kind: "integer", Value: "1"}
	q.Where = []globalCondition{{Key: q.Focus, Lower: wanted, Upper: wanted}, {Key: "blocks.height", Lower: wanted, Upper: wanted}}
	p, _ = callGlobalHeaderPage(t, h, q)
	if p.Total != 1 || len(p.Rows) != 1 || p.SearchMode != "index" || p.Rows[0].Position["height"] != float64(1) {
		t.Fatal("indexed counts must rejoin by height", p)
	}
	wanted.Kind = "text"
	p, _ = callGlobalHeaderPage(t, h, q)
	if p.Total != 0 || len(p.Rows) != 0 {
		t.Fatal("coerced text into integer", p)
	}
}

// This opt-in fixture copies a connected Bitcoin prefix into a fresh test
// profile. The original archive is opened read-only and never registered as
// the application's data directory. No blocks are requested from the network.
func archivedGlobalHeaders(t testing.TB) (*app, int64) {
	t.Helper()
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		t.Skip("provide GATEWAY_TABLE_TEST_HEADERS for archived route checks")
	}
	source, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	a, _ := tableBodyFixture(t, 2)
	dest, err := os.Create(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(dest, source)
	if closeErr := dest.Close(); err != nil || closeErr != nil || n%80 != 0 {
		t.Fatal(n, err, closeErr)
	}
	if n < (globalHeaderBatch+25)*80 {
		t.Skip("provide at least one projection batch and a tail")
	}
	return a, n / 80
}

func TestGlobalHeadersArchivedPages(t *testing.T) {
	a, count := archivedGlobalHeaders(t)
	h := indexInterfaceHandler(a)
	q := globalRequest{Group: "headers", Limit: 25, Sources: []globalBinding{},
		Fields: []string{"blocks.version", "blocks.previous_hash", "blocks.merkle_root", "blocks.timestamp", "blocks.bits", "blocks.nonce"}}
	for _, order := range []string{"asc", "desc"} {
		q.Order = order
		for _, start := range []int64{0, globalHeaderBatch - 13, count / 2, count - 25, count - 1, count} {
			q.Offset = start
			now := time.Now()
			page, size := callGlobalHeaderPage(t, h, q)
			t.Logf("%s page at %d of %d took %v, %d bytes", order, start, count, time.Since(now), size)
			if page.Total != count || int64(len(page.Rows)) != min(count-start, 25) || len(page.Warnings) != 0 ||
				!slices.Equal(page.Coverage, []bitcoinSpan{{0, count - 1}}) {
				t.Fatal(start, page.Total, len(page.Rows), page.Warnings)
			}
			for i, row := range page.Rows {
				height := start + int64(i)
				if order == "desc" {
					height = count - 1 - height
				}
				raw, err := readHeaderAt(a.headersPath, height)
				if err != nil {
					t.Fatal(err)
				}
				digest := hash256(raw)
				values := row.Values
				u32 := binary.LittleEndian.Uint32
				if row.Position["height"] != float64(height) || row.Position["block_hash"] != reverseHex(digest[:]) ||
					len(values) != 6 || values["blocks.version"] != float64(int32(u32(raw))) ||
					values["blocks.previous_hash"] != reverseHex(raw[4:36]) || values["blocks.merkle_root"] != reverseHex(raw[36:68]) ||
					values["blocks.timestamp"] != float64(u32(raw[68:])) || values["blocks.bits"] != float64(u32(raw[72:])) ||
					values["blocks.nonce"] != float64(u32(raw[76:])) {
					t.Fatal(height, row)
				}
			}
		}
	}
	target := count/2 + 1
	raw, err := readHeaderAt(a.headersPath, target)
	if err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw)
	q.Offset, q.Focus, q.Fields = 0, "blocks.nonce", []string{"blocks.nonce"}
	for _, f := range []struct {
		key   string
		value secondaryValue
	}{
		{"position:height", secondaryValue{"integer", strconv.FormatInt(target, 10)}},
		{"position:block_hash", secondaryValue{"text", reverseHex(digest[:])}},
	} {
		q.Where = []globalCondition{{Key: f.key, Lower: &f.value, Upper: &f.value}}
		now := time.Now()
		p, size := callGlobalHeaderPage(t, h, q)
		t.Logf("exact %s at %d took %v, %d bytes", f.key, target, time.Since(now), size)
		if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].Position["height"] != float64(target) ||
			len(p.Rows[0].Values) != 1 || p.Rows[0].Values["blocks.nonce"] != float64(binary.LittleEndian.Uint32(raw[76:])) {
			t.Fatal("exact lookup", f.key, p)
		}
	}
	checkGlobalHeaderOverlap(t, h, count)
}

func BenchmarkGlobalHeadersHTTPPage(b *testing.B) {
	a, count := archivedGlobalHeaders(b)
	h := indexInterfaceHandler(a)
	q := globalRequest{Group: "headers", Limit: 25, Sources: []globalBinding{},
		Fields: []string{"blocks.version", "blocks.previous_hash", "blocks.merkle_root", "blocks.timestamp", "blocks.bits", "blocks.nonce"}}
	if p, _ := callGlobalHeaderPage(b, h, q); p.Total != count {
		b.Fatal("fixture prefix was not fully verified", p.Total, count)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		q.Offset = int64(i*65537) % (count - 24)
		q.Order = []string{"asc", "desc"}[i%2]
		p, _ := callGlobalHeaderPage(b, h, q)
		if p.Total != count || len(p.Rows) != 25 {
			b.Fatal("bad page", i, p.Total, len(p.Rows))
		}
	}
}
