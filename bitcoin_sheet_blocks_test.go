package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sheetBlocksGET(t *testing.T, h http.Handler, query string) sheetBlocksPage {
	t.Helper()
	w := indexInterfaceCall(h, "GET", "/api/v1/table/blocks?"+query, "")
	var p sheetBlocksPage
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Rows == nil {
		t.Fatalf("%s: %d %s", query, w.Code, w.Body)
	}
	if (p.Next != 0) != strings.Contains(w.Body.String(), `"next_offset"`) {
		t.Fatalf("incorrect next_offset: %s", w.Body)
	}
	return p
}

func TestSheetBlocksPagination(t *testing.T) {
	a := &app{headersPath: filepath.Join(t.TempDir(), "headers")}
	handler := indexInterfaceHandler(a)
	if p := sheetBlocksGET(t, handler, ""); p.Tip != -1 || p.Total != 0 || len(p.Rows) != 0 {
		t.Fatal(p)
	}
	// Opposite wire/display ordering, with two hashes sharing 31 high bytes.
	for _, suffix := range []string{"cdef", "abcd", "00ff", "abce"} {
		raw, err := displayHashRaw(strings.Repeat("0", 60) + suffix)
		if err != nil {
			t.Fatal(err)
		}
		a.shippedHashes = append(a.shippedHashes, raw[:]...)
	}
	check := func(query string, total, next int64, heights ...int64) {
		t.Helper()
		p := sheetBlocksGET(t, handler, query)
		if p.Tip != 3 || p.Total != total || p.Next != next || len(p.Rows) != len(heights) {
			t.Fatal(query, p)
		}
		for i, h := range heights {
			hash, _ := a.shippedHashAt(h)
			if p.Rows[i] != (sheetBlockRow{h, hash}) {
				t.Fatal(query, p)
			}
		}
	}
	check("from=1&limit=2", 3, 2, 1, 2)
	check("from=1&to=2&order=desc", 2, 0, 2, 1)
	check("from=2&to=500&offset=1", 2, 0, 3)
	check("offset=4", 4, 0)
	check("from=5", 0, 0)
	if a.sheetBlocks.heights != nil {
		t.Fatal("height paging scanned the list")
	}
	check("sort=block_hash&limit=2", 4, 2, 2, 1)
	check("sort=block_hash&offset=2", 4, 0, 3, 0)
	check("sort=block_hash&order=desc", 4, 0, 0, 3, 1, 2)
	check("q=AbC&sort=block_hash&order=desc&limit=1", 2, 1, 3)
	check("q=AbC&from=1&to=2", 1, 0, 1)
	check("q=ffff", 0, 0)
	for _, q := range []string{"from=-1", "to=1&from=2", "limit=0", "limit=201", "offset=-1", "sort=txid", "order=down", "q=a&q=b", "fetch=1"} {
		if w := indexInterfaceCall(handler, "GET", "/api/v1/table/blocks?"+q, ""); w.Code != 400 {
			t.Fatal(q, w.Code, w.Body)
		}
	}
	if w := indexInterfaceCall(handler, "POST", "/api/v1/table/blocks", "{}"); w.Code != 405 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestSheetBlocksSelectedHeaders(t *testing.T) {
	genesis, one := testGenesisBlockPayload(t)[:80], mainnetBlockOne(t)[:80]
	g, b := hash256(genesis), hash256(one)
	a := &app{headersPath: filepath.Join(t.TempDir(), "headers"), shippedHashes: append(g[:], b[:]...)}
	h := indexInterfaceHandler(a)
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(a.headersPath, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(genesis)
	query := "q=" + reverseHex(b[:]) + "&sort=block_hash"
	if p := sheetBlocksGET(t, h, query); p.Total != 1 || p.Rows[0].Height != 1 || p.Tip != 1 {
		t.Fatal(p)
	}
	headers := append(append([]byte{}, genesis...), one...)
	write(headers)
	if p := sheetBlocksGET(t, h, query); p.Total != 1 || p.Rows[0].Height != 1 {
		t.Fatal(p)
	}
	headers[159] ^= 1
	write(headers)
	if p := sheetBlocksGET(t, h, query); p.Total != 0 || p.Tip != 1 {
		t.Fatal("stale result after replacement", p)
	}
	headers[79] ^= 1
	write(headers[:80])
	if p := sheetBlocksGET(t, h, "sort=block_hash"); p.Tip != 0 || p.Total != 1 {
		t.Fatal("competing shipped suffix", p)
	}
}
