package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"./internal/updateapply"
)

// Captured from scan:checkpoint for table-state-distribution.json on the
// two public headers. Bind the worker image to this scratch source revision.
const checkpointDistribution = "d293f4a0bf5a171433b3ca6de64d30b68eaea6e954d0c25549295e930928223b"

func checkpointSample(src tableSegmentStatus, height int) []byte {
	head := func(n int, hash, prev string) string {
		return fmt.Sprintf(`{"height":%d,"block_hash":%q,"previous_hash":%q,"recipe_revision":%q}`, n, hash, prev, checkpointDistribution)
	}
	meta := func(tip string) string {
		return fmt.Sprintf(`{"format":"gateway.table-state-checkpoint/1","revision":%q,"head":%s}`, src.Revision, tip) + "\n"
	}
	first := head(0, src.FromHash, strings.Repeat("0", 64))
	if height == 0 {
		return []byte(meta(first) + fmt.Sprintf(`["anchors",1]
["[0]",%s]
["distribution",0]
["undo",1]
["anchors","[0]"]
`, first))
	}
	last := head(1, src.ToHash, src.FromHash)
	return []byte(meta(last) + fmt.Sprintf(`["anchors",2]
["[0]",%s]
["[1]",%s]
["distribution",1]
["[1,0]",{"height":1,"block_hash":%q,"range_index":0,"event":"allocation","total":"1","destination":0,"source_offset":"0","offset":"0","length":"1","source_step":1}]
["undo",1]
["anchors","[0]"]
["undo",2]
["distribution","[1,0]"]
["anchors","[1]"]
`, first, last, src.ToHash))
}

func checkpointFixture(t *testing.T) (*app, http.Handler, tableSegmentStatus) {
	t.Helper()
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	state := createSegment(t, h, 0, 1, []string{"header"})
	for range 2 {
		state = segmentCall(t, h, segmentLimit(state, 1), 200)
	}
	if state.State != "ready" || state.Checked != 2 {
		t.Fatal(state)
	}
	return a, h, state
}

func checkpointRequest(src tableSegmentStatus, version string, image []byte) *http.Request {
	q := tableCheckpointRoute + "?source_id=" + src.ID + "&source_revision=" + src.Revision + "&recipe=" + checkpointDistribution
	method := "GET"
	if image != nil {
		method = "POST"
		q += fmt.Sprintf("&previous=%s&checksum=%x", version, sha256.Sum256(image))
	} else if version != "" {
		q += "&version=" + version
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:9090"+q, bytes.NewReader(image))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Origin", "http://127.0.0.1:9090")
	if image != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	return req
}

func checkpointResponse(t *testing.T, h http.Handler, req *http.Request, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%s expected %d got %d %.240s", req.Method, code, w.Code, w.Body.String())
	}
	return w
}

func checkpointInfo(t *testing.T, h http.Handler, src tableSegmentStatus, version string, image []byte) tableCheckpointInfo {
	t.Helper()
	w := checkpointResponse(t, h, checkpointRequest(src, version, image), 200)
	var info tableCheckpointInfo
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if image != nil {
		checksum := fmt.Sprintf("%x", sha256.Sum256(image))
		if info.State != "ready" || info.Bytes != len(image) || info.Checksum != checksum || !recipeStoreHashValid(info.Version) {
			t.Fatalf("wrong checkpoint receipt %+v", info)
		}
	}
	return info
}

func checkpointRead(t *testing.T, h http.Handler, src tableSegmentStatus, version string, want []byte) {
	t.Helper()
	w := checkpointResponse(t, h, checkpointRequest(src, version, nil), 200)
	if w.Header().Get("Content-Type") != "application/octet-stream" || !bytes.Equal(w.Body.Bytes(), want) {
		t.Fatal("checkpoint bytes changed")
	}
}

func TestTableCheckpointColdRestart(t *testing.T) {
	a, h, src := checkpointFixture(t)
	if empty := checkpointInfo(t, h, src, "", nil); empty.State != "none" || empty.Version != "none" {
		t.Fatal(empty)
	}
	img := checkpointSample(src, 1)
	saved := checkpointInfo(t, h, src, "none", img)
	var head tableCheckpointTip
	if json.Unmarshal(saved.Head, &head) != nil || head.Height == nil || *head.Height != 1 || head.BlockHash != src.ToHash ||
		head.Previous != src.FromHash || head.Rules != checkpointDistribution {
		t.Fatalf("wrong tip %s", saved.Head)
	}
	cold := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	h = indexInterfaceHandler(cold)
	checkpointResponse(t, h, checkpointRequest(src, "", nil), 409)
	segmentCall(t, h, src.step("resume"), 200)
	checkpointResponse(t, h, checkpointRequest(src, saved.Version, nil), 409)
	if rechecked := segmentCall(t, h, src.step("resume"), 200); rechecked.State != "ready" {
		t.Fatal(rechecked)
	}
	if info := checkpointInfo(t, h, src, "", nil); info.Version != saved.Version || info.Checksum != saved.Checksum || !bytes.Equal(info.Head, saved.Head) {
		t.Fatal(info)
	}
	checkpointRead(t, h, src, saved.Version, img)

	// The tip survives. Losing the first verified source segment still blocks
	// both reading the saved checkpoint and writing the same image again.
	pin, err := cold.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	meta, err := pin.readHead(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	file := fixtureBlob(t, pin, meta.Tail[0].Hash).path
	if rel, err := filepath.Rel(cold.dataDir, file); err != nil || !filepath.IsLocal(rel) || updateapply.CheckPath(file) != nil {
		t.Fatal("unsafe fixture path", file)
	}
	if err = os.Truncate(file, 1); err != nil {
		t.Fatal(err)
	}
	checkpointResponse(t, h, checkpointRequest(src, saved.Version, nil), 409)
	checkpointResponse(t, h, checkpointRequest(src, saved.Version, img), 409)
}

func TestTableCheckpointTwoWriters(t *testing.T) {
	a, h, src := checkpointFixture(t)
	other := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for range 2 {
		segmentCall(t, other, src.step("resume"), 200)
	}
	img := checkpointSample(src, 0)
	barrier := make(chan struct{})
	replies := make(chan int, 2)
	for _, handler := range []http.Handler{h, other} {
		go func() {
			req := checkpointRequest(src, "none", img)
			w := httptest.NewRecorder()
			<-barrier
			handler.ServeHTTP(w, req)
			replies <- w.Code
		}()
	}
	close(barrier)
	if one, two := <-replies, <-replies; !((one == 200 && two == 409) || (one == 409 && two == 200)) {
		t.Fatalf("writers got %d and %d", one, two)
	}
	first := checkpointInfo(t, h, src, "", nil)
	later := checkpointSample(src, 1)
	next := checkpointInfo(t, other, src, first.Version, later)
	if next.Version == first.Version {
		t.Fatal("checkpoint version unchanged after advancing")
	}
	checkpointResponse(t, h, checkpointRequest(src, first.Version, nil), 409)
	checkpointResponse(t, h, checkpointRequest(src, first.Version, later), 409)
	checkpointResponse(t, h, checkpointRequest(src, next.Version, img), 409)
	changed := bytes.Replace(later, []byte("allocation"), []byte("different"), 1)
	checkpointResponse(t, h, checkpointRequest(src, next.Version, changed), 409)
	if again := checkpointInfo(t, h, src, next.Version, later); again.Version != next.Version {
		t.Fatal("same image changed version")
	}
	checkpointRead(t, h, src, next.Version, later)
}

func TestTableCheckpointIntegrity(t *testing.T) {
	a, h, src := checkpointFixture(t)
	img := checkpointSample(src, 1)
	replace := func(old, value string) []byte { return bytes.Replace(img, []byte(old), []byte(value), 1) }
	wrong := strings.Repeat("f", 64)
	for _, data := range [][]byte{replace(src.Revision, wrong), replace(checkpointDistribution, wrong), img[:len(img)-1], replace(`["anchors",2]`, `["anchors",]`)} {
		checkpointResponse(t, h, checkpointRequest(src, "none", data), 400)
	}
	for _, data := range [][]byte{replace(src.ToHash, wrong), replace(src.FromHash, wrong), replace(`"height":1`, `"height":2`),
		bytes.Replace(checkpointSample(src, 0), []byte(strings.Repeat("0", 64)), []byte(wrong), 1)} {
		checkpointResponse(t, h, checkpointRequest(src, "none", data), 409)
	}
	for _, query := range []string{"&recipe=" + wrong, "&version=../bad", "&unexpected=true"} {
		req := checkpointRequest(src, "", nil)
		req.URL.RawQuery += query
		checkpointResponse(t, h, req, 400)
	}
	missing := src
	missing.Revision = wrong
	checkpointResponse(t, h, checkpointRequest(missing, "none", checkpointSample(missing, 1)), 409)
	missing = src
	missing.ID = wrong
	checkpointResponse(t, h, checkpointRequest(missing, "", nil), 409)
	missing.ID = "../invalid"
	checkpointResponse(t, h, checkpointRequest(missing, "", nil), 400)
	later := createSegment(t, h, 1, 1, []string{"header"})
	later = segmentCall(t, h, later.step("advance"), 200)
	checkpointResponse(t, h, checkpointRequest(later, "", nil), 409)
	bad := checkpointRequest(src, "none", img)
	q := bad.URL.Query()
	q.Set("checksum", wrong)
	bad.URL.RawQuery = q.Encode()
	checkpointResponse(t, h, bad, 400)

	saved := checkpointInfo(t, h, src, "none", img)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	key := tableCheckpointKey{src.ID, src.Revision, checkpointDistribution}
	file := filepath.Join(pin.segmentsDir(), "checkpoints", key.name()+".checkpoint")
	if rel, err := filepath.Rel(a.dataDir, file); err != nil || !filepath.IsLocal(rel) || updateapply.CheckPath(file) != nil {
		t.Fatal("unsafe fixture path", file)
	}
	raw, err := os.ReadFile(file)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != saved.Version {
		t.Fatal("wrong disk identity", err)
	}
	// Preserve length and valid JSON, changing only one result.
	altered := bytes.Replace(raw, []byte(`"length":"1"`), []byte(`"length":"2"`), 1)
	if bytes.Equal(altered, raw) {
		t.Fatal("test failed to change an output")
	}
	if err = os.WriteFile(file, altered, 0600); err != nil {
		t.Fatal(err)
	}
	damaged := checkpointInfo(t, h, src, "", nil)
	if damaged.State != "damaged" || damaged.Head != nil || damaged.Version == saved.Version || damaged.Checksum != "" {
		t.Fatal(damaged)
	}
	checkpointResponse(t, h, checkpointRequest(src, damaged.Version, nil), 409)
	checkpointResponse(t, h, checkpointRequest(src, saved.Version, img), 409)
	restored := checkpointInfo(t, h, src, damaged.Version, img)
	if restored.Version != saved.Version {
		t.Fatal("repaired image changed")
	}
	checkpointRead(t, h, src, restored.Version, img)
}

type interruptedCheckpointReader struct{}

func (interruptedCheckpointReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestTableCheckpointLimitsAndInterruption(t *testing.T) {
	_, h, src := checkpointFixture(t)
	img := checkpointSample(src, 0)
	for _, image := range [][]byte{nil, img} {
		remote := checkpointRequest(src, "none", image)
		remote.RemoteAddr = "192.0.2.1:50001"
		checkpointResponse(t, h, remote, 403)
		cross := checkpointRequest(src, "none", image)
		cross.Header.Set("Sec-Fetch-Site", "cross-site")
		checkpointResponse(t, h, cross, 403)
	}
	badType := checkpointRequest(src, "none", img)
	badType.Header.Set("Content-Type", "application/json")
	checkpointResponse(t, h, badType, 415)
	tooLarge := checkpointRequest(src, "none", img)
	tooLarge.ContentLength = tableCheckpointLimit + 1
	checkpointResponse(t, h, tooLarge, 413)
	// Preserve a legal JSON row above the default one MiB management cap.
	large := append(bytes.Clone(img[:len(img)-1]), bytes.Repeat([]byte(" "), 1<<20)...)
	large = append(large, '\n')
	saved := checkpointInfo(t, h, src, "none", large)
	next := checkpointSample(src, 1)
	interrupted := checkpointRequest(src, saved.Version, next)
	interrupted.Body = io.NopCloser(io.MultiReader(bytes.NewReader(next[:len(next)/2]), interruptedCheckpointReader{}))
	checkpointResponse(t, h, interrupted, 400)
	checkpointRead(t, h, src, saved.Version, large)
}
