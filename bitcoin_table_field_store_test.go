package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const tableHashesRoute = "/api/v1/table/block-hashes"

// Use the first three contiguous rows of the independent release fixture.
// No blockchain fetch, body, recipe registry or running job is necessary.
func tableHashFixture(t testing.TB) (*app, []byte, tableHashRequest) {
	t.Helper()
	data, err := os.ReadFile("testdata/table-header-reference-079.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref struct {
		Reference struct{ Formula string }
		Rows      []struct {
			Height int64
			Header string `json:"header_hex"`
			Hash   string `json:"block_hash"`
		}
	}
	if err = json.Unmarshal(data, &ref); err != nil || len(ref.Rows) < 3 {
		t.Fatal("fixture", err)
	}
	start, end, previous := int64(0), int64(2), ""
	in := tableHashRequest{From: &start, To: &end, Previous: &previous, Source: ref.Reference.Formula, Fingerprint: tableBlockHashSpec().Fingerprint}
	var raw []byte
	for i := 0; i < 3; i++ {
		r := ref.Rows[i]
		b, e := hex.DecodeString(r.Header)
		if e != nil || len(b) != 80 || r.Height != int64(i) {
			t.Fatal("fixture row", i, e)
		}
		raw = append(raw, b...)
		in.Rows = append(in.Rows, tableHashRow{&r.Height, r.Hash})
	}
	root := t.TempDir()
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers.bin")}
	if err = os.WriteFile(a.headersPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return a, raw, in
}

func hashColumnJSON(t testing.TB, in tableHashRequest) string {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkHashColumn(t testing.TB, h http.Handler, in *tableHashRequest, state string) tableHashResponse {
	t.Helper()
	method, body := "GET", ""
	if in != nil {
		method, body = "POST", hashColumnJSON(t, *in)
	}
	w := indexInterfaceCall(h, method, tableHashesRoute, body)
	var out tableHashResponse
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.State != state || out.Message == "" || out.Rows == nil {
		t.Fatalf("wanted %s, got %d %s", state, w.Code, w.Body.String())
	}
	if state != "ready" && len(out.Rows) != 0 {
		t.Fatal("unverified rows leaked", out)
	}
	if state != "empty" && !recipeStoreHashValid(out.Revision) {
		t.Fatal("missing revision", out)
	}
	return out
}

func TestTableBlockHashesRestart(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	path, err := a.tableHashPath()
	if err != nil {
		t.Fatal(err)
	}
	if got := checkHashColumn(t, h, nil, "empty"); got.Revision != "" || got.Bytes != 0 {
		t.Fatal(got)
	}
	if _, e := os.Stat(filepath.Dir(path)); !os.IsNotExist(e) {
		t.Fatal("read made a directory", e)
	}
	*in.To = 1
	in.Rows = in.Rows[:2]
	saved := checkHashColumn(t, h, &in, "ready")
	if saved.tableFieldSpec != tableBlockHashSpec() || saved.From != 0 || saved.To != 1 || !reflect.DeepEqual(saved.Rows, in.Rows) {
		t.Fatal(saved)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) != saved.Bytes || recipeStoreHash(raw) != saved.Revision {
		t.Fatal("wrong stored revision", err)
	}
	_, values, err := decodeTableField(raw, 32)
	if err != nil || len(values) != 64 || hex.EncodeToString(values) != in.Rows[0].Value+in.Rows[1].Value {
		t.Fatal("unexpected packed bytes", err)
	}
	t.Logf("Saved two independent v0.7.9 hashes in %d bytes", saved.Bytes)

	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	restarted := indexInterfaceHandler(b)
	p := sheetBlocksGET(t, restarted, "order=desc&limit=1&offset=1&formula_data=1")
	if len(p.Rows) != 1 || p.Rows[0].Height != 1 || p.Rows[0].Hash != in.Rows[1].Value {
		t.Fatal("changed position", p)
	}
	if got := checkHashColumn(t, restarted, nil, "ready"); !reflect.DeepEqual(saved, got) {
		t.Fatal(got)
	}
	in.Previous = &saved.Revision
	if got := checkHashColumn(t, restarted, &in, "ready"); !reflect.DeepEqual(saved, got) {
		t.Fatal("repeat changed saved data", got)
	}
	*in.From = 1
	in.Rows = in.Rows[1:]
	changed := checkHashColumn(t, restarted, &in, "ready")
	if changed.From != 1 || changed.To != 1 || changed.Revision == saved.Revision || !reflect.DeepEqual(changed.Rows, in.Rows) {
		t.Fatal(changed)
	}
	if w := indexInterfaceCall(h, "POST", tableHashesRoute, hashColumnJSON(t, in)); w.Code != 409 {
		t.Fatal("stale overwrite", w.Code)
	}
	if got := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(got, changed) {
		t.Fatal("stale write changed saved values")
	}
}

func TestTableBlockHashesRequireCompleteOrderedInput(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	saved := checkHashColumn(t, h, &in, "ready")
	in.Previous = &saved.Revision
	body := hashColumnJSON(t, in)
	invalid := []string{
		"[]", "{}", "null", body + body, strings.Repeat(" ", tableFieldMaxBytes) + body,
		strings.Replace(body, `"from":0,`, "", 1),
		strings.Replace(body, `"from":0`, `"from":-1`, 1),
		strings.Replace(body, `"to":2`, `"to":null`, 1),
		strings.Replace(body, `"to":2`, `"to":4096`, 1),
		strings.Replace(body, `"height":0,`, "", 1),
		strings.Replace(body, `"height":1`, `"height":0`, 1),
		strings.Replace(body, `"height":1`, `"height":2`, 1),
		strings.Replace(body, `"height":1`, `"height":2,"height":1`, 1),
		strings.Replace(body, `"height":1`, `"Height":2,"height":1`, 1),
		strings.Replace(body, `"previous":`, `"previous":"","previous":`, 1),
		strings.Replace(body, `"to":2`, `"to":1`, 1),
		strings.Replace(body, `"from":0`, `"from":0,"path":"elsewhere"`, 1),
		strings.Replace(body, `"previous"`, `"other"`, 1),
		strings.Replace(body, `"previous":"`+saved.Revision+`"`, `"previous":null`, 1),
		strings.Replace(body, in.Fingerprint, strings.Repeat("1", 64), 1),
		strings.Replace(body, in.Source, "Block hash = block_hash", 1),
		strings.Replace(body, in.Rows[1].Value, "", 1),
		strings.Replace(body, in.Rows[1].Value, strings.ToUpper(in.Rows[1].Value), 1),
	}
	for i, b := range invalid {
		w := indexInterfaceCall(h, "POST", tableHashesRoute, b)
		if w.Code != 400 {
			t.Fatalf("bad request %d got %d: %s", i, w.Code, w.Body.String())
		}
	}
	if w := indexInterfaceCall(h, "POST", tableHashesRoute, strings.Replace(body, in.Rows[1].Value, in.Rows[2].Value, 1)); w.Code != 409 || !strings.Contains(w.Body.String(), "height 1") {
		t.Fatal("bad hash accepted", w.Code, w.Body.String())
	}
	for method, code := range map[string]int{"DELETE": 405, "PUT": 405, "PATCH": 405} {
		if w := indexInterfaceCall(h, method, tableHashesRoute, body); w.Code != code {
			t.Fatal(method, w.Code)
		}
	}
	if w := indexInterfaceCall(h, "GET", tableHashesRoute+"?anything=true", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
	for _, test := range []struct {
		origin, content string
		code            int
	}{
		{"https://other.example", "application/json", 403},
		{"http://127.0.0.1:9090", "text/plain", 415},
		{"http://127.0.0.1:9090", "application/jsonx", 415},
	} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:9090"+tableHashesRoute, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:5050"
		r.Header.Set("Origin", test.origin)
		r.Header.Set("Content-Type", test.content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.code {
			t.Fatal(test, w.Code)
		}
	}
	if got := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(got, saved) {
		t.Fatal("bad request changed prior values")
	}
}

func TestTableBlockHashesSelectedHistory(t *testing.T) {
	a, raw, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	original := checkHashColumn(t, h, &in, "ready")
	in.Previous = &original.Revision
	change := func(data []byte) {
		t.Helper()
		if e := os.WriteFile(a.headersPath, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	fail := func(state string) {
		t.Helper()
		if got := checkHashColumn(t, h, nil, state); got.Revision != original.Revision {
			t.Fatal("verification rewrote state", got)
		}
		w := indexInterfaceCall(h, "POST", tableHashesRoute, hashColumnJSON(t, in))
		if w.Code != 409 {
			t.Fatal("expected selected chain refusal", w.Code, w.Body.String())
		}
	}
	// Substituting a middle header leaves both the size and the tip unchanged.
	fork := bytes.Clone(raw)
	copy(fork[80:160], raw[160:240])
	change(fork)
	fail("stale")
	// Even a matching digest is insufficient for an unlinked header.
	same := in.Rows[1].Value
	in.Rows[1].Value = in.Rows[2].Value
	fail("stale")
	in.Rows[1].Value = same
	change(raw[:len(raw)-1])
	fail("unavailable")
	change(raw[:80])
	// A shipped suffix may still make Table navigation possible but has
	// no local header bytes from which the formula can be reproduced.
	for i := 0; i < len(raw); i += 80 {
		hash := hash256(raw[i : i+80])
		a.shippedHashes = append(a.shippedHashes, hash[:]...)
	}
	fail("unavailable")
	change(nil)
	fail("unavailable")
	change(raw)
	if restored := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(restored, original) {
		t.Fatal("chain restoration changed values")
	}
	// A saved subrange also validates the link to its immediate predecessor.
	*in.From = 2
	in.Rows = in.Rows[2:]
	checkHashColumn(t, h, &in, "ready")
	change(fork)
	checkHashColumn(t, h, nil, "unavailable")
}

func TestTableBlockHashesDamageAndRebuild(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	saved := checkHashColumn(t, h, &in, "ready")
	path, err := a.tableHashPath()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, values, err := decodeTableField(original, 32)
	if err != nil {
		t.Fatal(err)
	}
	run := func(raw []byte, state string) {
		t.Helper()
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		bad := checkHashColumn(t, h, nil, state)
		if bad.Revision == saved.Revision || bad.Revision != recipeStoreHash(raw) {
			t.Fatal("changed file has invalid revision")
		}
		in.Previous = &saved.Revision
		w := indexInterfaceCall(h, "POST", tableHashesRoute, hashColumnJSON(t, in))
		if w.Code != 409 {
			t.Fatal("stale writer replaced damaged data")
		}
		if b, e := os.ReadFile(path); e != nil || !bytes.Equal(b, raw) {
			t.Fatal("implicit repair", e)
		}
		in.Previous = &bad.Revision
		if got := checkHashColumn(t, h, &in, "ready"); !reflect.DeepEqual(got, saved) {
			t.Fatal("rebuild failed", got)
		}
	}
	tampered := bytes.Clone(original)
	tampered[len(tampered)-80] ^= 1
	run(tampered, "damaged")
	run(original[:len(original)-1], "damaged")
	run(nil, "damaged")
	encode := func(d tableFieldRange, b []byte) []byte {
		t.Helper()
		encoded, e := encodeTableField(d, b)
		if e != nil {
			t.Fatal(e)
		}
		return encoded
	}
	run(encode(d, values[:64]), "damaged")
	// Valid checksum, wrong bytes.
	wrong := bytes.Clone(values)
	wrong[32] ^= 1
	run(encode(d, wrong), "stale")
	for _, edit := range []func(*tableFieldRange){
		func(s *tableFieldRange) { s.Fingerprint = strings.Repeat("a", 64) },
		// An old file can contain the right hashes and a valid checksum, yet
		// predate dependency-aware fingerprints. Do not claim it as current.
		func(s *tableFieldRange) {
			s.Fingerprint = "53f90fcb63e1a83b3dc0e97994de7ef08a912c23ee299f514589e18b7fe6b155"
		},
		func(s *tableFieldRange) { s.Network = "other" },
		func(s *tableFieldRange) { s.Source = "Block hash = block_hash" },
		func(s *tableFieldRange) { s.Runtime = "older-runtime" },
		func(s *tableFieldRange) { s.Expressions = "older-expressions" },
	} {
		other := d
		edit(&other)
		run(encode(other, values), "stale")
	}
}

func TestTableBlockHashesOfflineFolder(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	choice := t.TempDir()
	if _, e := setGatewayIndexFolder(a.dataDir, choice); e != nil {
		t.Fatal(e)
	}
	dir, e := gatewayIndexRoot(a.dataDir)
	if e != nil || filepath.Dir(dir) != choice {
		t.Fatal("index selection", dir, e)
	}
	before := checkHashColumn(t, h, &in, "ready")
	if _, e := os.Stat(filepath.Join(dir, "recipe-workbench", tableFieldDirectory, "block-hash.bin")); e != nil {
		t.Fatal("index location", e)
	}
	if _, e := setGatewayIndexFolder(a.dataDir, t.TempDir()); e == nil {
		t.Fatal("lost access to existing saved data")
	}
	offline := dir + "-offline"
	if e = os.Rename(dir, offline); e != nil {
		t.Fatal(e)
	}
	for _, method := range []string{"GET", "POST"} {
		body := ""
		if method == "POST" {
			body = hashColumnJSON(t, in)
		}
		w := indexInterfaceCall(h, method, tableHashesRoute, body)
		if w.Code != 503 {
			t.Fatal("offline folder appeared available", method, w.Code, w.Body.String())
		}
	}
	if e = os.Rename(offline, dir); e != nil {
		t.Fatal(e)
	}
	if got := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(got, before) {
		t.Fatal("reconnected index changed")
	}
}

func TestTableBlockHashesCompareAndReplace(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	before := checkHashColumn(t, h, &in, "ready")
	in.Previous = &before.Revision
	*in.To = 0
	in.Rows = in.Rows[:1]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := a.tableBlockHashes(ctx, &in); err == nil {
		t.Fatal("published after cancellation")
	}
	if got := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(got, before) {
		t.Fatal("cancellation lost data")
	}
	codes := make(chan int, 2)
	body := hashColumnJSON(t, in)
	for i := 0; i < 2; i++ {
		go func() { codes <- indexInterfaceCall(h, "POST", tableHashesRoute, body).Code }()
	}
	first, second := <-codes, <-codes
	if !(first == 200 && second == 409 || first == 409 && second == 200) {
		t.Fatal("competing writes", first, second)
	}
	if got := checkHashColumn(t, h, nil, "ready"); !reflect.DeepEqual(got.Rows, in.Rows) {
		t.Fatal("winning revision disappeared")
	}
}

// A fresh app and GET on each iteration, including chain checks, JSON and
// response decoding. Supply a Genesis-first local file for the upper bound.
// Only its first 4,096 headers are copied into a disposable profile.
func BenchmarkTableBlockHashesReopen(b *testing.B) {
	reopen := func(b *testing.B, a *app, in tableHashRequest) {
		saved := checkHashColumn(b, indexInterfaceHandler(a), &in, "ready")
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			h := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			got := checkHashColumn(b, h, nil, "ready")
			if len(got.Rows) != len(in.Rows) || got.Revision != saved.Revision {
				b.Fatal("wrong saved result")
			}
		}
		b.ReportMetric(float64(saved.Bytes), "bytes-on-disk")
	}
	b.Run("two", func(b *testing.B) {
		a, _, in := tableHashFixture(b)
		*in.To = 1
		in.Rows = in.Rows[:2]
		reopen(b, a, in)
	})
	if source := os.Getenv("GATEWAY_BENCH_HEADERS"); source != "" {
		b.Run("4096", func(b *testing.B) {
			a, _, in := tableHashFixture(b)
			file, err := os.Open(source)
			if err != nil {
				b.Fatal(err)
			}
			defer file.Close()
			raw := make([]byte, 80*tableFieldMaxRows)
			if _, err = io.ReadFull(file, raw); err != nil {
				b.Fatal(err)
			}
			if err = os.WriteFile(a.headersPath, raw, 0600); err != nil {
				b.Fatal(err)
			}
			*in.To = tableFieldMaxRows - 1
			in.Rows = nil
			for i := 0; i < tableFieldMaxRows; i++ {
				h := int64(i)
				digest := hash256(raw[i*80 : i*80+80])
				in.Rows = append(in.Rows, tableHashRow{Height: &h, Value: reverseHex(digest[:])})
			}
			reopen(b, a, in)
		})
	}
}

// The first BCH header on the fork, from the BIP 332 test vectors.
// https://github.com/bitcoin/bips/blob/8aacefed1882e37e2e4daabedf721f1298a62530/bip-0332.md#bch-fork-headers-18-blocks
// Both 80-byte headers satisfy the target and link to Bitcoin 478558. Only
// simulate a switch in the selected header file. No body or fork-choice claim.
func TestTableBlockHashesCompetingHeader(t *testing.T) {
	const height = 478559
	const btc = "00000000000000000019f112ec0a9982926f1258cdcc558dd7c3b7e5dc7fa148"
	const alternate = "000000000000000000651ef99cb9fcbe0dadde1d424bd9f15ff20136191a5eec"
	raw, err := hex.DecodeString("00000020432d350741fbf28f2e1486eabe2c4e143bfe2241af6518010000000000000000abaa4bd8a48c1c6bc08ee39b66065e5e9484304cab8b56d5eed3e40b1ac996c899c480593547011822ca4ae8")
	if err != nil || len(raw) != 80 {
		t.Fatal(err)
	}
	src := os.Getenv("GATEWAY_BENCH_HEADERS")
	if src == "" {
		t.Skip("set GATEWAY_BENCH_HEADERS to a selected Bitcoin headers file through 478559")
	}
	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a, _, in := tableHashFixture(t)
	dst, err := os.Create(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.CopyN(dst, f, 80*(height+1)); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err = dst.Close(); err != nil {
		t.Fatal(err)
	}
	canonical := make([]byte, 80)
	if _, err = f.ReadAt(canonical, height*80); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(canonical[4:36], raw[4:36]) || !bytes.Equal(canonical[72:76], raw[72:76]) {
		t.Fatal("not competing headers")
	}
	replaceTip := func(tip []byte) {
		t.Helper()
		out, e := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = out.WriteAt(tip, height*80); e != nil {
			out.Close()
			t.Fatal(e)
		}
		if e = out.Close(); e != nil {
			t.Fatal(e)
		}
	}
	*in.From, *in.To = height, height
	in.Rows = []tableHashRow{{in.From, btc}}
	h := indexInterfaceHandler(a)
	rev := checkHashColumn(t, h, &in, "ready").Revision
	replaceTip(raw)
	if got := checkHashColumn(t, h, nil, "stale"); got.Revision != rev {
		t.Fatal("read rewrote the column")
	}
	*in.Previous = rev
	in.Rows[0].Value = alternate
	rival := checkHashColumn(t, h, &in, "ready")
	if rev == rival.Revision {
		t.Fatal("revision did not track values")
	}
	replaceTip(canonical)
	checkHashColumn(t, h, nil, "stale")
	*in.Previous = rival.Revision
	in.Rows[0].Value = btc
	if recovered := checkHashColumn(t, h, &in, "ready"); recovered.Revision != rev {
		t.Fatal("non-repeatable repair")
	}
}
