package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSavedChildPages(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	live := liveCall(t, h, liveAppendBody(headers, 0, 2, []string{"header"}, ""), 200)
	save := func(height int, field, label, values, count string, isLive bool) childPagePin {
		digest := hash256(headers[height*80 : height*80+80])
		hash := reverseHex(digest[:])
		r := makeRunExample("fields", label, hash, height)
		r.scope = fmt.Sprintf(`"from":%d,"to":%d`, height, height)
		r.definition = fmt.Sprintf(`{"format":"gateway.table-run/1","runtime":"table-scan/1","mode":"fields","name":%q,"recipe":{"format":"gateway.table/1","runtime":"quickjs-wasm-0.32.0/table-js-1","expressions":"table-expression-v1","fingerprint":%q,"dependencies":[],"recipe":{"child":{"name":"Example","parent":"witnesses","fields":["ID = parent_tx.txid","Amount = 7"],"count":%q,"functions":[],"project":[%q]}}}}`, label, recipeStoreHash([]byte(field)), count, field)
		r.values = fmt.Sprintf(`{"head":{"height":%d,"block_hash":%q},"summary":{},"tables":{"witnesses":{"layout":"columns","length":2,"parents":[{"height":%d,"block_hash":%q,"start":0,"tx_index":1,"txid":%q}],"fields":{"input_index":[0,0],"item_index":[1,1],"occurrence":[0,1],"transaction_ordinal":[0,1],%q:%s}}}}`, height, hash, height, hash, hash, field, values)
		if values == "[]" {
			r.values = fmt.Sprintf(`{"head":{"height":%d,"block_hash":%q},"summary":{},"tables":{"witnesses":{"layout":"columns","length":0,"parents":[],"fields":{"occurrence":[],"transaction_ordinal":[],%q:[]}}}}`, height, hash, field)
		}
		var saved tableRunSummary
		if isLive {
			saved = runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", live), 200)
		} else {
			saved = runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
		}
		return childPagePin{saved.ID, saved.Revision, isLive}
	}
	first := save(0, "ID", "first", `["one","two"]`, "2", false)
	duplicate := save(0, "ID", "duplicate", `["one","two"]`, "2", false)
	amount := save(0, "Amount", "amount", `[{"$integer":"9999999999999999999"},null]`, "2", false)
	last := save(2, "ID", "last", `["three","one"]`, "2", true)
	sources := []childPagePin{last, first, duplicate, amount}
	call := func(pins []childPagePin, extra string, status int) childPageResponse {
		t.Helper()
		b, _ := json.Marshal(pins)
		body := fmt.Sprintf(`{"fields":["ID","Amount"],"sources":%s,%s}`, b, extra)
		w := indexInterfaceCall(h, "POST", tableRunsRoute+"?child=page", body)
		var out childPageResponse
		if w.Code != status || status == 200 && json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("got %d %.400s", w.Code, w.Body.String())
		}
		return out
	}
	// A narrow first request must not truncate field coverage for later
	// requests for the same pins.
	p := call(sources, `"limit":2,"from":2,"to":2`, 200)
	if p.Total != 2 || len(p.FieldCoverage["Amount"]) != 0 || len(p.FieldCoverage["ID"]) != 1 || p.FieldCoverage["ID"][0].From != 2 {
		t.Fatal("clipped field coverage", p)
	}
	page := call(sources, `"limit":4`, 200)
	if page.Total != 4 || len(page.Rows) != 4 || len(page.Coverage) != 2 || len(page.FieldCoverage["Amount"]) != 1 ||
		len(page.FieldCoverage["ID"]) != 2 || page.Rows[0]["Amount"].(map[string]any)["$integer"] != "9999999999999999999" || page.Rows[3]["ID"] != "one" {
		t.Fatal(page)
	}
	if _, ok := page.Rows[1]["Amount"]; !ok {
		t.Fatal("lost explicit null")
	}
	if _, ok := page.Rows[2]["Amount"]; ok {
		t.Fatal("fabricated coverage")
	}
	page = call(sources, `"limit":2,"offset":1,"order":"desc"`, 200)
	if page.Total != 4 || page.Rows[0]["ID"] != "three" || page.Rows[1]["ID"] != "two" {
		t.Fatal(page)
	}
	exact := `"limit":3,"search":{"field":"ID","value":"one"}`
	byAmount := `"limit":3,"search":{"field":"Amount","kind":"integer","value":"9007199254740995","upper":"9999999999999999999"}`
	for i := 0; i < 2; i++ {
		if i > 0 {
			secondaryBuildTest(t, h, secondaryRequest{Source: amount.source(), Table: "witnesses", Field: "Amount"}, "")
		}
		p := call(sources, byAmount, 200)
		if p.Total != 1 || p.Indexed != (i > 0) || p.Rows[0]["ID"] != "one" {
			t.Fatal("typed range", p)
		}
	}
	if p := call(sources, `"limit":3,"focus":"Amount"`, 200); p.Total != 2 || p.Rows[1]["ID"] != "two" {
		t.Fatal("field projection", p)
	}
	if p := call(sources, `"limit":3,"from":1,"to":2`, 200); p.Total != 2 || len(p.Coverage) != 1 || p.Coverage[0].From != 2 {
		t.Fatal("clipped", p)
	}
	selectedWitness := fmt.Sprintf(`"within":{"height":0,"block_hash":%q,"tx_index":1,"input_index":0,"item_index":1}`, page.Rows[1]["block_hash"])
	within := `"limit":3,` + selectedWitness
	if p := call(sources, within, 200); p.Total != 2 || p.Rows[1]["ID"] != "two" {
		t.Fatal("scope", p)
	}
	if p := call(sources, within+`,"search":{"field":"ID","value":"one"}`, 200); p.Total != 1 || p.Rows[0]["ID"] != "one" {
		t.Fatal("scope and filter", p)
	}
	page = call(sources, exact, 200)
	if page.SearchMode != "scan" || page.Indexed || page.Total != 2 || len(page.Rows) != 2 {
		t.Fatal(page)
	}
	secondaryBuildTest(t, h, secondaryRequest{Source: first.source(), Table: "witnesses", Field: "ID"}, "")
	page = call(sources, exact, 200)
	if page.SearchMode != "mixed" || !page.Indexed || page.Total != 2 || len(page.Rows) != 2 {
		t.Fatal(page)
	}
	page = call([]childPagePin{first}, exact, 200)
	if page.SearchMode != "index" || !page.Indexed || page.Total != 1 {
		t.Fatal(page)
	}
	// Overlapping and out-of-range receipts do not contribute to the
	// query. The mode reflects what was used for the selected range.
	for _, tc := range []struct {
		selector, mode string
	}{
		{`"to":0`, "index"},
		{`"from":2`, "scan"},
		{selectedWitness, "index"},
	} {
		got := call(sources, exact+","+tc.selector, 200)
		if got.SearchMode != tc.mode || got.Indexed != (tc.mode == "index") || got.Total != 1 {
			t.Errorf("%s used %s, indexed=%t total=%d", tc.selector, got.SearchMode, got.Indexed, got.Total)
		}
	}
	empty := save(1, "ID", "empty", "[]", "2", false)
	emptyScope := func(hash string) string {
		return fmt.Sprintf(`"limit":1,"within":{"height":1,"block_hash":%q,"tx_index":0}`, hash)
	}
	digest := hash256(headers[80:160])
	if p := call([]childPagePin{empty}, emptyScope(reverseHex(digest[:])), 200); p.Total != 0 || len(p.FieldCoverage["ID"]) != 1 {
		t.Fatal("lost empty coverage", p)
	}
	call([]childPagePin{empty}, emptyScope(genesisHashDisplay), 409)
	call(sources, `"limit":201`, 400)
	// The duplicate contributes no visible cells. Even a directory cache hit
	// must recheck its receipt bytes before serving any page.
	dir, err := a.tableRunDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, duplicate.ID+".bin")
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	end := len(payload) - 1
	payload[end] ^= 1
	if err = os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	call(sources, `"limit":1`, 409)
	payload[end] ^= 1
	if err = os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	call(sources, `"limit":1`, 200)
	for _, bad := range []childPagePin{
		save(0, "ID", "conflict", `["one","wrong"]`, "2", false),
		save(0, "ID", "changed", `["one","two"]`, "3", false),
		{first.ID, genesisHashDisplay, false},
	} {
		call(append(sources, bad), `"limit":2`, 409)
	}
	headers[171] ^= 1
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	call(sources, `"limit":2`, 409)
}
