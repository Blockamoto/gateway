package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func segmentCall(t testing.TB, h http.Handler, input string, code int) tableSegmentStatus {
	t.Helper()
	method, route := "POST", tableSegmentsRoute
	if strings.HasPrefix(input, "?") {
		method = "GET"
		route += input
		input = ""
	}
	response := indexInterfaceCall(h, method, route, input)
	if response.Code != code || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected %d got %d %.600s", code, response.Code, response.Body.String())
	}
	var result tableSegmentStatus
	if code == 200 && (json.Unmarshal(response.Body.Bytes(), &result) != nil || !recipeStoreHashValid(result.ID) || !recipeStoreHashValid(result.Revision) || result.State == "") {
		t.Fatalf("invalid segment result %.600s", response.Body.String())
	}
	return result
}
func (r tableSegmentStatus) step(action string) string {
	return fmt.Sprintf("{\"action\":%q,\"id\":%q,\"previous\":%q}", action, r.ID, r.Revision)
}
func (r tableSegmentStatus) page(chunk int) string {
	return fmt.Sprintf("%s?id=%s&revision=%s&chunk=%d", tableSegmentsRoute, r.ID, r.Revision, chunk)
}
func createSegment(t testing.TB, h http.Handler, from, to int, fields []string) tableSegmentStatus {
	body, _ := json.Marshal(map[string]any{"action": "create", "from": from, "to": to, "fields": fields})
	return segmentCall(t, h, string(body), 200)
}
func TestTableSegmentsGapRestartAndDamage(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	start := createSegment(t, h, 0, 1, bitcoinFieldNames)
	if start.State != "active" || start.Next != 0 || start.Segments != 0 || start.Through != -1 {
		t.Fatal(start)
	}
	first := segmentCall(t, h, start.step("advance"), 200)
	if first.State != "blocked" || first.Next != 1 || first.Segments != 1 || first.Through != 0 || first.VerifiedThrough != 0 {
		t.Fatal(first)
	}
	segmentCall(t, h, start.step("advance"), 409)
	same := segmentCall(t, h, first.step("advance"), 200)
	if same.State != "blocked" || same.Revision != first.Revision {
		t.Fatal(same)
	}
	if err := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", genesisHashDisplay+".block")); err != nil {
		t.Fatal(err)
	}
	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	h = indexInterfaceHandler(b)
	status := createSegment(t, h, 0, 1, bitcoinFieldNames)
	if status.State != "resume" || status.Revision != first.Revision || status.VerifiedThrough != -1 {
		t.Fatal(status)
	}
	segmentCall(t, h, status.step("advance"), 409)
	status = segmentCall(t, h, status.step("resume"), 200)
	if status.State != "active" || status.VerifiedThrough != 0 {
		t.Fatal(status)
	}
	raw, err := os.ReadFile("experiment-b/fixtures/1.raw")
	if err != nil {
		t.Fatal(err)
	}
	installTableBody(t, b, raw)
	status = segmentCall(t, h, status.step("advance"), 200)
	if status.State != "ready" || status.Through != 1 || status.Segments != 2 || status.Bytes <= first.Bytes {
		t.Fatal(status)
	}
	if got := indexInterfaceCall(h, "GET", first.page(0), ""); got.Code != 409 {
		t.Fatal("stale chunk served")
	}
	for i := 0; i < 2; i++ {
		got := indexInterfaceCall(h, "GET", status.page(i)+"&scope=outputs&limit=1", "")
		var result bitcoinFieldResult
		if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &result) != nil || result.Revision != status.Revision || len(result.Rows) != 1 ||
			result.Rows[0]["height"] != float64(i) || result.Rows[0]["value_sats"] != float64(5000000000) {
			t.Fatalf("chunk %d %d %.600s", i, got.Code, got.Body.String())
		}
	}
	pin, err := b.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(status.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := pin.segmentBlobPath(head.Tail[0].Hash)
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	broken := bytes.Clone(saved)
	broken[len(broken)/2] ^= 1
	if err = os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if got := indexInterfaceCall(h, "GET", status.page(0), ""); got.Code != 409 {
		t.Fatal("damaged row returned")
	}
	if bad := segmentCall(t, h, status.step("resume"), 200); bad.State != "damaged" || bad.VerifiedThrough != -1 {
		t.Fatal(bad)
	}
	if err = os.WriteFile(path, saved, 0600); err != nil {
		t.Fatal(err)
	}
	if s := segmentCall(t, h, status.step("resume"), 200); s.State != "resume" || s.VerifiedThrough != 0 {
		t.Fatal(s)
	}
	if s := segmentCall(t, h, status.step("resume"), 200); s.State != "ready" || s.Checked != 2 {
		t.Fatal(s)
	}
	if _, err = setGatewayIndexFolder(a.dataDir, t.TempDir()); err == nil {
		t.Fatal("detached folder")
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.State != "empty" {
		t.Fatal("primary source changed")
	}
}
func TestTableSegmentsByteLimitAndFork(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	service := newTableSegments(a)
	single, err := a.collectBitcoinFields(context.Background(), newBitcoinFieldMeta(0, 0, 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	service.budget = single.size()
	h := http.HandlerFunc(service.handle)
	status := createSegment(t, h, 0, 2, []string{"header"})
	for i := 0; i < 3; i++ {
		status = segmentCall(t, h, status.step("advance"), 200)
		if status.Through != int64(i) || status.Checked != i+1 || status.Segments != i+1 {
			t.Fatal(status)
		}
	}
	if status.State != "ready" {
		t.Fatal(status)
	}
	fork := bytes.Clone(headers)
	fork[100] ^= 1
	if err = os.WriteFile(a.headersPath, fork, 0600); err != nil {
		t.Fatal(err)
	}
	if got := indexInterfaceCall(h, "GET", status.page(1), ""); got.Code != 409 {
		t.Fatal("forked middle chunk returned")
	}
	if s := segmentCall(t, h, status.step("resume"), 200); s.VerifiedThrough != 0 {
		t.Fatal(s)
	}
	if s := segmentCall(t, h, status.step("resume"), 200); s.State != "stale" {
		t.Fatal(s)
	}
	fork[200] ^= 1
	if err = os.WriteFile(a.headersPath, fork, 0600); err != nil {
		t.Fatal(err)
	}
	if s := segmentCall(t, h, "?id="+status.ID, 200); s.State != "stale" {
		t.Fatal(s)
	}
	segmentCall(t, h, status.step("advance"), 409)
	if err = os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	if s := segmentCall(t, h, "?id="+status.ID, 200); s.State != "resume" {
		t.Fatal(s)
	}
}
func TestTableSegmentsLongHeaders(t *testing.T) {
	source := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if source == "" {
		t.Skip("set GATEWAY_TABLE_TEST_HEADERS for the longer chain test")
	}
	a, _, _ := tableHashFixture(t)
	testBitcoinHeaders(t, a, source, 1029)
	h := indexInterfaceHandler(a)
	status := createSegment(t, h, 0, 1029, []string{"header"})
	for _, through := range []int64{511, 1023, 1029} {
		status = segmentCall(t, h, status.step("advance"), 200)
		if status.Through != through || status.VerifiedThrough != through {
			t.Fatal(status)
		}
	}
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for _, through := range []int64{511, 1023, 1029} {
		status = segmentCall(t, h, status.step("resume"), 200)
		if status.VerifiedThrough != through {
			t.Fatal(status)
		}
	}
	if status.State != "ready" {
		t.Fatal(status)
	}
	t.Logf("%d headers, %d independently checked chunks, %d saved bytes", status.Next, status.Segments, status.Bytes)
}

func TestTableStoreInterruptedWrites(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	path, err := a.tableHashPath()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err = pin.save(ctx, path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("storage interrupted")
	if err = pin.publish(ctx, path, 8, func(w io.Writer) error { _, _ = io.WriteString(w, "partial"); return fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if err = pin.publish(ctx, path, 8, func(w io.Writer) error { _, _ = io.WriteString(w, "short"); return nil }); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if free, e := tableAvailableSpace(filepath.Dir(path)); e != nil {
		t.Fatal(e)
	} else if free < math.MaxInt64 {
		if err = pin.publish(ctx, path, math.MaxInt64, func(w io.Writer) error { t.Fatal("disk preflight skipped"); return nil }); err == nil {
			t.Fatal("large write accepted")
		}
	}
	if err = pin.publish(ctx, path, 3, func(w io.Writer) error { _, _ = io.WriteString(w, "new"); cancel(); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old" {
		t.Fatal(err, string(data))
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatal("temporary files remain", err)
	}
	ctx = context.Background()
	if err = pin.save(ctx, filepath.Join(a.dataDir, "escape.bin"), data); err == nil {
		t.Fatal("outside destination")
	}
	offline := a.dataDir + "-offline"
	if err = os.Rename(a.dataDir, offline); err != nil {
		t.Fatal(err)
	}
	if err = pin.save(ctx, path, data); err == nil {
		t.Fatal("missing folder recreated")
	}
	if err = os.Mkdir(a.dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = pin.save(ctx, path, data); err == nil {
		t.Fatal("new directory mistaken for old root")
	}
	if err = os.Remove(a.dataDir); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(offline, a.dataDir); err != nil {
		t.Fatal(err)
	}
}
func TestTableStoreLocalOnly(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	for _, path := range []string{bitcoinFieldRoute, tableRunsRoute, tableHashesRoute, tableSegmentsRoute} {
		for _, m := range []string{"GET", "POST"} {
			for _, kind := range []string{"remote", "foreign", "cross-site", "duplicate", "forwarded", "scheme", "proxy", "same-site"} {
				r := httptest.NewRequest(m, "http://127.0.0.1:9090"+path, strings.NewReader("{}"))
				r.RemoteAddr = "127.0.0.1:9091"
				r.Header.Set("Origin", "http://127.0.0.1:9090")
				r.Header.Set("Content-Type", "application/json")
				switch kind {
				case "remote":
					r.RemoteAddr = "192.0.2.15:9031"
				case "foreign":
					r.Host = "example.invalid"
				case "duplicate":
					r.Header.Add("Origin", "http://example.invalid")
				case "forwarded":
					r.Header.Set("Forwarded", "for=192.0.2.14")
				case "proxy":
					r.Header.Set("X-Forwarded-For", "192.0.2.15, 127.0.0.1")
				case "scheme":
					r.Header.Set("Origin", "https://127.0.0.1:9090")
				default:
					r.Header.Set("Sec-Fetch-Site", kind)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				if rec.Code != 403 {
					t.Fatalf("%s %s %s got %d", m, path, kind, rec.Code)
				}
			}
		}
	}
}

func TestTableSegmentsSavedPages(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, 0, tableSegmentPageSize, genesisHashDisplay, genesisHashDisplay, 1}
	head := tableSegmentHead{Plan: plan, Through: tableSegmentPageSize - 2, Bytes: tableSegmentPageSize - 1, Tip: genesisHashDisplay}
	for i := int64(0); i < tableSegmentPageSize-1; i++ {
		head.Tail = append(head.Tail, tableSegmentRef{i, i, genesisHashDisplay, 1, ""})
	}
	fill := &bitcoinFieldSet{meta: newBitcoinFieldMeta(tableSegmentPageSize-1, tableSegmentPageSize-1, 1), headers: []bitcoinHeaderRecord{{}}}
	if err = head.append(context.Background(), pin, fill, []byte{1}); err != nil {
		t.Fatal(err)
	}
	actual, err := pin.readHead(plan.id())
	if err != nil || len(actual.Pages) != 1 || len(actual.Tail) != 0 || actual.segments() != tableSegmentPageSize {
		t.Fatal(err)
	}
	for _, i := range []int{0, 127, tableSegmentPageSize - 1} {
		ref, err := actual.ref(pin, i)
		if err != nil || ref.From != int64(i) || ref.To != int64(i) {
			t.Fatal(i, ref, err)
		}
	}
	path := pin.segmentBlobPath(actual.Pages[0])
	if err = os.WriteFile(path, []byte("wrong page"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = actual.ref(pin, 0); !errors.Is(err, errTableSegmentDamage) {
		t.Fatal(err)
	}
}
func TestTableSegmentsInvalidRequests(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	for _, bad := range []string{
		"{\"action\":\"create\",\"from\":0,\"to\":2,\"fields\":[\"inputs\"]}",
		"{\"action\":\"create\",\"from\":0,\"to\":2,\"fields\":[\"header\"],\"id\":\"\"}",
		"{\"action\":\"create\",\"from\":0,\"to\":2,\"fields\":[\"header\"],\"from\":1}",
		"{\"action\":\"advance\",\"id\":\"../../other.head\",\"previous\":\"\"}",
		"{\"action\":\"resume\",\"previous\":\"\"}",
		"{\"action\":\"unknown\"}",
		"?id=../../other",
	} {
		segmentCall(t, h, bad, 400)
	}
	status := createSegment(t, h, 0, 1, []string{"header"})
	if got := indexInterfaceCall(h, "GET", tableSegmentsRoute, ""); got.Code != 200 || !strings.Contains(got.Body.String(), status.ID) {
		t.Fatal("missing run")
	}
	segmentCall(t, h, "?id="+status.ID+"&chunk=0", 400)
	badHash := fmt.Sprintf("{\"action\":\"create\",\"from\":0,\"to\":1,\"fields\":[\"header\"],\"to_hash\":%q}", genesisHashDisplay)
	segmentCall(t, h, badHash, 409)
	status = segmentCall(t, h, status.step("advance"), 200)
	if got := indexInterfaceCall(h, "GET", status.page(0)+"&scope=transactions", ""); got.Code != 400 {
		t.Fatal("unexpected implicit field")
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	name := pin.segmentHeadPath(status.ID)
	if err = os.WriteFile(name, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	segmentCall(t, h, status.step("advance"), 503)
	if data, err := os.ReadFile(name); err != nil || string(data) != "damaged" {
		t.Fatal("damaged index replaced", err)
	}
}

func TestTableSegmentsSliceIndependentSources(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	segments := createSegment(t, h, 0, 2, []string{"header"})
	segments = segmentCall(t, h, segments.step("advance"), 200)
	for _, path := range []string{bitcoinFieldRoute + "?revision=" + primary.Revision, segments.page(0)} {
		for _, bad := range []string{
			"scope=header&from=0", "scope=header&to=1", "scope=header&from=0&to=3",
			"scope=header&from=0&to=1&height=0", "scope=header&from=0&to=1&txid=" + genesisHashDisplay,
			"scope=header&from=0&to=1&from=0", "scope=header&from=1&to=0", "from=0&to=1",
		} {
			if got := indexInterfaceCall(h, "GET", path+"&"+bad, ""); got.Code != 400 {
				t.Fatalf("invalid filters accepted %s %d", bad, got.Code)
			}
		}
		for i := 0; i < 2; i++ {
			got := indexInterfaceCall(h, "GET", path+fmt.Sprintf("&scope=header&from=1&to=2&limit=1&offset=%d", i), "")
			var result bitcoinFieldResult
			if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &result) != nil || result.Total != 2 || len(result.Rows) != 1 ||
				result.Rows[0]["height"] != float64(i+1) || result.Counts["header"] != 3 || len(result.Coverage) != 1 || result.Coverage[0] != (bitcoinSpan{0, 2}) ||
				result.From != 0 || result.To != 2 || result.Next != 1-i {
				t.Fatalf("incorrect subrange %.600s", got.Body.String())
			}
		}
	}
	for _, path := range []string{
		bitcoinFieldRoute + "?revision=" + segments.Revision,
		strings.Replace(segments.page(0), segments.Revision, primary.Revision, 1),
	} {
		if got := indexInterfaceCall(h, "GET", path+"&scope=header&from=1&to=1", ""); got.Code != 409 {
			t.Fatal("mixed source revisions")
		}
	}
}
