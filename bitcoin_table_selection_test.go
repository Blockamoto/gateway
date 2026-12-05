package main

import (
	"context"
	"net/http/httptest"
	"testing"
)

func browseTableSelection(t *testing.T, b *blockView, query string) (map[string]any, []map[string]any) {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/table/block?height=0&view="+query, nil)
	q, err := parseTableBlockQuery(r)
	if err != nil {
		t.Fatal(query, err)
	}
	reply := map[string]any{}
	if err := q.populate(context.Background(), b, reply); err != nil {
		t.Fatal(query, err)
	}
	return reply, reply["rows"].([]map[string]any)
}

func TestBitcoinTableSelectionBeforePaging(t *testing.T) {
	outputs := make([]outputView, 420)
	for i := range outputs {
		outputs[i].ValueSats = uint64(i) * 100000000
	}
	outputs[400].ValueSats = outputs[399].ValueSats
	b := blockView{Transactions: []transactionView{{Outputs: outputs}}}
	const base = "outputs&tx_index=0&from=50&to=401&field=value_sats&min=39700000000&max=40100000000&sort=value_sats&order=desc&limit=2"
	for _, tc := range []struct {
		suffix  string
		indices []int
		next    any
	}{
		{"", []int{401, 399}, 2},
		{"&offset=2", []int{400, 398}, 4},
		{"&offset=4", []int{397}, nil},
		{"&offset=20", nil, nil},
	} {
		reply, rows := browseTableSelection(t, &b, base+tc.suffix)
		if reply["total"] != 5 || reply["unfiltered_total"] != 420 || reply["next_offset"] != tc.next || len(rows) != len(tc.indices) {
			t.Fatal(reply)
		}
		for j, index := range tc.indices {
			if rows[j]["output_index"] != index {
				t.Fatal(reply)
			}
		}
	}
	reply, rows := browseTableSelection(t, &b, "outputs&tx_index=0&from=390&to=393&offset=2&limit=5")
	if reply["total"] != 4 || len(rows) != 2 || rows[0]["output_index"] != 392 || rows[1]["output_index"] != 393 {
		t.Fatal(reply)
	}
}

func TestBitcoinTableSelectionScalars(t *testing.T) {
	b := blockView{Transactions: []transactionView{
		{Version: -4, TxID: "abcd", Inputs: []inputView{{Coinbase: true}, {PrevTxID: "abc1", PrevVout: 42}}},
		{Version: 2, TxID: "bcde", Segwit: true},
		{Version: -3, TxID: "cdef", Segwit: true},
	}}
	for _, tc := range []struct {
		query, key string
		want       int
	}{
		{"transactions&field=version&max=-3&sort=version&order=desc", "tx_index", 2},
		{"transactions&field=txid&q=BC&sort=txid&order=desc", "tx_index", 1},
		{"transactions&field=has_witness&q=TRU&offset=1", "tx_index", 2},
		{"transactions&field=marker&min=0&max=0", "tx_index", 1},
		{"transactions&sort=flag&order=desc&offset=2", "tx_index", 0},
		{"inputs&tx_index=0&field=prev_vout&min=4294967295", "input_index", 0},
		{"inputs&tx_index=0&field=prev_txid&q=ABC", "input_index", 1},
	} {
		reply, rows := browseTableSelection(t, &b, tc.query)
		if len(rows) == 0 || rows[0][tc.key] != tc.want {
			t.Fatal(tc.query, reply)
		}
	}
}

func TestBitcoinTableSelectionWitnessOffsets(t *testing.T) {
	b := blockView{verifiedRaw: []byte{4, 0, 1, 0xab, 2, 0xab, 0x11, 1, 0xff}, Transactions: []transactionView{
		{Segwit: true, Inputs: []inputView{{Witness: []string{"", "ab", "ab11", "ff"}}}},
	}}
	const base = "witnesses&tx_index=0&input_index=0"
	reply, rows := browseTableSelection(t, &b, base+"&from=1&field=data&q=AB&sort=data_length&order=desc&limit=1")
	if reply["total"] != 2 || reply["next_offset"] != 1 || len(rows) != 1 || rows[0]["item_index"] != 2 || rows[0]["data_offset"] != 5 || rows[0]["length"] != 3 || rows[0]["data"] != "ab11" {
		t.Fatal(reply)
	}
	reply, rows = browseTableSelection(t, &b, base+"&offset=3&limit=1")
	if reply["total"] != 4 || len(rows) != 1 || rows[0]["offset"] != 7 || rows[0]["data"] != "ff" {
		t.Fatal(reply)
	}
	reply, rows = browseTableSelection(t, &b, "script&tx_index=0&input_index=0&item_index=2")
	if reply["script_offset"] != 5 || reply["script_length"] != 2 || len(rows) != 2 {
		t.Fatal(reply)
	}
}

func TestBitcoinTableScriptSelection(t *testing.T) {
	b := blockView{verifiedRaw: []byte{0, 0x51, 0x02, 0xab, 0xcd, 0xac, 0x4c}, Transactions: []transactionView{{Outputs: []outputView{{ScriptPubKey: "5102abcdac4c", scriptOffset: 1}}}}}
	const base = "script&tx_index=0&output_index=0"
	reply, rows := browseTableSelection(t, &b, base+"&sort=opcode&order=desc&limit=1")
	if reply["total"] != 4 || len(rows) != 1 || rows[0]["token_index"] != 2 || rows[0]["token_bytes"] != "ac" {
		t.Fatal(reply)
	}
	_, rows = browseTableSelection(t, &b, base+"&field=data&q=ABCD")
	if len(rows) != 1 || rows[0]["token_index"] != 1 || rows[0]["token_bytes"] != "02abcd" || rows[0]["data_offset"] != 3 {
		t.Fatal(rows)
	}
	_, rows = browseTableSelection(t, &b, base+"&from=3")
	if len(rows) != 1 || rows[0]["error"] != "incomplete data push" {
		t.Fatal(rows)
	}
}

func TestBitcoinTableRejectInvalidSelection(t *testing.T) {
	for _, query := range []string{
		"overview&from=0", "script&tx_index=0&output_index=0&sort=txid",
		"transactions&sort=value_sats", "transactions&order=asc", "transactions&sort=weight&order=down",
		"transactions&from=7&to=6", "transactions&from=-1", "transactions&to=0&to=1",
		"transactions&field=txid&min=1", "transactions&field=version&q=1", "transactions&field=version&min=4&max=2",
		"transactions&max.version=1&min.version=2", "transactions&eq.version=2", "transactions&min.txid=1",
		"transactions&eq.txid=ab&q.txid=ab", "transactions&q.unknown=ab", "transactions&min.=1",
		"transactions&max.weight=1&max.weight=2", "transactions&eq.txid=%zz", "overview&eq.txid=ab",
		"transactions&field=weight&max=xyz", "transactions&q=foo", "transactions&field=coinbase",
	} {
		r := httptest.NewRequest("GET", "/api/v1/table/block?height=0&view="+query, nil)
		if _, err := parseTableBlockQuery(r); err == nil {
			t.Errorf("accepted %s", query)
		}
	}
}

func TestBitcoinTableMultipleFilters(t *testing.T) {
	b := blockView{Transactions: []transactionView{
		{TxID: "ab00", Version: 8, Segwit: true},
		{TxID: "ab01", Version: 2, Segwit: true},
		{TxID: "ab02", Version: 3},
		{TxID: "aa03", Version: 4, Segwit: true},
		{TxID: "ab04", Version: 5, Segwit: true},
		{TxID: "ab05", Version: 6, Segwit: true},
	}}
	const base = "transactions&from=1&to=5&min.version=2&max.version=5&q.txid=AB&min.marker=0&sort=version&order=desc&limit=1"
	for i, query := range []string{base, base + "&offset=1"} {
		reply, rows := browseTableSelection(t, &b, query)
		if reply["total"] != 2 || reply["unfiltered_total"] != 6 || len(rows) != 1 || rows[0]["tx_index"] != []int{4, 1}[i] || reply["next_offset"] != []any{1, nil}[i] {
			t.Fatal(reply)
		}
	}
	for query, want := range map[string]int{
		"eq.txid=AB01&eq.has_witness=TRUE":                   1,
		"eq.txid=AB&eq.has_witness=TRUE":                     0,
		"field=version&max=4&q.txid=AB&eq.has_witness=false": 1,
	} {
		reply, _ := browseTableSelection(t, &b, "transactions&"+query)
		if reply["total"] != want {
			t.Fatal(query, reply)
		}
	}
}
