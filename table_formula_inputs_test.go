package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRC9FormulaInputs(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	m := indexInterfaceHandler(a)
	save := func(names ...string) tableInputPin {
		r := createSegment(t, m, 0, 1, append([]string{"header"}, names...))
		r = segmentCall(t, m, segmentLimit(r, 2), 200)
		if r.State != "ready" {
			t.Fatal(r)
		}
		return tableInputPin{ID: r.ID, Revision: r.Revision}
	}
	anchor := save()
	q := tableInputRequest{tableInputPin: anchor, Height: 0, Limit: 2, Fields: []string{"header", "transactions", "outputs", "value_sats", "script_pubkey"}, Parts: []string{"transactions", "outputs"}}
	send := func(want int) scanResult {
		t.Helper()
		b, _ := json.Marshal(q)
		w := indexInterfaceCall(m, "POST", tableInputsRoute, string(b))
		var page scanResult
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatalf("want %d got %d %.350s", want, w.Code, w.Body.String())
		}
		return page
	}
	page := send(200)
	if len(page.Blocks) != 2 || page.Blocks[1].Parts["outputs"][0]["value_sats"] != float64(5000000000) {
		t.Fatal(page)
	}
	p := windowPin(t, a)
	p.live = false
	if heads, e := p.listHeads(); e != nil || len(heads) != 1 {
		t.Fatal("transient scan created a permanent source", heads, e)
	}
	value := save("outputs.value_sats")
	script := save("outputs.script_pubkey")
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "withheld")); err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache = tableBlockCache{}
	q.Sources = []tableInputPin{value, script}
	q.Columns = []string{"outputs.value_sats", "outputs.script_pubkey"}
	q.Height = 1
	q.Limit = 1
	result := send(200)
	before := page.Blocks[1].Parts["outputs"][0]
	if len(result.Blocks) != 1 {
		t.Fatal(result)
	}
	joined := result.Blocks[0].Parts["outputs"][0]
	for _, key := range []string{"value_sats", "script_pubkey", "block_hash", "height", "output_index", "tx_index"} {
		if before[key] != joined[key] {
			t.Fatalf("field %s differs: %v %v", key, before, joined)
		}
	}
	if len(joined) != 6 || result.Blocks[0].Parts["transactions"][0]["output_count"] != float64(1) {
		t.Fatal(result)
	}
	q.Sources = []tableInputPin{value}
	send(409)
	q.Sources = []tableInputPin{script}
	q.Columns = []string{"outputs.script_pubkey"}
	send(200)
	q.Sources[0].Revision = genesisHashDisplay
	send(409)
	q.Sources = nil
	q.Columns = nil
	send(409)
	q.Height = 3
	send(400)
}
