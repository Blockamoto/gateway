package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func currentReply(t *testing.T, h http.Handler, body string) coinReport {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	w := indexInterfaceCall(h, method, coinRoute, body)
	var r coinReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.ID != coinTrack || w.Header().Get("Cache-Control") != "no-store" || body != "" && r.Match == nil {
		t.Fatalf("bad UTXO reply %d %s", w.Code, w.Body.String())
	}
	return r
}

func TestRetentionCurrentOutputAPI(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	legacyCoinFixture(t, a)
	h := fieldTest(t, a)
	p := windowPin(t, a)
	tx := stateViewTest(t, blocks, 170).Transactions[1]
	id := tx.TxID
	request := fmt.Sprintf(`{"txid":"%s","vout":1}`, id)
	if r := currentReply(t, h, request); r.State != "empty" || r.Match.Status != "unknown" || r.Current {
		t.Fatal(r)
	}
	if _, err := os.Stat(statePath(p)); !os.IsNotExist(err) {
		t.Fatal("read created state files", err)
	}
	for _, q := range []string{`{}`, `{"txid":"bad","vout":3}`, request[:len(request)-1] + `,"vout":2}`, request[:len(request)-1] + `,"height":2}`, request[:len(request)-1] + `,"other":0}`, strings.Replace(request, `"vout":1`, `"vout":-1`, 1)} {
		if w := indexInterfaceCall(h, "POST", coinRoute, q); w.Code != 400 {
			t.Fatal(q, w.Code, w.Body.String())
		}
	}
	stateFillSources(t, a, blocks, -1)
	c := fieldSelect(t, a, coinTrack, 0, 170, false)
	c.Amounts = true
	c.Scripts = true
	x := fieldSelect(t, a, locatorOutputs, 0, 170, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{c, x}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	before, err := inspectState(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	r := currentReply(t, h, request)
	if r.State != "ready" || r.Total == nil || *r.Total != 850000000000 || r.Rows != 171 || r.Hash != c.ToHash || r.Depth != 170 || !r.Current || r.Match.Status != "unspent" || r.Match.Tx != 1 || r.Match.Height != 170 || r.Match.Amount == nil || *r.Match.Amount != 4000000000 || r.Match.Script == nil || *r.Match.Script == "" {
		t.Fatal(r, *r.Match)
	}
	for _, extra := range []string{`,"height":171,"tx_index":1}`, `,"height":169,"tx_index":0}`, `,"height":170,"tx_index":1,"block_hash":"` + c.FromHash + `"}`} {
		if v := currentReply(t, h, request[:len(request)-1]+extra); v.Match.Status != "unknown" {
			t.Fatal(*v.Match)
		}
	}
	if v := currentReply(t, h, fmt.Sprintf(`{"txid":"%s","vout":0}`, stateViewTest(t, blocks, 9).Transactions[0].TxID)); v.Match.Status != "absent" || v.Match.Amount != nil {
		t.Fatal(*v.Match)
	}
	if v := currentReply(t, h, fmt.Sprintf(`{"txid":"%s","vout":0}`, stateViewTest(t, blocks, 170).Transactions[0].TxID)); !v.Match.Coinbase || v.Match.MatureAt != 270 {
		t.Fatal(*v.Match)
	}
	after, err := inspectState(t.Context(), p)
	if err != nil || before.revision() != after.revision() {
		t.Fatal("lookup modified saved files", err)
	}
	service := a.fieldRun.service
	q := retentionRequest{Action: "review", Tracks: []string{coinTrack}}
	plan, err := service.retention(t.Context(), q)
	if err != nil || len(plan.Ranges) != 1 || plan.Ranges[0].Kind != "state" || plan.Bytes != before.Size || len(plan.Blockers) != 0 {
		t.Fatal(plan, err)
	}
	q.Action = "remove"
	q.Previous = strings.Repeat("0", 64)
	if _, err := service.retention(t.Context(), q); err == nil {
		t.Fatal("accepted stale review")
	}
	q.Previous = plan.Revision
	foreign := filepath.Join(statePath(p), "leave-alone")
	if err := os.WriteFile(foreign, []byte("unowned"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.retention(t.Context(), q); err == nil {
		t.Fatal("accepted an unowned file")
	}
	if err := os.Remove(foreign); err != nil {
		t.Fatal(err)
	}
	if v, err := service.retention(t.Context(), q); err != nil || !v.Removed {
		t.Fatal(v, err)
	}
	if r := currentReply(t, h, request); r.State != "empty" || r.Match.Status != "unknown" {
		t.Fatal(r)
	}
	lh, err := readLocatorHead(p, locatorOutputs)
	if err != nil || len(lh.coverage()) == 0 {
		t.Fatal("lost unrelated locators", err)
	}
}

func TestRetentionInterruptedRemoval(t *testing.T) {
	a, _, blocks := readyFixture(t, 2)
	legacyCoinFixture(t, a)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	c := fieldSelect(t, a, coinTrack, 0, 2, false)
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{c}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	r := currentReply(t, h, fmt.Sprintf(`{"txid":"%s","vout":0}`, stateViewTest(t, blocks, 2).Transactions[0].TxID))
	if r.Total != nil || r.Match.Status != "unspent" || r.Match.Amount != nil || r.Match.Script != nil {
		t.Fatal(r, *r.Match)
	}
	root := statePath(windowPin(t, a))
	if err := os.Rename(filepath.Join(root, stateOwnerFile), filepath.Join(root, stateRemoving)); err != nil {
		t.Fatal(err)
	}
	if v := currentReply(t, h, ""); v.State != "unavailable" {
		t.Fatal(v)
	}
	q := retentionRequest{Action: "review", Tracks: []string{coinTrack}}
	service := a.fieldRun.service
	v, err := service.retention(context.Background(), q)
	if err != nil || len(v.Ranges) != 1 {
		t.Fatal(v, err)
	}
	q.Previous = v.Revision
	q.Action = "remove"
	if v, err := service.retention(context.Background(), q); err != nil || !v.Removed {
		t.Fatal(v, err)
	}
	// The empty directory stays in place. Only individually reviewed
	// regular files may be removed, even after an interruption.
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	if v := currentReply(t, h, ""); v.State != "empty" {
		t.Fatal(v)
	}
}
