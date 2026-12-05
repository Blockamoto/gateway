package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the HTTP entry, embedded interpreter, Go source callbacks and native
// verifier in one process. A saved consumer must work after the body is removed.
func TestBIntegratedRecipeRoundTrip(t *testing.T) {
	a := independentTestApp(t)
	a.settings.NetworkDisabled = true
	bodyPath := filepath.Join(a.dataDir, "indexes", "sources", genesisHashDisplay+".block")
	if err := os.MkdirAll(filepath.Dir(bodyPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bodyPath, testGenesisBlockPayload(t), 0600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	closeWorker := a.registerBRecipeRoutes(mux)
	defer closeWorker()
	server := httptest.NewServer(a.guardGateway(mux))
	defer server.Close()
	post := func(route string, body any, want int) map[string]any {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.Post(server.URL+route, "application/json", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var doc map[string]any
		if err = json.NewDecoder(res.Body).Decode(&doc); err != nil || res.StatusCode != want {
			t.Fatalf("%s: HTTP %d %v %v", route, res.StatusCode, doc, err)
		}
		return doc
	}
	request := map[string]any{"recipe": "blocks\ntransactions", "source": map[string]any{"mode": "single", "height": 0}}
	post("/api/validate", request, 200)
	// A streamed test must keep both milestones and the final rows in one worker call.
	probe, _ := http.NewRequest("POST", server.URL+"/api/run", strings.NewReader(
		`{"recipe":"blocks\ningredient height\ncollect heights","source":{"mode":"single","height":0}}`))
	probe.Header.Set("Content-Type", "application/json")
	probe.Header.Set("Accept", "application/x-ndjson")
	stream, err := http.DefaultClient.Do(probe)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	frames := json.NewDecoder(stream.Body)
	for i, phase := range []string{"reading", "processing"} {
		var row struct {
			Progress struct {
				Completed, Total int
				Phase            string
			}
		}
		if err := frames.Decode(&row); err != nil || row.Progress.Completed != i+1 || row.Progress.Total != 2 || row.Progress.Phase != phase {
			t.Fatalf("phase %s: %v %v", phase, row, err)
		}
	}
	var final struct{ Result struct{ Count int } }
	if err := frames.Decode(&final); err != nil || final.Result.Count != 1 {
		t.Fatalf("missing result: %v %v", final, err)
	}
	run := post("/api/run", request, 200)
	id := run["run_id"].(string)
	receipts := run["source_receipts"].([]any)
	if run["count"] != float64(1) || len(receipts) != 1 || receipts[0].(map[string]any)["source"] != "retained" {
		t.Fatal(run)
	}
	post("/api/save", map[string]any{"run_id": id, "name": "Verified genesis"}, 200)
	res, err := http.Get(server.URL + "/api/export/" + id)
	if err != nil {
		t.Fatal(err)
	}
	export, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(export)
	if hex.EncodeToString(sum[:]) != id {
		t.Fatal("export bytes lost producer identity")
	}
	if err = os.Remove(bodyPath); err != nil {
		t.Fatal(err)
	}
	// Restart the process boundary to exercise durable typed replay rather than
	// its in-memory preview. The new worker uses the same primary profile.
	closeWorker()
	server.Close()
	mux = http.NewServeMux()
	closeSecondWorker := a.registerBRecipeRoutes(mux)
	defer closeSecondWorker()
	server = httptest.NewServer(a.guardGateway(mux))
	defer server.Close()
	replay := post("/api/run", map[string]any{"recipe": "saved " + id + "\noutputs", "source": map[string]any{"mode": "saved"}}, 200)
	if replay["count"] != float64(1) || replay["metrics"].(map[string]any)["blocks_decoded"] != float64(0) {
		t.Fatal(replay)
	}
	post("/api/run", request, 422) // Offline acquisition fails without a real retained body.
	if err = os.Truncate(a.headersPath, 0); err != nil {
		t.Fatal(err)
	}
	post("/api/run", map[string]any{"recipe": "saved " + id, "source": map[string]any{"mode": "saved"}}, 422)
}

func TestBWorkbenchWithoutPythonAndLocalGuards(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	t.Setenv("GATEWAY_B_PYTHON", filepath.Join(a.dataDir, "missing-interpreter"))
	mux := http.NewServeMux()
	stop := a.registerBRecipeRoutes(mux)
	defer stop()
	mux.HandleFunc("/api/v1/runtime/ping", a.handleRuntimePing)
	handler := a.guardGateway(mux)
	cases := []struct {
		path, host, remote, origin string
		status                     int
	}{
		{"/recipe-workbench/", "localhost", "127.0.0.1:3000", "", http.StatusTemporaryRedirect},
		{"/recipe-workbench/index.html", "localhost", "127.0.0.1:3000", "", http.StatusTemporaryRedirect},
		{"/recipe-workbench/app.js", "localhost", "127.0.0.1:3000", "", 200},
		{"/recipe-workbench/styles.css", "localhost", "127.0.0.1:3000", "", 200},
		{"/recipe-workbench/node_worker.py", "localhost", "127.0.0.1:3000", "", 404},
		{"/recipe-workbench/", "foreign.test", "127.0.0.1:3000", "", 403},
		{"/recipe-workbench/", "localhost", "192.0.2.1:3000", "", 403},
		{"/api/catalog", "localhost", "127.0.0.1:3000", "http://foreign.test", 403},
		{"/api/catalog", "localhost", "127.0.0.1:3000", "", 503},
		{"/api/v1/runtime/ping", "localhost", "127.0.0.1:3000", "", 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "http://"+c.host+c.path, nil)
		r.RemoteAddr = c.remote
		r.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s %s: HTTP %d, want %d", c.host, c.path, c.origin, w.Code, c.status)
		}
		if c.status == http.StatusTemporaryRedirect && w.Header().Get("Location") != "/?resolve=alchemy.gateway" {
			t.Errorf("legacy editor did not open Alchemy")
		}
		if c.status == 503 && !strings.Contains(w.Body.String(), "GATEWAY_B_PYTHON") {
			t.Errorf("missing interpreter guidance: %s", w.Body)
		}
	}
	if entries, err := os.ReadDir(a.dataDir); err != nil || len(entries) != 0 {
		t.Fatalf("unavailable interpreter created profile files: %v, %v", entries, err)
	}
}

func TestBWorkbenchLargePastePassesPrimaryGuard(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	mux := http.NewServeMux()
	stop := a.registerBRecipeRoutes(mux)
	defer stop()
	body := strings.NewReader(`{"source":{"mode":"paste","hex":"` + strings.Repeat("00", 600_000) + `"},"recipe":"blocks\nselect length"}`)
	r := httptest.NewRequest("POST", "http://localhost/api/run", body)
	r.RemoteAddr = "127.0.0.1:3000"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.guardGateway(mux).ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"length":600000`) {
		t.Fatalf("large paste: HTTP %d %s", w.Code, w.Body)
	}
}
