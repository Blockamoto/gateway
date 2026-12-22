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
			if p.Rows[i] != (sheetBlockRow{Height: h, Hash: hash, HeaderLength: 80, Subsidy: 5000000000}) {
				t.Fatal(query, p)
			}
		}
	}
	check("heights=3,0,99,2", 3, 0, 3, 0, 2)
	for _, bad := range []string{"heights=0,0", "heights=0,-2", "heights=1&sort=height", "heights=1&offset=1", "heights=1,", "heights=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30"} {
		if w := indexInterfaceCall(handler, "GET", "/api/v1/table/blocks?"+bad, ""); w.Code != 400 {
			t.Fatal(bad, w.Code)
		}
	}
	check("min.difficulty_period=1", 0, 0)
	check("min.halving_era=1", 0, 0)
	check("min.subsidy_sats=5000000000&sort=difficulty_period&limit=1", 4, 1, 0)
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
	check("eq.block_hash=ABC", 0, 0)
	check("eq.block_hash="+strings.Repeat("0", 60)+"ABCD&min.height=1", 1, 0, 1)
	check("q.block_hash=AbC&min.height=2&sort=block_hash", 1, 0, 3)
	check("q.block_hash=AbC&max.height=1&sort=block_hash", 1, 0, 1)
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

func TestSheetBlocksMetadata(t *testing.T) {
	a, genesis := testAppWithGenesis(t)
	one := mainnetBlockOne(t)
	g, b := hash256(genesis[:80]), hash256(one[:80])
	a.shippedHashes = append(append(append([]byte{}, g[:]...), b[:]...), make([]byte, 32)...)
	handler := indexInterfaceHandler(a)
	p := sheetBlocksGET(t, handler, "sort=timestamp&order=desc")
	first := p.Rows[0]
	if p.Total != 3 || first.Height != 0 || first.SheetHeader == nil || first.SheetBody == nil || first.Timestamp != 1231006505 || first.Nonce != 2083236893 || first.Bits != 486604799 || first.Version != 1 || first.Merkle != reverseHex(genesis[36:68]) || first.Previous != strings.Repeat("0", 64) || first.Length != len(genesis) || first.Count != 1 || first.CountLength != 1 || first.CountOffset != 80 || p.Rows[1].SheetHeader != nil || p.Rows[1].SheetBody != nil {
		t.Fatalf("unexpected local fields: %+v", p)
	}
	view, err := parseBlockDetailed(1, reverseHex(b[:]), one[:80], one, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache.remember(workbenchSourceBlock{view: view})
	p = sheetBlocksGET(t, handler, "sort=timestamp&order=desc&limit=1")
	if p.Next != 1 || p.Rows[0].Height != 1 || p.Rows[0].Length != len(one) {
		t.Fatal(p)
	}
	p = sheetBlocksGET(t, handler, "min.timestamp=1231006505&min.transaction_count=1&max.transaction_count=1&q.block_hash=0000&sort=timestamp&order=desc&offset=1&limit=1")
	if p.Total != 2 || p.Next != 0 || len(p.Rows) != 1 || p.Rows[0].Height != 0 {
		t.Fatal(p)
	}
	for query, want := range map[string]int64{
		"min.transaction_count=1&max.timestamp=1231006505&eq.block_hash=" + strings.ToUpper(genesisHashDisplay): 1,
		"min.transaction_count=1&min.timestamp=1231006506&eq.block_hash=" + genesisHashDisplay:                  0,
		"field=height&min=1&min.transaction_count=1&eq.previous_hash=" + strings.ToUpper(genesisHashDisplay):    1,
		"min.transaction_count=0&min.timestamp=0":                                                               2,
		"field=transaction_count&min=1&max=1&sort=length&order=desc&offset=1":                                   2,
		"field=previous_hash&q=" + strings.ToUpper(genesisHashDisplay):                                          1,
		"field=merkle_root&q=" + reverseHex(one[36:68]):                                                         1,
		"field=height&min=1&max=1":       1,
		"field=height&max=-1":            0,
		"field=timestamp&min=1231006506": 1,
		"field=count_length&max=1":       2,
		"field=nonce&min=4294967296":     0,
		"field=offset&max=0":             3,
	} {
		if p := sheetBlocksGET(t, handler, query); p.Total != want {
			t.Fatal(query, p)
		}
	}
	for _, query := range []string{"eq.timestamp=123", "min.transaction_count=2&max.transaction_count=1", "q.foo=123", "q.block_hash=abc&q.block_hash=def", "field=version&q=1", "field=merkle_root&min=1", "field=nonce&min=4&max=3", "field=wat&q=1", "max=4", "field=timestamp", "field=bits&min=5&min=6"} {
		if w := indexInterfaceCall(handler, "GET", "/api/v1/table/blocks?"+query, ""); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	a.tableBlockCache = tableBlockCache{}
	if p := sheetBlocksGET(t, handler, "field=transaction_count&min=1"); p.Total != 1 || p.Rows[0].Height != 0 {
		t.Fatal(p)
	}
}

func TestSheetBlocksSparseCatalog(t *testing.T) {
	a := independentTestApp(t)
	rows := rawCoverageMetadataFixture(t, a, []heightInterval{{0, 0}, {4097, 4097}})
	h := indexInterfaceHandler(a)
	// These two synthetic catalog entries do not form a valid chain.
	// Sort by the retained block position, never by unverified header bytes.
	p := sheetBlocksGET(t, h, "field=length&min=81&sort=height&order=desc&limit=1")
	if p.Total != 2 || p.Next != 1 || p.Rows[0].Height != 4097 || p.Rows[0].Count != 1 {
		t.Fatal(p)
	}
	if err := os.Truncate(a.headersPath, 0); err != nil {
		t.Fatal(err)
	}
	a.shippedHashes = make([]byte, 4098*32)
	for _, r := range rows {
		raw, err := displayHashRaw(r.Hash)
		if err != nil {
			t.Fatal(err)
		}
		copy(a.shippedHashes[r.Height*32:], raw[:])
	}
	if p := sheetBlocksGET(t, h, "field=version&min=2&sort=length"); p.Total != 1 || p.Rows[0].Height != 4097 {
		t.Fatal(p)
	}
	a.shippedHashes[4097*32] ^= 1
	if p := sheetBlocksGET(t, h, "field=count_offset&min=80"); p.Total != 1 || p.Rows[0].Height != 0 {
		t.Fatal(p)
	}
}

func TestRC9HeaderSelection(t *testing.T) {
	a, _ := testAppWithGenesis(t)
	h := indexInterfaceHandler(a)
	full := sheetBlocksGET(t, h, "from=0&to=0&formula_data=1")
	if len(full.Rows) != 1 || full.Rows[0].SheetBody == nil || full.Rows[0].Count != 1 {
		t.Fatalf("missing body in ordinary sheet: %+v", full)
	}
	for _, query := range []string{"from=0&to=0", "eq.block_hash=" + genesisHashDisplay, "sort=block_hash&min.height=0"} {
		data := sheetBlocksGET(t, h, query+"&headers_only=1&formula_data=1")
		if len(data.Rows) != 1 {
			t.Fatal(data)
		}
		r := data.Rows[0]
		if r.Height != 0 || r.Hash != genesisHashDisplay || r.HeaderHex != genesisHeaderHex || r.SheetHeader == nil ||
			r.SheetBody != nil || r.Source != "" || r.BodyEnd != 0 {
			t.Fatalf("wrong anchor or accidental body dependency: %+v", r)
		}
	}
	for _, q := range []string{"headers_only=0", "headers_only=1&headers_only=1", "headers_only=1&min.transaction_count=1", "headers_only=1&sort=length"} {
		if w := indexInterfaceCall(h, "GET", "/api/v1/table/blocks?"+q, ""); w.Code != 400 {
			t.Fatal(q, w.Code)
		}
	}
}
