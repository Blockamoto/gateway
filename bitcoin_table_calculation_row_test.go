package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestPinnedTableCalculationRow(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	fields := []string{"header"}
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, fields, ""), 200)
	head := liveCall(t, h, liveAppendBody(headers, 0, 1, fields, ""), 200)
	tip := hash256(headers[80:160])
	hash := reverseHex(tip[:])
	r := makeRunExample("fields", "Child", hash, 1)
	r.values = fmt.Sprintf(`{"head":{"height":1,"block_hash":%q},"summary":{},"tables":{"rows":[{"id":"old"}],"witnesses":{"layout":"columns","length":3,"parents":[{"height":0,"block_hash":%q,"start":0},{"height":1,"block_hash":%q,"start":1,"tx_index":4}],"fields":{"item_index":[0,1,1],"occurrence":[0,0,1],"Amount":[0,null,{"$integer":"123456789012345678901"}]}}}}`, hash, genesisHashDisplay, hash)
	saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
	live := runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", head), 200)
	paths := []string{saved.route(), tableLiveRunsRoute + "?id=" + live.ID + "&revision=" + live.Revision}
	for _, path := range paths {
		w := indexInterfaceCall(h, "GET", path+"&table=witnesses&row=2", "")
		var row struct {
			ID, Revision, Table string
			Row                 int
			Values              map[string]json.RawMessage
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &row) != nil || row.ID != saved.ID || row.Table != "witnesses" || row.Row != 2 ||
			string(row.Values["Amount"]) != `{"$integer":"123456789012345678901"}` || string(row.Values["tx_index"]) != "4" ||
			string(row.Values["height"]) != "1" || string(row.Values["occurrence"]) != "1" || len(row.Values) != 6 {
			t.Fatalf("projection: %d %.500s", w.Code, w.Body.String())
		}
		w = indexInterfaceCall(h, "GET", path+"&table=rows&row=0", "")
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"values":{"id":"old"}`)) {
			t.Fatal(w.Body.String())
		}
		for q, code := range map[string]int{"&table=witnesses&row=3": 404, "&table=missing&row=0": 404, "&row=0": 400, "&row=-1&table=rows": 400, "&row=1&row=2&table=witnesses": 400} {
			runCall(t, h, path+q, "", code)
		}
	}
	fork := bytes.Clone(headers)
	fork[121] ^= 0x80
	if err := os.WriteFile(a.headersPath, fork, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		runCall(t, h, path+"&table=witnesses&row=2", "", 409)
	}
}
