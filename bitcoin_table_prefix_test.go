package main

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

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
		if _, ok := reply["inputs_bytes"]; ok || rows[0]["sum_before"] != nil {
			t.Fatal("formula details require opt-in")
		}
	}
	// Reordering and skipping the first filtered result still counts every
	// preceding sibling in the transaction, including the removed rows.
	reply, rows := browseTableSelection(t, &b, base+"&formula_data=1&from=1&min.value_sats=8&sort=value_sats&order=desc&offset=1&limit=2")
	if reply["inputs_bytes"] != 338 || len(rows) != 2 || rows[0]["output_index"] != 4 || rows[1]["output_index"] != 2 {
		t.Fatal(reply)
	}
	for i, want := range []struct{ value, length, index string }{{"108", "544", "6"}, {"85", "270", "1"}} {
		sum := rows[i]["sum_before"].(map[string]string)
		if sum["value_sats"] != want.value || sum["length"] != want.length || sum["output_index"] != want.index {
			t.Fatal(i, sum)
		}
		if _, ok := sum["script_pubkey"]; ok {
			t.Fatal("non-numeric prefix")
		}
	}
	_, rows = browseTableSelection(t, &b, "inputs&tx_index=0&formula_data=1&offset=1")
	sum := rows[0]["sum_before"].(map[string]string)
	if sum["length"] != "42" || sum["item_count"] != "1" {
		t.Fatal(sum)
	}
}

func TestTableFormulaWitnessPrefixes(t *testing.T) {
	b := blockView{verifiedRaw: []byte{4, 0, 1, 0xab, 2, 0xab, 0x11, 1, 0xff}, Transactions: []transactionView{
		{Segwit: true, Inputs: []inputView{{Witness: []string{"", "ab", "ab11", "ff"}}}},
	}}
	const base = "witnesses&tx_index=0&input_index=0&formula_data=1"
	for _, suffix := range []string{"&offset=3&limit=1", "&from=3", "&from=1&min.item_index=2&sort=item_index&order=desc&limit=1"} {
		_, rows := browseTableSelection(t, &b, base+suffix)
		sum := rows[0]["sum_before"].(map[string]string)
		if sum["length"] != "6" || sum["data_length"] != "3" || sum["offset"] != "7" || sum["data_offset"] != "10" || sum["item_index"] != "3" || sum["item_count"] != "12" {
			t.Fatal(sum)
		}
	}
	_, rows := browseTableSelection(t, &b, base+"&offset=10")
	if len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestTableFormulaScriptPrefixes(t *testing.T) {
	b := blockView{verifiedRaw: []byte{0x01, 0x51, 0, 0xac, 0x4c}, Transactions: []transactionView{{Outputs: []outputView{{ScriptPubKey: "015100ac4c"}}}}}
	_, rows := browseTableSelection(t, &b, "script&tx_index=0&output_index=0&formula_data=1&from=2")
	first := rows[0]["sum_before"].(map[string]string)
	second := rows[1]["sum_before"].(map[string]string)
	if first["data_length"] != "1" || first["length"] != "3" || second["data_length"] != "" || second["length"] != "4" || second["opcode"] != "173" {
		t.Fatal(first, second)
	}
}

func TestTableFormulaSignedPrefixes(t *testing.T) {
	b := blockView{Transactions: []transactionView{{Version: -7, Segwit: true}, {Version: 2}, {Version: 2, Segwit: true}}}
	s := tableSheet{block: &b}
	rows := []tablePrefixTarget{{0, map[string]any{}}, {1, map[string]any{}}, {2, map[string]any{}}}
	if err := s.formulaPrefixes(context.Background(), "transactions", rows); err != nil {
		t.Fatal(err)
	}
	first := rows[0].row["sum_before"].(map[string]string)
	for key, col := range tableSheetColumns["transactions"] {
		if col.numeric && first[key] != "0" {
			t.Fatal(key, first)
		}
	}
	second := rows[1].row["sum_before"].(map[string]string)
	third := rows[2].row["sum_before"].(map[string]string)
	if second["version"] != "-7" || second["flag"] != "1" || third["version"] != "-5" || third["flag"] != "" || third["marker"] != "" {
		t.Fatal(second, third)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.formulaPrefixes(ctx, "transactions", rows); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestTableFormulaExactPrefixEncoding(t *testing.T) {
	// Deliberately exceed a machine word to check the numeric transport.
	b := blockView{Transactions: []transactionView{{Outputs: []outputView{{ValueSats: math.MaxUint64}, {ValueSats: 2}, {}}}}}
	_, rows := browseTableSelection(t, &b, "outputs&tx_index=0&formula_data=1&offset=2")
	raw, err := json.Marshal(rows[0]["sum_before"])
	if err != nil || !strings.Contains(string(raw), `"value_sats":"18446744073709551617"`) {
		t.Fatal(string(raw), err)
	}
}
