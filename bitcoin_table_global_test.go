package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func callGlobalTable(t *testing.T, h http.Handler, q globalRequest, status int) globalPage {
	t.Helper()
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	w := indexInterfaceCall(h, "POST", tableGlobalRoute, string(raw))
	var page globalPage
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || status == 200 && (json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Rows == nil || page.Offset != q.Offset || page.Group != q.Group || len(page.Rows) > q.Limit) {
		t.Fatalf("expected %d, got %d, %.740s", status, w.Code, w.Body.String())
	}
	return page
}
func globalExact(key, typ, value string) globalCondition {
	v := &secondaryValue{Kind: typ, Value: value}
	return globalCondition{Key: key, Lower: v, Upper: v}
}
func globalNative(src secondarySource, group string, fields ...string) globalBinding {
	b := globalBinding{Source: src, Table: group}
	if group == "script" {
		b.Table = "operations"
	}
	if group == "blocks" || group == "headers" {
		b.Table = "header"
	}
	for _, field := range fields {
		key := field
		if !strings.HasPrefix(field, "position:") {
			key = group + "." + field
		} else {
			field = strings.TrimPrefix(field, "position:")
		}
		b.Columns = append(b.Columns, globalColumn{key, field})
	}
	return b
}

func TestGlobalNativeRelationshipAndPaging(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	save := func(from, to int) secondarySource {
		r := createSegment(t, h, from, to, bitcoinFieldNames)
		for r.State == "active" {
			r = segmentCall(t, h, segmentLimit(r, 32), 200)
		}
		if r.State != "ready" {
			t.Fatal(r)
		}
		return secondarySource{"segments", r.ID, r.Revision}
	}
	first, last := save(0, 95), save(90, 170)
	out := func(src secondarySource) globalBinding {
		return globalNative(src, "outputs", "output_index", "value_sats", "position:txid", "script_pubkey")
	}
	q := globalRequest{Group: "outputs", Sources: []globalBinding{out(last), out(first)}, Fields: []string{"outputs.value_sats"}, Limit: 25}
	var all []globalRow
	for offset := int64(0); offset < 174; offset += 25 {
		q.Offset = offset
		page := callGlobalTable(t, h, q, 200)
		if page.Total != 173 || !slices.Equal(page.Coverage, []bitcoinSpan{{0, 170}}) {
			t.Fatal(page.Total, page.Coverage)
		}
		all = append(all, page.Rows...)
	}
	if len(all) != 173 || all[9].Position["txid"] != findFunding || all[172].Position["output_index"] != float64(1) {
		t.Fatal(len(all), all[9], all[172])
	}
	for i, r := range all {
		if r.Position["height"] != float64(min(i, 170)) || len(r.Values) != 1 {
			t.Fatal(i, r)
		}
	}
	q.Offset = 1
	q.Order = "desc"
	if r := callGlobalTable(t, h, q, 200).Rows[0]; r.Position["txid"] != findSpender || r.Values["outputs.value_sats"] != 1e9 {
		t.Fatal(r)
	}
	lo, hi := int64(91), int64(127)
	q.From = &lo
	q.To = &hi
	if page := callGlobalTable(t, h, q, 200); page.Total != 37 || page.Rows[0].Position["height"] != float64(126) {
		t.Fatal(page)
	}
	q.Offset = 0
	q.From = nil
	q.To = nil
	q.Where = []globalCondition{globalExact("position:txid", "text", findFunding), globalExact("outputs.output_index", "integer", "0")}
	if page := callGlobalTable(t, h, q, 200); page.Total != 1 || page.Rows[0].Position["height"] != float64(9) || len(page.Rows[0].Values) != 1 {
		t.Fatal(page)
	}
	in := func(src secondarySource) globalBinding {
		return globalNative(src, "inputs", "input_index", "prev_txid", "prev_vout")
	}
	q = globalRequest{Group: "inputs", Sources: []globalBinding{in(first), in(last)}, Fields: []string{"inputs.prev_txid", "inputs.prev_vout"}, Limit: 25,
		Where: []globalCondition{globalExact("inputs.prev_txid", "text", findFunding), globalExact("inputs.prev_vout", "integer", "0")}}
	for i, mode := range []string{"scan", "mixed", "index"} {
		if i > 0 {
			secondaryBuildTest(t, h, secondaryRequest{Source: q.Sources[i-1].Source, Table: "inputs", Field: "prev_txid"}, "")
		}
		page := callGlobalTable(t, h, q, 200)
		if page.Total != 1 || page.Rows[0].Position["height"] != float64(170) || page.Rows[0].Position["txid"] != findSpender || page.SearchMode != mode {
			t.Fatal(page)
		}
		// The last segment is not shard zero, even when it is the only
		// one in the requested window. Filtering must keep its identity.
		end := int64(170)
		q.From, q.To, q.Order = &end, &end, "desc"
		page = callGlobalTable(t, h, q, 200)
		if page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].Position["txid"] != findSpender ||
			!slices.Equal(page.Coverage, []bitcoinSpan{{170, 170}}) || i == 2 && page.SearchMode != "index" {
			t.Fatal("last segment", mode, page)
		}
		q.From, q.To, q.Order = nil, nil, ""
	}
	q.Where[1] = globalExact("inputs.prev_vout", "integer", "1")
	if page := callGlobalTable(t, h, q, 200); page.Total != 0 {
		t.Fatal("incorrect outpoint", page)
	}
	q.Where = nil
	for _, g := range []string{"transactions", "inputs", "outputs", "witnesses", "script", "blocks"} {
		field := map[string]string{"blocks": "transaction_count", "transactions": "version", "inputs": "sequence", "outputs": "value_sats", "witnesses": "data_length", "script": "opcode"}[g]
		q.Group = g
		q.Sources = []globalBinding{globalNative(first, g, field), globalNative(last, g, field)}
		q.Fields = []string{g + "." + field}
		q.Order = "desc"
		p := callGlobalTable(t, h, q, 200)
		if g == "witnesses" {
			if p.Total != 0 || len(p.Coverage) != 1 {
				t.Fatal("zero matches lost coverage", p)
			}
		} else if p.Total < 171 || p.Rows[0].Position["height"] != float64(170) {
			t.Fatal(g, p)
		}
	}
}

func TestGlobalSparseProjectionAndReceipts(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	f := []string{"header", "transactions", "outputs"}
	fixed := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 3, f, ""), 200)
	for _, height := range []int{0, 2} {
		fixed = bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(height, height, append(f, "value_sats"), fixed.Revision), 200)
	}
	src := secondarySource{Kind: "bitcoin", Revision: fixed.Revision}
	q := globalRequest{Group: "outputs", Sources: []globalBinding{globalNative(src, "outputs", "output_index", "value_sats", "position:txid")}, Fields: []string{"outputs.output_index", "outputs.value_sats"}, Limit: 10}
	page := callGlobalTable(t, h, q, 200)
	if page.Total != 4 || !slices.Equal(page.FieldCoverage["outputs.value_sats"], []bitcoinSpan{{0, 0}, {2, 2}}) {
		t.Fatal(page)
	}
	if _, ok := page.Rows[1].Values["outputs.value_sats"]; ok {
		t.Fatal("invented missing amount")
	}
	q.Focus = "outputs.value_sats"
	q.Fields = []string{q.Focus}
	if p := callGlobalTable(t, h, q, 200); p.Total != 2 || p.Rows[1].Position["height"] != float64(2) {
		t.Fatal(p)
	}
	q.Focus = ""
	key := "custom:outputs:double"
	save := func(i int, label, value string) globalBinding {
		loc := page.Rows[i].Position
		hash, id := loc["block_hash"].(string), loc["txid"].(string)
		r := makeRunExample("fields", label, hash, i)
		r.scope = fmt.Sprintf(`"from":%d,"to":%d`, i, i)
		r.values = fmt.Sprintf(`{"head":{"height":%d,"block_hash":%q},"summary":{},"tables":{"outputs":{"layout":"columns","length":1,"parents":[{"height":%d,"block_hash":%q,"start":0,"tx_index":0,"txid":%q}],"fields":{"output_index":[0],"Double":[%s]}}}}`, i, hash, i, hash, id, value)
		saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
		return globalBinding{secondarySource{"calculation", saved.ID, saved.Revision}, "outputs", []globalColumn{{key, "Double"}}}
	}
	q.Fields = append(q.Fields, key)
	q.Sources = append(q.Sources, save(0, "A", `{"$integer":"10000000000"}`), save(1, "B", "null"))
	p := callGlobalTable(t, h, q, 200)
	if p.Total != 4 || p.Rows[0].Values[key].(map[string]any)["$integer"] != "10000000000" {
		t.Fatal(p)
	}
	if v, ok := p.Rows[1].Values[key]; !ok || v != nil {
		t.Fatal("lost explicit null")
	}
	if _, ok := p.Rows[2].Values[key]; ok {
		t.Fatal("filled unsaved calculation")
	}
	q.Where = []globalCondition{globalExact(key, "integer", "10000000000"), globalExact("outputs.value_sats", "integer", "5000000000")}
	secondaryBuildTest(t, h, secondaryRequest{Source: q.Sources[1].Source, Table: "outputs", Field: "Double"}, "")
	if p = callGlobalTable(t, h, q, 200); p.Total != 1 || p.SearchMode != "mixed" || len(p.Rows[0].Values) != 2 {
		t.Fatal(p)
	}
	q.Where[0] = globalExact(key, "text", "10000000000")
	if p = callGlobalTable(t, h, q, 200); p.Total != 0 {
		t.Fatal("untyped match")
	}
	// Historical receipts can contain an untagged integer literal. JSON
	// clients must receive exactly the same value that matched the filter.
	for _, exact := range []string{"9007199254740993", "-18446744073709551617"} {
		wide := q
		wide.Sources = []globalBinding{save(0, "Large "+exact, exact)}
		wide.Where = []globalCondition{globalExact(key, "integer", exact)}
		result := callGlobalTable(t, h, wide, 200)
		if len(result.Rows) != 1 {
			t.Fatal("lost exact match", exact)
		}
		wire, _ := result.Rows[0].Values[key].(map[string]any)
		if wire["$integer"] != exact {
			t.Errorf("unsafe integer %s returned as %v", exact, result.Rows[0].Values[key])
		}
	}
	q.Where = nil
	q.Sources = append(q.Sources, save(0, "conflict", "7"))
	callGlobalTable(t, h, q, 409)
	// Filtering an inconsistent pair to just one of the two values must
	// never make that value look authoritative.
	for _, value := range []string{"7", "10000000000"} {
		q.Where = []globalCondition{globalExact(key, "integer", value)}
		for _, offset := range []int64{0, 1} {
			q.Offset = offset
			callGlobalTable(t, h, q, 409)
		}
	}
	q.Offset = 0
	q.Where = nil
	q.Sources = q.Sources[:3]
	q.Limit = 1
	dir, _ := a.tableRunDir()
	entries, _ := os.ReadDir(dir)
	hit := false
	for _, e := range entries {
		if strings.Contains(e.Name(), q.Sources[2].Source.ID) {
			if err := os.WriteFile(filepath.Join(dir, e.Name()), []byte("bad"), 0600); err != nil {
				t.Fatal(err)
			}
			hit = true
		}
	}
	if !hit {
		t.Fatal("no receipt")
	}
	callGlobalTable(t, h, q, 409)
}

func TestGlobalValidationAndCancellation(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	for _, msg := range []string{`{"group":"inputs","limit":0}`, `{"group":"raw","limit":1}`, `{"group":"blocks","group":"inputs","limit":40}`,
		`{"group":"blocks","limit":1,"from":2,"to":1}`, `{"group":"inputs","limit":5,"where":[{"key":"a","lower":{"kind":"integer","value":"001"}}]}`,
		`{"group":"outputs","limit":1,"code":"do not run"}`, `{"group":"blocks","limit":1,"sources":[{"table":"header","source":{"kind":"bitcoin","revision":"no"}}]}`} {
		if res := indexInterfaceCall(h, "POST", tableGlobalRoute, msg); res.Code != 400 {
			t.Fatal(res.Code, msg)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTableSegments(a).readGlobal(ctx, globalRequest{Group: "blocks", Limit: 3}); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestRC9GlobalAddressWithoutTxID(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	save := func(keys ...string) secondarySource {
		r := createSegment(t, h, 168, 170, append([]string{"header"}, keys...))
		r = segmentCall(t, h, r.step("advance"), 200)
		if r.State != "ready" {
			t.Fatal(r)
		}
		return secondarySource{"segments", r.ID, r.Revision}
	}
	value := globalNative(save("outputs.value_sats"), "outputs", "value_sats")
	q := globalRequest{Group: "outputs", Sources: []globalBinding{value}, Fields: []string{"outputs.value_sats"}, Limit: 25}
	out := callGlobalTable(t, h, q, 200)
	if out.Total != 5 || len(out.Rows) != 5 || out.Rows[4].Position["tx_index"] != float64(1) || out.Rows[4].Position["txid"] != nil {
		t.Fatal(out)
	}
	script := globalNative(save("transactions.txid", "outputs.script_pubkey"), "outputs", "position:txid", "script_pubkey")
	q.Fields = append(q.Fields, "outputs.script_pubkey")
	for _, q.Sources = range [][]globalBinding{{value, script}, {script, value}} {
		page := callGlobalTable(t, h, q, 200)
		if page.Total != 5 || page.Rows[4].Position["txid"] != findSpender || page.Rows[4].Values["outputs.value_sats"] == nil || page.Rows[4].Values["outputs.script_pubkey"] == nil {
			t.Fatal(page)
		}
	}
	invalid := bitcoinRow{"height": 170, "block_hash": findFunding, "tx_index": 1, "output_index": 0, "txid": "bad"}
	if _, err := globalOrder("outputs", invalid); err == nil {
		t.Fatal("malformed optional transaction ID accepted")
	}
}
