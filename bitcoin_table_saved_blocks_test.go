package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type savedBatchTestPage struct {
	Height   int64
	Hash     string `json:"block_hash"`
	Error    string
	Coverage []struct{ State, Revision, Unit string }
	Rows     []struct{ Fields map[string]json.RawMessage }
	Total    int
	Next     int `json:"next_offset"`
}

func savedBatchRequest(t *testing.T, h http.Handler, query string) []savedBatchTestPage {
	t.Helper()
	r := indexInterfaceCall(h, "GET", "/api/v1/table/saved-blocks?"+query, "")
	var reply struct{ Pages []savedBatchTestPage }
	if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(r.Body.Bytes(), &reply) != nil || len(reply.Pages) == 0 {
		t.Fatalf("%d %.450s", r.Code, r.Body.String())
	}
	return reply.Pages
}

func TestTableSavedBlocksMixed(t *testing.T) {
	a := tableSavedFixture(t, 1)
	_, one := installBlockOneHeader063(t, a)
	track, err := readBTrackFile(a.dataDir, "saved-0", "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, track.ID, track.Revision)
	if err != nil {
		t.Fatal(err)
	}
	value := func(raw string) bTrackRow { return bTrackRow{Fields: map[string]json.RawMessage{"value": []byte(raw)}} }
	n := 0
	nested := value("42")
	nested.Output = &n
	rows := []bTrackRow{dexTestRow("total", "tx", "77", 0), nested, value("9007199254740993"), value("0"), value("5")}
	raw := dexTestPayload(t, store, 0, genesisHashDisplay, rows...)
	unit, err := store.Publish(context.Background(), 0, genesisHashDisplay, json.RawMessage(raw), bStoreTestGuard)
	if err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	base := "recipe=saved-0&revision=" + track.Revision + "&collection=value&blocks="
	query := base + "1:" + one + ",0:" + genesisHashDisplay
	pages := savedBatchRequest(t, h, query)
	if len(pages) != 2 || pages[0].Height != 1 || pages[0].Hash != one || pages[0].Coverage[0].State != "not_run" || pages[0].Total != 0 {
		t.Fatal(pages)
	}
	p := pages[1]
	if p.Height != 0 || p.Hash != genesisHashDisplay || p.Total != 3 || p.Next != 2 || len(p.Rows) != 2 || string(p.Rows[0].Fields["value"]) != strconv.Quote("9007199254740993") || string(p.Rows[1].Fields["value"]) != "0" || p.Coverage[0].Unit != unit || p.Coverage[0].Revision != track.Revision {
		t.Fatal(p)
	}
	wrong := strings.Repeat("a", 64)
	pages = savedBatchRequest(t, h, strings.Replace(query, one, wrong, 1))
	if pages[0].Error != "Block changed" || pages[0].Hash != wrong || pages[1].Total != 3 {
		t.Fatal(pages)
	}
	for _, p := range savedBatchRequest(t, h, strings.Replace(query, track.Revision, wrong, 1)) {
		if p.Error != "Recipe changed" || len(p.Rows) != 0 {
			t.Fatal(p)
		}
	}
	// Pending appends must be rolled back before exposing provisional heights.
	if err := beginHeaderAppend051(a.headersPath, 1); err != nil {
		t.Fatal(err)
	}
	pages = savedBatchRequest(t, h, query)
	if pages[0].Error != "Block changed" || pages[1].Total != 3 {
		t.Fatal(pages)
	}
	if _, err := os.Stat(headerAppendMarkerPath051(a.headersPath)); !os.IsNotExist(err) {
		t.Fatal("append recovery did not complete", err)
	}
	if err = os.WriteFile(filepath.Join(bTrackDefinitionDir(a.dataDir, track.ID), "head.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range savedBatchRequest(t, h, base+"0:"+genesisHashDisplay) {
		if p.Error != "Unreadable result" || len(p.Rows) != 0 {
			t.Fatal(p)
		}
	}
}

func TestTableSavedBlocksBounds(t *testing.T) {
	a := tableSavedFixture(t, 1)
	h := indexInterfaceHandler(a)
	e, err := readBTrackFile(a.dataDir, "saved-0", "")
	if err != nil {
		t.Fatal(err)
	}
	prefix := "/api/v1/table/saved-blocks?recipe=saved-0&revision=" + e.Revision + "&collection=value&blocks="
	pair := "0:" + genesisHashDisplay
	for _, tail := range []string{"", pair + ",", pair + "," + pair, "-1:" + genesisHashDisplay, "00:" + genesisHashDisplay, "2147483648:" + genesisHashDisplay, "0:bad", pair + "&x=x", pair + "&recipe=saved-1", pair + "&offset=2", pair + "&blocks=" + pair} {
		if res := indexInterfaceCall(h, "GET", prefix+tail, ""); res.Code != 400 {
			t.Fatal(tail, res.Code)
		}
	}
	var pairs []string
	for i := 0; i < 11; i++ {
		pairs = append(pairs, strconv.Itoa(i)+":"+genesisHashDisplay)
	}
	if res := indexInterfaceCall(h, "GET", prefix+strings.Join(pairs, ","), ""); res.Code != 400 {
		t.Fatal(res.Code)
	}
	if res := indexInterfaceCall(h, "GET", prefix+strings.Join(pairs[:10], ","), ""); res.Code != 200 {
		t.Fatal(res.Code)
	}
	r := httptest.NewRequest("GET", "http://not-local.example"+prefix+pair, nil)
	r.RemoteAddr = "192.0.2.10:8888"
	w := httptest.NewRecorder()
	a.handleTableSavedBlocks(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	row := bTrackRow{Fields: map[string]json.RawMessage{"value": []byte(strconv.Quote(strings.Repeat("A", maxTableSavedPage)))}}
	raw := dexTestPayload(t, s, 0, genesisHashDisplay, row)
	if _, err = s.Publish(context.Background(), 0, genesisHashDisplay, json.RawMessage(raw), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	res := indexInterfaceCall(h, "GET", prefix+pair, "")
	if res.Code != 200 || res.Body.Len() > 512 || !strings.Contains(res.Body.String(), "Read separately") {
		t.Fatal(res.Code, res.Body.Len())
	}
}

func TestTableSavedVisibleTransactions(t *testing.T) {
	h, e, unit := archivedGenesisRows(t, "blocks\ningredient decoded_tx\ncollect versions field tx_version\ncollect amounts field value_sats", "alchemy", `[
		{"tx_index":0,"fields":{"bottle":"versions","group":"tx","value":1,"tx_index":0,"output_index":null,"token_index":null}},
		{"tx_index":0,"output_index":0,"fields":{"bottle":"amounts","group":"output","value":5000000000,"tx_index":0,"output_index":0,"token_index":null}}
	]`)
	base := "/api/v1/table/saved?height=0&recipe=" + e.ID + "&collection="
	for _, tc := range []struct {
		query string
		total int
	}{
		{"versions&tx_indices=4,0", 1}, {"versions&tx_indices=1", 0}, {"amounts&tx_indices=0", 0},
		{"versions&tx_indices=0&offset=1", 1}, {"amounts&tx_index=0", 1},
	} {
		res := indexInterfaceCall(h, "GET", base+tc.query, "")
		var p savedBatchTestPage
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &p) != nil || p.Total != tc.total || len(p.Coverage) != 1 || p.Coverage[0].Unit != unit || p.Coverage[0].State != "covered" {
			t.Fatalf("%s: %d %.500s", tc.query, res.Code, res.Body.String())
		}
		if strings.HasSuffix(tc.query, "offset=1") {
			if len(p.Rows) != 0 {
				t.Fatal("ignored offset")
			}
		} else if len(p.Rows) != tc.total || tc.total > 0 && string(p.Rows[0].Fields["tx_index"]) != "0" {
			t.Fatal(tc.query, p.Rows)
		}
	}
	for _, bad := range []string{"", "0,0", "1,", "-1", "00", "100000", "1&tx_indices=2", "0&tx_index=0", "0&input_index=2", "0%zz", strings.Repeat("1,", 200) + "2"} {
		res := indexInterfaceCall(h, "GET", base+"versions&tx_indices="+bad, "")
		if res.Code != 400 {
			t.Fatalf("accepted %q: %d", bad, res.Code)
		}
	}
}
