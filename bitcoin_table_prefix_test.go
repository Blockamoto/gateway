package main

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func assertTablePrior(t *testing.T, reply map[string]any, expected map[string]string) {
	t.Helper()
	ordered, ok := reply["ordered"].(map[string]json.RawMessage)
	if !ok {
		t.Fatal("missing ordered fields", reply)
	}
	for k, want := range expected {
		if string(ordered[k]) != want {
			t.Fatalf("ordered %s = %s, want %s", k, ordered[k], want)
		}
	}
	if _, ok := ordered["script_pubkey"]; ok {
		t.Fatal("non-numeric prefix")
	}
}

func TestTableFormulaOutputPrefixes(t *testing.T) {
	inputs := []inputView{{ScriptSig: "ff", Witness: []string{"abcdef"}}, {ScriptSig: strings.Repeat("00", 253)}}
	outputs := []outputView{
		{ValueSats: 77}, {ValueSats: 8, ScriptPubKey: strings.Repeat("11", 252)},
		{ValueSats: 20, ScriptPubKey: strings.Repeat("00", 253)}, {ValueSats: 3, ScriptPubKey: "ac"},
		{ValueSats: 30}, {ValueSats: 41},
	}
	b := blockView{Transactions: []transactionView{{Inputs: inputs, Outputs: outputs, Segwit: true}}}
	const base = "outputs&tx_index=0"
	for _, suffix := range []string{"", "&formula_data=0"} {
		reply, rows := browseTableSelection(t, &b, base+suffix)
		if _, ok := reply["inputs_bytes"]; ok || reply["ordered"] != nil || rows[0]["ordered"] != nil {
			t.Fatal("formula details require opt-in")
		}
	}
	// Reordering and skipping the first filtered result still counts every
	// preceding sibling in the transaction, including the removed rows.
	reply, rows := browseTableSelection(t, &b, base+"&formula_data=1&from=1&min.value_sats=8&sort=value_sats&order=desc&offset=1&limit=2")
	if reply["inputs_bytes"] != 338 || len(rows) != 2 || rows[0]["output_index"] != 4 || rows[1]["output_index"] != 2 {
		t.Fatal(reply)
	}
	assertTablePrior(t, reply, map[string]string{
		"value_sats": "[77,8,20,3]", "length": "[9,261,264,10]", "output_index": "[0,1,2,3]",
	})
	for _, row := range rows {
		if row["sum_before"] != nil || row["ordered"] != nil {
			t.Fatal("each source column must be sent once per page")
		}
	}
	reply, _ = browseTableSelection(t, &b, "inputs&tx_index=0&formula_data=1&offset=1")
	assertTablePrior(t, reply, map[string]string{"length": "[42]", "item_count": "[1]"})
}

func TestTableFormulaWitnessPrefixes(t *testing.T) {
	b := blockView{verifiedRaw: []byte{4, 0, 1, 0xab, 2, 0xab, 0x11, 1, 0xff}, Transactions: []transactionView{
		{Segwit: true, Inputs: []inputView{{Witness: []string{"", "ab", "ab11", "ff"}}}},
	}}
	const base = "witnesses&tx_index=0&input_index=0&formula_data=1"
	for _, suffix := range []string{"&offset=3&limit=1", "&from=3", "&from=1&min.item_index=2&sort=item_index&order=desc&limit=1"} {
		reply, rows := browseTableSelection(t, &b, base+suffix)
		if len(rows) != 1 || rows[0]["item_index"] != 3 {
			t.Fatal(rows)
		}
		assertTablePrior(t, reply, map[string]string{
			"length": "[1,2,3]", "data_length": "[0,1,2]", "offset": "[1,2,4]", "data_offset": "[2,3,5]", "item_index": "[0,1,2]", "item_count": "[4,4,4]",
		})
	}
	_, rows := browseTableSelection(t, &b, base+"&offset=10")
	if len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestTableFormulaScriptPrefixes(t *testing.T) {
	b := blockView{verifiedRaw: []byte{0x01, 0x51, 0, 0xac, 0x4c}, Transactions: []transactionView{{Outputs: []outputView{{ScriptPubKey: "015100ac4c"}}}}}
	reply, rows := browseTableSelection(t, &b, "script&tx_index=0&output_index=0&formula_data=1&from=2")
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	assertTablePrior(t, reply, map[string]string{
		"length": "[2,1,1]", "data_length": "[1,0,null]", "opcode": "[1,0,172]",
	})
}

func TestTableFormulaSignedPrefixes(t *testing.T) {
	b := blockView{Transactions: []transactionView{{Version: -7, Segwit: true}, {Version: 2}, {Version: 2, Segwit: true}}}
	s := tableSheet{block: &b}
	start, err := s.orderedFields(context.Background(), "transactions", 0)
	if err != nil {
		t.Fatal(err)
	}
	for key, col := range tableSheetColumns["transactions"] {
		if col.numeric && string(start[key]) != "[]" {
			t.Fatal(key, start)
		}
	}
	columns, err := s.orderedFields(context.Background(), "transactions", 2)
	if err != nil {
		t.Fatal(err)
	}
	assertTablePrior(t, map[string]any{"ordered": columns}, map[string]string{"version": "[-7,2]", "flag": "[1,null]", "marker": "[0,null]"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.orderedFields(ctx, "transactions", 2); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestTableFormulaExactPrefixEncoding(t *testing.T) {
	// Deliberately exceed a machine word to check the numeric transport.
	b := blockView{Transactions: []transactionView{{Outputs: []outputView{{ValueSats: math.MaxUint64}, {ValueSats: 2}, {}}}}}
	reply, _ := browseTableSelection(t, &b, "outputs&tx_index=0&formula_data=1&offset=2")
	assertTablePrior(t, reply, map[string]string{"value_sats": `["18446744073709551615",2]`})
}
