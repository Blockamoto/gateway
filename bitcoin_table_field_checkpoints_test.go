package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fieldPointCall(t *testing.T, h http.Handler, q fieldPointRequest, code int) fieldPointReply {
	t.Helper()
	b, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:9090"+tableFieldPointRoute, bytes.NewReader(b))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Origin", "http://127.0.0.1:9090")
	req.Header.Set("Content-Type", "application/json")
	w := checkpointResponse(t, h, req, code)
	var result fieldPointReply
	if code == 200 {
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	}
	return result
}
func makeFieldPoint(src tableSegmentStatus, version string, last int64, done *tableRunSummary) fieldPointRequest {
	q := fieldPointRequest{SourceID: src.ID, Revision: src.Revision, Rules: checkpointDistribution, Action: "save", Version: version}
	prev, hash := strings.Repeat("0", 64), src.FromHash
	rows := [][]string{{hash, "9007199254740993"}}
	if last == 1 {
		prev, hash = src.FromHash, src.ToHash
		rows = append(rows, []string{hash, "9007199254740995"})
	}
	p := fieldPoint{Format: tableFieldPointFormat, Origin: 0, End: 1, Through: last, Field: "Running", BlockHash: hash, Previous: prev, Completed: []fieldPointReceipt{}}
	carry := map[string]any{
		"format": "gateway.table-field-carry/1", "revision": src.Revision, "rules": q.Rules,
		"field": p.Field, "origin": 0, "end": 1, "through": last, "block_hash": hash, "previous_hash": prev,
		"values": map[string]string{"Running": "9007199254740995"}, "fingerprint": checkpointDistribution, "checksum": src.ID,
	}
	if done != nil {
		p.Completed = append(p.Completed, fieldPointReceipt{done.ID, done.Revision, done.ValuesHash, done.From, done.To, done.BlockHash})
	} else {
		carry["window"] = map[string]any{"from": 0, "to": 1, "rows": rows}
	}
	p.Carry, _ = json.Marshal(carry)
	q.Point, _ = json.Marshal(p)
	return q
}
func TestTableFieldPointGatewayUpload(t *testing.T) {
	a, h, src := checkpointFixture(t)
	gateway := a.guardGateway(h)
	q := makeFieldPoint(src, "", 0, nil)
	// The outer HTTP guard normally caps API calls at 1 MiB. A partial
	// result can be larger even though it is within the checkpoint limit.
	q.Point = bytes.Replace(q.Point, []byte(`"values":{`), []byte(`"values":{"payload":"`+strings.Repeat("a", 1<<20)+`",`), 1)
	if len(q.Point) <= 1<<20 {
		t.Fatal("fixture needs a large checkpoint")
	}
	saved := fieldPointCall(t, gateway, q, http.StatusOK)
	q.Action, q.Point = "read", nil
	loaded := fieldPointCall(t, gateway, q, http.StatusOK)
	if loaded.Version == "" || loaded.Version != saved.Version || !bytes.Equal(loaded.Point, saved.Point) {
		t.Fatal("large checkpoint failed to round-trip via Gateway")
	}
}

func TestTableFieldPointRecovery(t *testing.T) {
	a, h, src := checkpointFixture(t)
	read := fieldPointRequest{SourceID: src.ID, Revision: src.Revision, Rules: checkpointDistribution, Action: "read"}
	if empty := fieldPointCall(t, h, read, 200); empty.Version != "" || string(empty.Point) != "null" {
		t.Fatalf("unexpected point %v", empty)
	}
	first := makeFieldPoint(src, "", 0, nil)
	saved := fieldPointCall(t, h, first, 200)
	if !recipeStoreHashValid(saved.Version) || !bytes.Equal(saved.Point, first.Point) {
		t.Fatal("did not save exact data")
	}
	fieldPointCall(t, h, makeFieldPoint(src, "", 1, nil), 409)
	cold := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	h = indexInterfaceHandler(cold)
	fieldPointCall(t, h, read, 409)
	segmentCall(t, h, src.step("resume"), 200)
	fieldPointCall(t, h, read, 409)
	segmentCall(t, h, src.step("resume"), 200)
	if got := fieldPointCall(t, h, read, 200); got.Version != saved.Version || !bytes.Equal(got.Point, first.Point) {
		t.Fatal("changed after cold restart")
	}
	other := read
	other.Rules = src.FromHash
	if fieldPointCall(t, h, other, 200).Version != "" {
		t.Fatal("reused a different rule")
	}
	other = read
	other.Revision = src.FromHash
	fieldPointCall(t, h, other, 409)
	next := makeFieldPoint(src, saved.Version, 1, nil)
	bad := next
	bad.Point = bytes.ReplaceAll(next.Point, []byte(src.FromHash), []byte(strings.Repeat("0", 64)))
	fieldPointCall(t, h, bad, 409)
	bad = next
	bad.Point = bytes.Replace(next.Point, []byte(`"through":1`), []byte(`"through":0`), 1)
	fieldPointCall(t, h, bad, 400)
	last := fieldPointCall(t, h, next, 200)
	fieldPointCall(t, h, makeFieldPoint(src, last.Version, 0, nil), 409)
	// A published receipt can supersede a checkpoint of its last row. Bind
	// the source, range and every byte of that receipt on a later reload.
	example := makeRunExample("fields", "History", src.ToHash, 1)
	raw := example.request("", src.Revision)
	record := runCall(t, h, tableRunsRoute, fmt.Sprintf(`{"source_id":%q,`, src.ID)+raw[1:], 200)
	changed := record
	changed.ValuesHash = src.FromHash
	fieldPointCall(t, h, makeFieldPoint(src, last.Version, 1, &changed), 409)
	final := fieldPointCall(t, h, makeFieldPoint(src, last.Version, 1, &record), 200)
	if got := fieldPointCall(t, h, read, 200); got.Version != final.Version {
		t.Fatal("missing receipt")
	}
	dir, err := cold.tableRunDir()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, record.ID+".bin")); err != nil {
		t.Fatal(err)
	}
	fieldPointCall(t, h, read, 409)
}
func TestTableFieldPointIntegrity(t *testing.T) {
	a, h, src := checkpointFixture(t)
	q := makeFieldPoint(src, "", 0, nil)
	fieldPointCall(t, h, q, 200)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(pin.segmentsDir(), "fields", q.name()+".checkpoint")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	altered := bytes.ReplaceAll(data, []byte("9007199254740993"), []byte("9007199254740994"))
	if bytes.Equal(altered, data) {
		t.Fatal("missing large literal")
	}
	if err = os.WriteFile(path, altered, 0600); err != nil {
		t.Fatal(err)
	}
	q.Point = nil
	q.Action = "read"
	fieldPointCall(t, h, q, 409)
}
