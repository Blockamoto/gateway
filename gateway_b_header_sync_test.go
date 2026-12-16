package main

import (
	"context"

	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSetupDoesNotInvokeArchivedEngine(t *testing.T) {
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
	if err != nil || len(heads) != 0 || a.indexRunSnapshot().Run != nil {
		t.Fatalf("unexpected automatic recipe or run at setup: %+v %v", heads, err)
	}
	for _, path := range []string{"/api/validate", "/api/run"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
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
