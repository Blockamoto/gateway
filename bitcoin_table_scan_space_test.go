package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTableSegmentsSpaceReadOnly(t *testing.T) {
	dir := t.TempDir()
	a := &app{dataDir: dir}
	h := http.NewServeMux()
	a.registerIndexRoutes(h)
	w := indexInterfaceCall(h, "GET", tableSpaceRoute, "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("capacity response %d: %s", w.Code, w.Body)
	}
	var values map[string]*uint64
	if err := json.Unmarshal(w.Body.Bytes(), &values); err != nil {
		t.Fatal(err)
	}
	// The two storage volumes and profile budget now accompany the
	// original six capacity measurements. A disabled budget has no scan.
	if len(values) != 11 || values["receipt_bytes"] == nil || *values["receipt_bytes"] != uint64(headerViewSize) ||
		values["index_limit_bytes"] == nil || *values["index_limit_bytes"] != 0 || values["managed_bytes"] != nil ||
		values["reserved_bytes"] == nil || *values["reserved_bytes"] != 0 ||
		!strings.Contains(w.Body.String(), "blocks_free_bytes") || !strings.Contains(w.Body.String(), "index_free_bytes") {
		t.Fatalf("unexpected fields %s", w.Body)
	}
	if available, err := tableAvailableSpace(dir); err == nil && available != ^uint64(0) && values["index_free_bytes"] == nil {
		t.Fatal("existing drive is missing a capacity reading")
	}
	for _, key := range []string{"header_bytes", "chunk_bytes", "blocks_per_chunk", "max_chunk_bytes", "headroom_bytes"} {
		if values[key] == nil || *values[key] == 0 {
			t.Fatalf("missing storage size %s", key)
		}
	}
	if *values["blocks_per_chunk"] != bitcoinFieldMaxBlocks {
		t.Fatal("incorrect header chunk count")
	}
	n := *values["blocks_per_chunk"]
	s := &bitcoinFieldSet{headers: make([]bitcoinHeaderRecord, n)}
	if uint64(s.size()) != *values["chunk_bytes"]+n*(*values["header_bytes"]) {
		t.Fatal("capacity disagrees with the header encoder")
	}
	if children, err := os.ReadDir(dir); err != nil || len(children) != 0 {
		t.Fatal("space check changed the empty profile", err)
	}
	for _, bad := range []struct {
		method, query string
		code          int
	}{{"GET", "?path=C", 400}, {"POST", "", 405}} {
		if w := indexInterfaceCall(h, bad.method, tableSpaceRoute+bad.query, ""); w.Code != bad.code {
			t.Fatalf("%s %s: %d", bad.method, bad.query, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1"+tableSpaceRoute, nil)
	r.RemoteAddr = "127.0.0.1:47423"
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	out := httptest.NewRecorder()
	h.ServeHTTP(out, r)
	if out.Code != 403 {
		t.Fatalf("accepted nonlocal request %d", out.Code)
	}
	// Zero is a reliable reading. A platform that omits quotas reports unknown.
	svc := newTableSegments(a)
	for _, n := range []uint64{0, ^uint64(0)} {
		svc.space = func(path string) (uint64, error) {
			if path != dir {
				t.Fatalf("wrong volume %s", path)
			}
			return n, nil
		}
		w := indexInterfaceCall(http.HandlerFunc(svc.handleTableSpace), "GET", tableSpaceRoute, "")
		if json.Unmarshal(w.Body.Bytes(), &values) != nil {
			t.Fatal(w.Body)
		}
		got := values["index_free_bytes"]
		if n == 0 && (got == nil || *got != 0) || n != 0 && got != nil {
			t.Fatalf("space %d reported incorrectly %s", n, w.Body)
		}
	}
	// A disconnected drive never falls back to the current user's system drive.
	a.dataDir = filepath.Join(dir, "missing")
	w = indexInterfaceCall(h, "GET", tableSpaceRoute, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"index_free_bytes":null`) {
		t.Fatalf("unavailable space appeared usable %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(a.dataDir); !os.IsNotExist(err) {
		t.Fatal("missing drive was recreated")
	}
}
