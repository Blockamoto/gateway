package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type runExample struct {
	scope, definition, values, hash string
}

func makeRunExample(mode, name, hash string, height int) runExample {
	d := fmt.Sprintf("{\"format\":\"gateway.table-run/1\",\"runtime\":\"table-scan/1\",\"mode\":%q,\"name\":%q,\"recipe\":{\"code\":\"function X(x){ return x < 7 && x > 0; }\",\"text\":\"<>&\"}}", mode, name)
	v := fmt.Sprintf("{\"tables\":{\"rows\":[{\"amount\":{\"$bigint\":\"123456789012345678901\"},\"text\":\"é <>& 😃\"}]},\"head\":{\"height\":%d,\"block_hash\":%q,\"optional\":false},\"summary\":{}}", height, hash)
	return runExample{fmt.Sprintf("\"from\":0,\"to\":%d", height), d, v, hash}
}
func (r runExample) request(previous, source string) string {
	return fmt.Sprintf("{\"previous\":%q,\"source_revision\":%q,%s,\"block_hash\":%q,\"definition\":%s,\"values\":%s}", previous, source, r.scope, r.hash, r.definition, r.values)
}
func (r tableRunSummary) route() string {
	return tableRunsRoute + "?id=" + r.ID + "&revision=" + r.Revision
}
func runCall(t testing.TB, h http.Handler, path, body string, status int) tableRunSummary {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	w := indexInterfaceCall(h, method, path, body)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected %d for %s %s, got %d: %.360s", status, method, path, w.Code, w.Body.String())
	}
	var result tableRunSummary
	if status == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || !recipeStoreHashValid(result.ID) || !recipeStoreHashValid(result.Revision) || result.State == "" {
			t.Fatalf("invalid saved calculation: %v %.360s", err, w.Body.String())
		}
		if method == "POST" && result.Values != nil || result.State != "ready" && result.Values != nil {
			t.Fatal("unexpected calculation values")
		}
	}
	return result
}
func runList(t testing.TB, h http.Handler) []tableRunSummary {
	t.Helper()
	w := indexInterfaceCall(h, "GET", tableRunsRoute, "")
	var result tableRunList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Runs == nil {
		t.Fatalf("invalid list %d %.360s", w.Code, w.Body.String())
	}
	for _, s := range result.Runs {
		if s.Values != nil {
			t.Fatal("list leaked values")
		}
	}
	return result.Runs
}
func TestTableRunsRestartAndInertValues(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	if len(runList(t, h)) != 0 {
		t.Fatal("new profile should be empty")
	}
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"}, ""), 200)
	tip := hash256(headers[80:160])
	hash := reverseHex(tip[:])
	expected := map[string]runExample{}
	for _, mode := range []string{"fields", "state", "project", "match"} {
		r := makeRunExample(mode, strings.Repeat("🟡", 80), hash, 1)
		saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
		id := sha256.Sum256([]byte(r.definition))
		dataID := sha256.Sum256([]byte(r.values))
		if saved.State != "ready" || saved.ID != hex.EncodeToString(id[:]) || saved.ValuesHash != hex.EncodeToString(dataID[:]) ||
			!bytes.Equal(saved.Definition, []byte(r.definition)) || saved.SourceRevision != src.Revision || saved.BlockHash != hash || saved.To != 1 || saved.From != 0 || saved.Bytes <= 0 {
			t.Fatal(saved)
		}
		expected[saved.ID] = r
		again := runCall(t, h, tableRunsRoute, r.request(saved.Revision, src.Revision), 200)
		if !reflect.DeepEqual(again, saved) {
			t.Fatal("same value changed revision")
		}
	}
	for _, id := range []string{genesisHashDisplay, hash} {
		if err := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", id+".block")); err != nil {
			t.Fatal(err)
		}
	}
	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	h = indexInterfaceHandler(b)
	list := runList(t, h)
	if len(list) != len(expected) {
		t.Fatal("wrong number of saved definitions", len(list))
	}
	for _, summary := range list {
		r, found := expected[summary.ID]
		if !found || summary.State != "ready" || string(summary.Definition) != r.definition {
			t.Fatal("restored definition mismatch")
		}
		actual := runCall(t, h, summary.route(), "", 200)
		if string(actual.Values) != r.values {
			t.Fatalf("changed literal characters, exact integers or key order: %.240s", actual.Values)
		}
		actual.Values = nil
		if !reflect.DeepEqual(actual, summary) {
			t.Fatal("list and read disagree", actual, summary)
		}
	}
	if len(b.tableBlockCache.bodies[0].view.verifiedRaw) != 0 {
		t.Fatal("a saved calculation read acquired block data")
	}
}
func TestTableRunsSourceAndChainChanges(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	source := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	tip := hash256(headers[160:240])
	r := makeRunExample("fields", "Verified", reverseHex(tip[:]), 2)
	wrong := makeRunExample("fields", "Verified", genesisHashDisplay, 2)
	runCall(t, h, tableRunsRoute, wrong.request("", source.Revision), 409)
	saved := runCall(t, h, tableRunsRoute, r.request("", source.Revision), 200)
	check := func(state string) {
		t.Helper()
		result := runCall(t, h, saved.route(), "", 200)
		if result.State != state || (result.Values != nil) != (state == "ready") {
			t.Fatal(state, result)
		}
		if lst := runList(t, h); len(lst) != 1 || lst[0].State != state || lst[0].Revision != saved.Revision {
			t.Fatal("list changed unexpectedly", lst)
		}
	}
	fork := bytes.Clone(headers)
	fork[121] ^= 0x80
	if err := os.WriteFile(a.headersPath, fork, 0600); err != nil {
		t.Fatal(err)
	}
	check("stale")
	runCall(t, h, tableRunsRoute, r.request(saved.Revision, source.Revision), 409)
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	check("ready")
	changed := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(0, 1, []string{"header", "transactions"}, source.Revision), 200)
	check("stale")
	runCall(t, h, tableRunsRoute, r.request(saved.Revision, source.Revision), 409)
	saved = runCall(t, h, tableRunsRoute, r.request(saved.Revision, changed.Revision), 200)
	check("ready")
	path, err := a.bitcoinFieldPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	check("unavailable")
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("unavailable")
	runCall(t, h, tableRunsRoute, r.request(saved.Revision, changed.Revision), 409)
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	check("ready")
}
func TestTableRunsConflictAndDamage(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	r := makeRunExample("fields", "A", genesisHashDisplay, 0)
	saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
	runCall(t, h, tableRunsRoute, r.request("", src.Revision), 409)
	status := make(chan int, 2)
	for i := 0; i < 2; i++ {
		next := r
		next.values = strings.Replace(next.values, "123456789012345678901", fmt.Sprint(i), 1)
		go func() {
			status <- indexInterfaceCall(h, "POST", tableRunsRoute, next.request(saved.Revision, src.Revision)).Code
		}()
	}
	if x, y := <-status, <-status; !(x == 409 && y == 200 || x == 200 && y == 409) {
		t.Fatal("competing writes", x, y)
	}
	runCall(t, h, saved.route(), "", 409)
	latest := runList(t, h)[0]
	section := resultFixture(t, a, latest.ID, false)
	file, err := os.ReadFile(section.path)
	if err != nil {
		t.Fatal(err)
	}
	original := file[section.offset : section.offset+section.size]
	for _, n := range []int{1, 2} {
		part := original[:len(original)-n]
		got, e := decodeTableRun(bytes.NewReader(part), int64(len(part)), latest.ID, true)
		if e != nil || got.State != "damaged" || got.Revision != recipeStoreHash(part) || got.Definition != nil {
			t.Fatal("accepted a truncated receipt", got, e)
		}
	}
	// Mutate the payload independently of its container. A truncated file
	// affects the directory and must not be treated as a repairable receipt.
	for _, pos := range []int{0, len(original) / 2, len(original) - 4} {
		broken := bytes.Clone(file)
		broken[section.offset+pos] ^= 1
		if err = os.WriteFile(section.path, broken, 0600); err != nil {
			t.Fatal(err)
		}
		damaged := runList(t, h)[0]
		expected := recipeStoreHash(broken[section.offset : section.offset+section.size])
		if damaged.State != "damaged" || damaged.Revision != expected || damaged.Definition != nil {
			t.Fatal(damaged)
		}
		runCall(t, h, latest.route(), "", 409)
		if got := runCall(t, h, damaged.route(), "", 200); got.State != "damaged" {
			t.Fatal(got)
		}
		runCall(t, h, tableRunsRoute, r.request(latest.Revision, src.Revision), 409)
		if raw, err := os.ReadFile(section.path); err != nil || !bytes.Equal(raw, broken) {
			t.Fatal("implicit restore", err)
		}
	}
	bad := runList(t, h)[0]
	if got := runCall(t, h, tableRunsRoute, r.request(bad.Revision, src.Revision), 200); got.Revision != saved.Revision {
		t.Fatal("explicit repair failed", got)
	}
	service := newTableSegments(a)
	q := retentionRequest{Action: "review", Results: []string{saved.ID}}
	review, err := service.retention(t.Context(), q)
	if err != nil || len(review.Blockers) != 0 {
		t.Fatal(review, err)
	}
	q.Action, q.Previous = "remove", review.Revision
	if _, err = service.retention(t.Context(), q); err != nil {
		t.Fatal(err)
	}
	runCall(t, h, saved.route(), "", 404)
	runCall(t, h, tableRunsRoute, r.request(saved.Revision, src.Revision), 409)
	if len(runList(t, h)) != 0 {
		t.Fatal("deleted run still visible")
	}
}
func TestTableRunsBoundsAndStrictJSON(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	r := makeRunExample("fields", "Demo", genesisHashDisplay, 0)
	req := r.request("", src.Revision)
	for _, edit := range [][2]string{
		{"\"previous\":\"\",", ""}, {"\"previous\":", "\"Previous\":"}, {"\"from\":0", "\"from\":null"}, {"\"from\":0", "\"from\":0,\"from\":0"},
		{"\"height\":0", "\"height\":1"}, {"\"head\":", "\"other\":"}, {"\"runtime\":", "\"attribute\":0,\"runtime\":"},
		{"\"fields\"", "\"unknown\""}, {"\"table-scan/1\"", "\"table-scan/0\""}, {"\"summary\":{}", "\"summary\":null"},
		{"\"Demo\"", "\"\""}, {"\"Demo\"", fmt.Sprintf("%q", strings.Repeat("🟡", 81))}, {"\"Demo\"", "\"\\ud800\""},
		{"\"code\":", "\"code\":true,\"code\":"}, {"\"rows\":", "\"rows\":[],\"rows\":"},
	} {
		body := strings.Replace(req, edit[0], edit[1], 1)
		if body == req {
			t.Fatal("ineffective test mutation", edit)
		}
		runCall(t, h, tableRunsRoute, body, 400)
	}
	for _, q := range []string{"id=../../settings", "revision=bad", "id=" + src.Revision, "id=" + src.Revision + "&revision=" + src.Revision + "&revision=" + src.Revision} {
		runCall(t, h, tableRunsRoute+"?"+q, "", 400)
	}
	local := httptest.NewRequest("POST", "http://127.0.0.1:9090"+tableRunsRoute, strings.NewReader(req))
	local.RemoteAddr = "127.0.0.1:50000"
	local.Header.Set("Origin", "http://127.0.0.1:9090")
	local.Header.Set("Content-Type", "application/json")
	local.ContentLength = tableRunRequestBytes + 1
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, local)
	if recorder.Code != 413 {
		t.Fatal("request size", recorder.Code)
	}
	local.Header.Set("Origin", "https://example.invalid")
	recorder = httptest.NewRecorder()
	h.ServeHTTP(recorder, local)
	if recorder.Code != 403 {
		t.Fatal("cross-origin accepted", recorder.Code)
	}
	if len(runList(t, h)) != 0 {
		t.Fatal("bad request committed a calculation")
	}
	r.values = strings.Replace(r.values, "é <>& 😃", strings.Repeat("x", 1<<20), 1)
	saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
	if got := runCall(t, h, saved.route(), "", 200); string(got.Values) != r.values {
		t.Fatal("large values lost at outer request limit")
	}
}
func TestTableRunsOfflineFolder(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	if _, err := setGatewayIndexFolder(a.dataDir, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	r := makeRunExample("project", "Empty", genesisHashDisplay, 0)
	r.values = fmt.Sprintf("{\"tables\":{\"records\":[]},\"head\":{\"height\":0,\"block_hash\":%q},\"summary\":{}}", genesisHashDisplay)
	saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
	source, err := a.bitcoinFieldPath()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if _, err = setGatewayIndexFolder(a.dataDir, t.TempDir()); err == nil {
		t.Fatal("calculation storage became detached")
	}
	root, err := gatewayIndexRoot(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	offline := root + "-offline"
	if err = os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	runCall(t, h, saved.route(), "", 503)
	runCall(t, h, tableRunsRoute, r.request(saved.Revision, src.Revision), 503)
	if err = os.Rename(offline, root); err != nil {
		t.Fatal(err)
	}
	if got := runCall(t, h, saved.route(), "", 200); got.State != "unavailable" {
		t.Fatal("incorrectly trusted missing Bitcoin source", got)
	}
}
