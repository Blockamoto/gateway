package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBitmapRecipeWaitsForLocalHeaders(t *testing.T) {
	a := independentTestApp(t)
	// This fixture has only the Genesis header and no real network peers.
	a.mu.Lock()
	a.status.HeaderState = "syncing"
	a.mu.Unlock()
	mux := http.NewServeMux()
	defer a.registerBRecipeRoutes(mux)()
	for _, body := range []string{`{"action":"save","first_recipe":{"headers":true}}`, `{"action":"complete"}`} {
		w := httptest.NewRecorder()
		a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("setup failed before header sync: %d %s", w.Code, w.Body)
		}
	}
	heads, err := a.bTrackHeads(context.Background())
	if err != nil || len(heads) != 1 || heads[0].Recipe != baseRecipeText(false) || a.indexRunSnapshot().Run != nil {
		t.Fatalf("unexpected automatic recipe or run at setup: %+v %v", heads, err)
	}
	config := base64.RawURLEncoding.EncodeToString([]byte(`{"name":"Bitmap","start":[{"op":0},{"op":99},{"push":"6f7264"}],"end":104,"separator":"","fields":[{"tag":"01","name":"content_type","type":"utf8"}],"body_rule":{"pattern":"{district}.bitmap","media":"text/plain","media_field":"content_type","max_height":"district","charset":"declared"}}`))
	recipe := "blocks\nstate from 792435\ningredient decoded_witness_script\nstructure " + config + "\nfirst by district\ncollect districts"
	data, err := json.Marshal(map[string]any{"recipe": recipe, "source": map[string]any{"mode": "single", "height": 792435}})
	if err != nil {
		t.Fatal(err)
	}
	test := func(path string, want int, detail string) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://127.0.0.1"+path, bytes.NewReader(data))
		req.RemoteAddr = "127.0.0.1:49152"
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want || !strings.Contains(w.Body.String(), detail) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	test("/api/validate", 200, "")
	test("/api/run", 422, "Gateway has block headers through height 0. Retry when header sync reaches height 792435")
	installBlockOneHeader063(t, a)
	test("/api/run", 422, "Gateway has block headers through height 1. Retry when header sync reaches height 792435")
	if got := a.bSourceStatus()["download_requests"]; got != uint64(0) {
		t.Fatalf("unexpected peer requests: %v", got)
	}
}

func TestMissingHashReportsAvailablePrefix(t *testing.T) {
	for _, test := range []struct {
		lookup blockHashLookup
		detail string
	}{
		{blockHashLookup{}, "no block headers yet"},
		{blockHashLookup{headerCount: 2, count: 4}, "block hashes through height 3"},
	} {
		_, err := test.lookup.at(792435)
		if err == nil || !strings.Contains(err.Error(), test.detail) || !strings.Contains(err.Error(), "Retry when header sync reaches height 792435") {
			t.Fatal(err)
		}
	}
}
