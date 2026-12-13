package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkTableFormulaHash(t *testing.T, encoded string, want string) {
	t.Helper()
	raw, err := hex.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw)
	if got := reverseHex(digest[:]); got != want {
		t.Fatalf("hash of %d bytes = %s, want %s", len(raw), got, want)
	}
}

func TestTableFormulaHeadersWithoutBodies(t *testing.T) {
	header, next := testGenesisBlockPayload(t)[:80], mainnetBlockOne(t)[:80]
	g, n := hash256(header), hash256(next)
	a := &app{headersPath: filepath.Join(t.TempDir(), "headers"), shippedHashes: append(g[:], n[:]...)}
	if err := os.WriteFile(a.headersPath, header, 0600); err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	p := sheetBlocksGET(t, h, "formula_data=1")
	if len(p.Rows) != 2 || p.Rows[0].HeaderHex != genesisHeaderHex || p.Rows[0].BodyEnd != 0 || p.Rows[0].SheetBody != nil {
		t.Fatal("expected header alone at genesis", p.Rows)
	}
	checkTableFormulaHash(t, p.Rows[0].HeaderHex, p.Rows[0].Hash)
	if p.Rows[1].HeaderHex != "" || p.Rows[1].BodyEnd != 0 {
		t.Fatal("a shipped hash is not a header or a body")
	}
	for _, path := range []string{"/api/v1/table/blocks?", "/api/v1/table/block?height=0&view=transactions&"} {
		for _, arg := range []string{"formula_data=2", "formula_data=1&formula_data=0", "formula_data=1&sort=raw_hex"} {
			if w := indexInterfaceCall(h, "GET", path+arg, ""); w.Code != 400 {
				t.Fatal(arg, w.Code)
			}
		}
	}
}

func TestTableFormulaGenesis(t *testing.T) {
	a, raw := testAppWithGenesis(t)
	a.settings.NetworkDisabled = true
	h := indexInterfaceHandler(a)
	p := sheetBlocksGET(t, h, "formula_data=1")
	if len(p.Rows) != 1 || p.Rows[0].BodyEnd != len(raw) || p.Rows[0].HeaderHex != genesisHeaderHex {
		t.Fatal(p.Rows)
	}
	const path = "/api/v1/table/block?height=0&view=transactions"
	for _, url := range []string{path, path + "&formula_data=0", "/api/v1/table/blocks"} {
		w := indexInterfaceCall(h, "GET", url, "")
		if w.Code != 200 {
			t.Fatal(w.Body)
		}
		for _, name := range []string{"header_hex", "body_end", "raw_hex", "stripped_hex", "first_prev_txid", "first_prev_vout"} {
			if strings.Contains(w.Body.String(), name) {
				t.Fatalf("%s leaked %s", url, name)
			}
		}
	}
	w := indexInterfaceCall(h, "GET", path+"&formula_data=1", "")
	var data struct {
		Header  map[string]any
		Rows    []map[string]any
		BodyEnd int `json:"body_end"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Rows) != 1 || data.Header["header_hex"] != genesisHeaderHex || data.BodyEnd != len(raw) {
		t.Fatal(w.Body)
	}
	row := data.Rows[0]
	if row["raw_hex"] != hex.EncodeToString(raw[81:]) || row["stripped_hex"] != row["raw_hex"] ||
		row["first_prev_txid"] != strings.Repeat("0", 64) || row["first_prev_vout"] != float64(0xffffffff) {
		t.Fatal(row)
	}
	checkTableFormulaHash(t, row["raw_hex"].(string), row["wtxid"].(string))
	checkTableFormulaHash(t, row["stripped_hex"].(string), row["txid"].(string))
	w = indexInterfaceCall(h, "POST", "/api/v1/table/block/fetch", `{"height":0,"formula_data":true}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), genesisHeaderHex) || !strings.Contains(w.Body.String(), `"body_end":285`) {
		t.Fatal(w.Body)
	}
}

func TestTableFormulaWitnessTransaction(t *testing.T) {
	const hash = "00000000000000000000f94d8ede4628fbc8b4a5d707e3a6cef09b330b0e0d6b"
	raw, err := os.ReadFile("docs/bitmap-evidence/parcel-0-0/843701-" + hash + ".raw")
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseBlockDetailed(843701, hash, raw[:80], raw, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	// Damage an off-page offset. Sorting or filtering must not request its bytes.
	b.Transactions[0].wireOffset = -1
	for i, tx := range b.Transactions {
		if i == 0 || !tx.Segwit || tx.TxID == tx.WTxID {
			continue
		}
		query := fmt.Sprintf("transactions&formula_data=1&sort=tx_index&min.tx_index=0&offset=%d&limit=1", i)
		_, rows := browseTableSelection(t, &b, query)
		if len(rows) != 1 || rows[0]["tx_index"] != i {
			t.Fatal("unexpected sorted page")
		}
		row := rows[0]
		if row["first_prev_txid"] != tx.Inputs[0].PrevTxID || row["first_prev_vout"] != tx.Inputs[0].PrevVout ||
			row["raw_hex"] != hex.EncodeToString(raw[tx.wireOffset:tx.wireOffset+tx.Size]) ||
			len(row["stripped_hex"].(string)) != tx.StrippedSize*2 {
			t.Fatalf("incorrect wire data at transaction %d", i)
		}
		checkTableFormulaHash(t, row["raw_hex"].(string), tx.WTxID)
		checkTableFormulaHash(t, row["stripped_hex"].(string), tx.TxID)
		q := tableBlockQuery{view: "transactions", limit: 1}
		q.formulaData = true
		if err := q.populate(context.Background(), &b, map[string]any{}); err == nil {
			t.Fatal("bad offset accepted on page")
		}
		if err := tableFormulaTransaction(map[string]any{}, &tx, raw, tx.Size+tx.StrippedSize-1); err == nil {
			t.Fatal("oversized reply accepted")
		}
		return
	}
	t.Fatal("no witness spend in fixture")
}

func TestTableFormulaWitnessStack(t *testing.T) {
	const query = "witnesses&tx_index=0&input_index=0&limit=1"
	for _, tc := range []struct {
		raw         []byte
		stack       []string
		last, prior string
		n, m        int
	}{
		{[]byte{1, 0}, []string{""}, "", "", 0, 0},
		{[]byte{1, 1, 0x10}, []string{"10"}, "10", "", 1, 0},
		{[]byte{3, 0, 2, 0xab, 0x11, 1, 0x50}, []string{"", "ab11", "50"}, "50", "ab", 1, 2},
	} {
		b := blockView{verifiedRaw: tc.raw, Transactions: []transactionView{{Segwit: true, Inputs: []inputView{{Witness: tc.stack}}}}}
		_, rows := browseTableSelection(t, &b, query+"&formula_data=1")
		row := rows[0]
		if row["last_item_prefix"] != tc.last || row["penultimate_item_prefix"] != tc.prior || row["last_item_length"] != tc.n || row["penultimate_item_length"] != tc.m {
			t.Fatal(row)
		}
		_, rows = browseTableSelection(t, &b, query)
		if _, ok := rows[0]["last_item_prefix"]; ok {
			t.Fatal("stack details require opt-in")
		}
	}
}
