package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const bitcoinFieldRoute = "/api/v1/table/bitcoin-fields"

func tableBodyFixture(t testing.TB, n int) (*app, []byte) {
	t.Helper()
	a, headers, _ := tableHashFixture(t)
	for h := 0; h < n; h++ {
		raw, err := os.ReadFile(fmt.Sprintf("experiment-b/fixtures/%d.raw", h))
		if err != nil {
			t.Fatal(err)
		}
		installTableBody(t, a, raw)
	}
	return a, headers
}
func installTableBody(t testing.TB, a *app, raw []byte) {
	t.Helper()
	root := filepath.Join(a.dataDir, "indexes", "sources")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw[:80])
	if err := os.WriteFile(filepath.Join(root, reverseHex(digest[:])+".block"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func bitcoinSaveJSON(from, to int, fields []string, previous string) string {
	b, _ := json.Marshal(map[string]any{"from": from, "to": to, "fields": fields, "previous": previous})
	return string(b)
}
func bitcoinFieldsCall(t testing.TB, h http.Handler, query, body string, status int) bitcoinFieldResult {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	if query != "" {
		query = "?" + query
	}
	w := indexInterfaceCall(h, method, bitcoinFieldRoute+query, body)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected %d got %d for %s: %.600s", status, w.Code, query, w.Body.String())
	}
	var r bitcoinFieldResult
	if status == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || r.Message == "" || r.Rows == nil || r.Coverage == nil || r.Gaps == nil || r.Network != "mainnet" {
			t.Fatalf("invalid response: %v %.600s", err, w.Body.String())
		}
		if r.State != "empty" && !recipeStoreHashValid(r.Revision) {
			t.Fatal("missing revision")
		}
	}
	return r
}
func TestBitcoinFieldsRestart(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.State != "empty" || got.Revision != "" {
		t.Fatal(got)
	}
	saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, bitcoinFieldNames, ""), 200)
	if saved.State != "ready" || !reflect.DeepEqual(saved.Fields, bitcoinFieldNames) || !reflect.DeepEqual(saved.Coverage, []bitcoinSpan{{0, 1}}) || saved.Counts["transactions"] != 2 || saved.Counts["outputs"] != 2 || saved.Counts["operations"] == 0 {
		t.Fatal(saved)
	}
	for i := 0; i < 2; i++ {
		target, err := a.blockHashTarget(int64(i))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block")); err != nil {
			t.Fatal(err)
		}
	}
	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	restarted := indexInterfaceHandler(b)
	if got := bitcoinFieldsCall(t, restarted, "", "", 200); !reflect.DeepEqual(saved, got) {
		t.Fatal("restart", got)
	}
	page := func(q string) bitcoinFieldResult {
		return bitcoinFieldsCall(t, restarted, "revision="+saved.Revision+"&"+q, "", 200)
	}
	if got := page("scope=header"); got.Total != 2 || got.Rows[0]["transaction_count"] != float64(1) || got.Rows[1]["previous_hash"] != genesisHashDisplay {
		t.Fatal(got)
	}
	raw, err := os.ReadFile("experiment-b/fixtures/1.raw")
	if err != nil {
		t.Fatal(err)
	}
	if got := page("scope=block&offset=1"); got.Total != 2 || len(got.Rows) != 1 || got.Rows[0]["block_hex"] != hex.EncodeToString(raw) {
		t.Fatal(got)
	}
	tx := page("scope=transactions&height=1")
	if len(tx.Rows) != 1 || tx.Rows[0]["offset"] != float64(81) || tx.Rows[0]["coinbase"] != true {
		t.Fatal(tx)
	}
	id := tx.Rows[0]["txid"].(string)
	if lookup := page("txid=" + id); !reflect.DeepEqual(lookup.Rows, tx.Rows) {
		t.Fatal(lookup)
	}
	out := page("txid=" + id + "&vout=0")
	if out.SpendStatus != "unspent" || out.AsOf == nil || *out.AsOf != 1 || len(out.Rows) != 1 || out.Rows[0]["value_sats"] != 5e9 || out.Rows[0]["script_pubkey"] == "" || out.Rows[0]["output_index"] != float64(0) {
		t.Fatal(out)
	}
	if got := page("height=1&tx_index=0&input_index=0"); got.Input["coinbase"] != true || got.SpendStatus != "unknown" || len(got.Spends) > 0 {
		t.Fatal(got)
	}
	if got := page("scope=operations&height=1&limit=1"); got.Next != 1 || got.Rows[0]["token_index"] != float64(0) || got.Rows[0]["input_index"] != float64(0) {
		t.Fatal(got)
	}
	if got := page("scope=outputs&height=0"); got.Rows[0]["spendable"] != false || got.Rows[0]["offset"] != float64(205) {
		t.Fatal(got)
	}
	if got := page("scope=witnesses&height=1"); got.Total != 0 || got.State != "ready" {
		t.Fatal(got)
	}
	if got := bitcoinFieldsCall(t, restarted, "", bitcoinSaveJSON(0, 1, []string{"header", "transactions", "inputs", "outputs", "value_sats"}, saved.Revision), 200); got.State != "ready" || got.Counts["outputs"] != 2 {
		t.Fatal("could not re-index from offline raw data", got)
	}
}

func TestBitcoinFieldsProjection(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header", "transactions", "inputs", "outputs"}, ""), 200)
	if saved.State != "partial" || !reflect.DeepEqual(saved.Gaps, []bitcoinSpan{{2, 2}}) || saved.Counts["block"] != 0 || saved.Counts["header"] != 3 {
		t.Fatal(saved)
	}
	page := func(q string) bitcoinFieldResult {
		return bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&"+q, "", 200)
	}
	got := page("scope=outputs&height=1")
	if len(got.Rows) != 1 || got.Rows[0]["value_sats"] != nil || got.Rows[0]["script_pubkey"] != nil {
		t.Fatal(got)
	}
	id := got.Rows[0]["txid"].(string)
	if got := page("txid=" + id + "&vout=0"); got.SpendStatus != "unknown" || len(got.Rows) != 1 || len(got.Spends) != 0 {
		t.Fatal(got)
	}
	if got := page("scope=header&height=2"); got.Rows[0]["transaction_count"] != nil || got.Rows[0]["length"] != nil {
		t.Fatal(got)
	}
	if got := page("scope=transactions&height=2"); got.Total != 0 || got.State != "partial" {
		t.Fatal(got)
	}
	bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&scope=block", "", 400)
	header := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, saved.Revision), 200)
	if header.State != "ready" || header.Counts["header"] != 3 || header.Counts["outputs"] != 0 || header.Counts["block"] != 0 {
		t.Fatal(header)
	}
	bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&scope=header", "", 409)
	if got := bitcoinFieldsCall(t, h, "revision="+header.Revision+"&scope=header", "", 200); got.Rows[0]["transaction_count"] != nil {
		t.Fatal(got)
	}
}

func TestBitcoinFieldsOptimisticSave(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	done := make(chan int, 2)
	var start sync.WaitGroup
	start.Add(1)
	for i := 0; i < 2; i++ {
		go func(i int) {
			start.Wait()
			w := indexInterfaceCall(h, "POST", bitcoinFieldRoute, bitcoinSaveJSON(i, i, bitcoinFieldNames, first.Revision))
			done <- w.Code
		}(i)
	}
	start.Done()
	if x, y := <-done, <-done; !(x == 200 && y == 409 || x == 409 && y == 200) {
		t.Fatal("expected one winner and one conflict", x, y)
	}
	saved := bitcoinFieldsCall(t, h, "", "", 200)
	if saved.State != "ready" || saved.From != saved.To || saved.Revision == first.Revision {
		t.Fatal(saved)
	}
	bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 3, bitcoinFieldNames, saved.Revision), 409)
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != saved.Revision {
		t.Fatal("failed request changed saved data", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := a.saveBitcoinFields(ctx, &bitcoinFieldRequest{From: &saved.From, To: &saved.To, Fields: []string{"header"}, Previous: &saved.Revision}); err == nil {
		t.Fatal("cancelled write accepted")
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != saved.Revision {
		t.Fatal("cancelled request changed saved data", got)
	}
	all := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, bitcoinFieldNames, saved.Revision), 200)
	damaged := bytes.Clone(headers)
	damaged[100] ^= 0x80
	if err := os.WriteFile(a.headersPath, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if got := bitcoinFieldsCall(t, h, "revision="+all.Revision+"&scope=transactions", "", 200); got.State != "stale" || len(got.Rows) != 0 {
		t.Fatal(got)
	}
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.State != "partial" || got.Revision != all.Revision {
		t.Fatal(got)
	}
}

func TestBitcoinFieldsInvalidQueries(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	bad := []string{
		`{"fields":["header"],"from":0,"to":0}`,
		`{"fields":["header"],"from":0,"to":0,"previous":"","previous":""}`,
		`{"fields":["header"],"from":0,"to":0,"Previous":""}`,
		bitcoinSaveJSON(0, 1, []string{"transactions"}, ""),
		bitcoinSaveJSON(0, 1, []string{"header", "inputs"}, ""),
		bitcoinSaveJSON(0, 1, []string{"header", "header"}, ""),
		bitcoinSaveJSON(0, 1, []string{"header", "operations"}, ""),
		bitcoinSaveJSON(0, 1, []string{"header", "not_a_field"}, ""),
		bitcoinSaveJSON(0, 512, bitcoinFieldNames, ""), bitcoinSaveJSON(-1, 0, bitcoinFieldNames, ""),
	}
	for _, b := range bad {
		bitcoinFieldsCall(t, h, "", b, 400)
	}
	saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, bitcoinFieldNames, ""), 200)
	ref := "revision=" + saved.Revision + "&"
	for _, q := range []string{"scope=header", "revision=abc", ref + "txid=a", ref + "height=0", ref + "height=4&scope=header", ref + "scope=transactions&limit=0", ref + "scope=outputs&scope=inputs", ref + "scope=outputs&tx_index=1", ref + "txid=" + strings.Repeat("a", 64) + "&vout=-1", ref + "bogus=1"} {
		bitcoinFieldsCall(t, h, q, "", 400)
	}
}

// Check the full HTTP path on an optional mainnet SegWit fixture. Only the
// exact verification window is copied from a user-specified local header
// source into the test directory. The original profile is never opened.
func TestBitcoinFieldsMainnetWitness(t *testing.T) {
	headers := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if headers == "" {
		t.Skip("set GATEWAY_TABLE_TEST_HEADERS to a local mainnet headers.bin covering 908657")
	}
	raw, err := os.ReadFile("experiment-b/fixtures/908657.raw")
	if os.IsNotExist(err) {
		t.Skip("optional 908657.raw unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	a, _ := tableBodyFixture(t, 0)
	const height = 908657
	testBitcoinHeaders(t, a, headers, height)
	installTableBody(t, a, raw)
	digest := hash256(raw[:80])
	block, err := parseBlockDetailed(height, reverseHex(digest[:]), raw[:80], raw, "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	var spendTx, spendInput int
	found := false
	ids := map[string]int{}
	for i, tx := range block.Transactions {
		for k, in := range tx.Inputs {
			if _, ok := ids[in.PrevTxID]; ok {
				spendTx, spendInput, found = i, k, true
				break
			}
		}
		ids[tx.TxID] = i
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no same-block funding found")
	}
	in := block.Transactions[spendTx].Inputs[spendInput]
	fundingTx := ids[in.PrevTxID]
	expected := block.Transactions[fundingTx].Outputs[in.PrevVout]
	for _, selection := range [][]string{bitcoinFieldNames, {"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey", "witnesses", "script_sig", "operations"}} {
		h := indexInterfaceHandler(a)
		prev := bitcoinFieldsCall(t, h, "", "", 200)
		start := time.Now()
		saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(height, height, selection, prev.Revision), 200)
		duration := time.Since(start)
		if saved.State != "ready" || saved.Counts["transactions"] != 3113 || saved.Counts["witnesses"] == 0 || saved.Counts["operations"] == 0 {
			t.Fatal(saved)
		}
		start = time.Now()
		b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
		h = indexInterfaceHandler(b)
		page := func(q string) bitcoinFieldResult {
			return bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&"+q, "", 200)
		}
		tx := page("scope=transactions&offset=0&limit=2")
		cold := time.Since(start)
		if tx.State != "ready" || tx.Total != 3113 || len(tx.Rows) != 2 || tx.Rows[0]["offset"] != float64(83) || tx.Rows[1]["offset"] != float64(461) {
			t.Fatal(tx)
		}
		start = time.Now()
		row := page(fmt.Sprintf("txid=%s&vout=%d", in.PrevTxID, in.PrevVout))
		warm := time.Since(start)
		t.Logf("stored %v in %d bytes, save %s, cold %s, warm %s, funding %d:%d spent at %d:%d", saved.Counts, saved.Bytes, duration, cold, warm, fundingTx, in.PrevVout, spendTx, spendInput)
		if row.SpendStatus != "spent" || len(row.Rows) != 1 || len(row.Spends) != 1 || row.Rows[0]["tx_index"] != float64(fundingTx) || row.Rows[0]["value_sats"] != float64(expected.ValueSats) || row.Rows[0]["script_pubkey"] != expected.ScriptPubKey || row.Spends[0]["tx_index"] != float64(spendTx) || row.Spends[0]["input_index"] != float64(spendInput) {
			t.Fatal(row)
		}
		reverse := page(fmt.Sprintf("height=%d&tx_index=%d&input_index=%d", height, spendTx, spendInput))
		if reverse.SpendStatus != "spent" || !reflect.DeepEqual(row.Rows, reverse.Rows) || !reflect.DeepEqual(row.Spends, reverse.Spends) || !reflect.DeepEqual(reverse.Input, row.Spends[0]) {
			t.Fatal(reverse)
		}
		w := page("scope=witnesses&offset=0&limit=1")
		if len(w.Rows) != 1 || w.Rows[0]["data"] != block.Transactions[0].Inputs[0].Witness[0] || w.Rows[0]["item_index"] != float64(0) {
			t.Fatal(w)
		}
		ops := page("scope=operations&limit=500")
		truncated := false
		for _, o := range ops.Rows {
			off := int(o["offset"].(float64))
			size := int(o["length"].(float64))
			if o["token_bytes"] != hex.EncodeToString(raw[off:off+size]) {
				t.Fatal("operation bytes moved", o)
			}
			if off == 184 && o["error"] == "incomplete data push" {
				truncated = true
			}
		}
		if !truncated {
			t.Fatal("incomplete data push lost its original offset")
		}
	}
}

func testBitcoinHeaders(t *testing.T, a *app, path string, height int64) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	offset := max(int64(0), height-2016) * 80
	window := make([]byte, (height+1)*80-offset)
	if _, err = file.ReadAt(window, offset); err != nil {
		t.Fatal(err)
	}
	dst, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = dst.WriteAt(window, offset); err != nil {
		t.Fatal(err)
	}
	if err = dst.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBitcoinFieldsDamageAndRebuild(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	for _, selection := range [][]string{bitcoinFieldNames, {"header", "transactions", "inputs", "outputs", "value_sats", "script_sig", "script_pubkey", "operations"}} {
		prev := bitcoinFieldsCall(t, h, "", "", 200)
		saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, selection, prev.Revision), 200)
		path, err := a.bitcoinFieldPath()
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		damage := func(damaged []byte, state string) {
			t.Helper()
			if err := os.WriteFile(path, damaged, 0600); err != nil {
				t.Fatal(err)
			}
			bad := bitcoinFieldsCall(t, h, "", "", 200)
			if bad.State != state || bad.Revision != recipeStoreHash(damaged) || len(bad.Coverage) != 0 || len(bad.Rows) != 0 || len(bad.Fields) != 0 {
				t.Fatal("invalid snapshot supplied values", bad)
			}
			bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&scope=inputs", "", 409)
			bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, selection, saved.Revision), 409)
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, damaged) {
				t.Fatal("old writer overwrote damaged file", err)
			}
			restored := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, selection, bad.Revision), 200)
			if !reflect.DeepEqual(saved, restored) {
				t.Fatal("explicit rebuild changed the saved result", restored)
			}
			if got := bitcoinFieldsCall(t, h, "", "", 200); !reflect.DeepEqual(saved, got) {
				t.Fatal("restored result could not be verified", got)
			}
		}
		if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != saved.Revision {
			t.Fatal(got)
		}
		bad := bytes.Clone(original)
		bad[len(bad)/2] ^= 0x80
		damage(bad, "damaged")
		damage(original[:len(original)-1], "damaged")
		damage(nil, "damaged")
		mutate := func(edit func(*bitcoinFieldSet), state string) {
			t.Helper()
			snap, err := decodeBitcoinFields(context.Background(), original)
			if err != nil {
				t.Fatal(err)
			}
			edit(snap)
			rehashed, err := snap.encode()
			if err != nil {
				t.Fatal(err)
			}
			damage(rehashed, state)
		}
		mutate(func(s *bitcoinFieldSet) { s.meta.Schema++ }, "stale")
		mutate(func(s *bitcoinFieldSet) { s.meta.Verifier++ }, "stale")
		mutate(func(s *bitcoinFieldSet) { s.txOrder[0] = s.txOrder[1] }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.inputOrder[0] = 99999 }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.headers[1].Start[0] = 0 }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.transactions[1].TxID[7] ^= 1 }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.operations[1]++ }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.outputs[0].Script.Blob = 99_999 }, "damaged")
		mutate(func(s *bitcoinFieldSet) { s.amounts[0] = 100 }, "damaged")
		if len(selection) == len(bitcoinFieldNames) {
			mutate(func(s *bitcoinFieldSet) { s.blobs[120] ^= 1 }, "damaged")
		}
	}
}

func TestBitcoinFieldsTimelinePinsAndOfflineFolder(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	chosen := t.TempDir()
	if _, err := setGatewayIndexFolder(a.dataDir, chosen); err != nil {
		t.Fatal(err)
	}
	target := hash256(headers[80:160])
	var in map[string]any
	if err := json.Unmarshal([]byte(bitcoinSaveJSON(0, 1, bitcoinFieldNames, "")), &in); err != nil {
		t.Fatal(err)
	}
	save := func(code int) bitcoinFieldResult {
		t.Helper()
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return bitcoinFieldsCall(t, h, "", string(raw), code)
	}
	in["from_hash"], in["to_hash"] = genesisHashDisplay, reverseHex(target[:])
	saved := save(200)
	in["previous"] = saved.Revision
	in["to_hash"] = genesisHashDisplay
	save(409)
	in["from_hash"] = "junk"
	save(400)
	root, err := gatewayIndexRoot(a.dataDir)
	if err != nil || filepath.Dir(root) != chosen {
		t.Fatal("wrong index folder", root, err)
	}
	if _, err = setGatewayIndexFolder(a.dataDir, t.TempDir()); err == nil {
		t.Fatal("index folder changed after publishing fields")
	}
	backup := root + "-offline"
	if err = os.Rename(root, backup); err != nil {
		t.Fatal(err)
	}
	bitcoinFieldsCall(t, h, "", "", 503)
	if err = os.Rename(backup, root); err != nil {
		t.Fatal(err)
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); !reflect.DeepEqual(got, saved) {
		t.Fatal("index was not restored", got)
	}
}

// The fixture is an authentic spend from block 170. Its funding transaction
// predates the saved range. A missing funding value must not become zero.
func TestBitcoinFieldsHistoricalSpend(t *testing.T) {
	raw, err := hex.DecodeString(recipeVerifiedBlock170Hex)
	if err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw[:80])
	b, err := parseBlockDetailed(170, reverseHex(digest[:]), raw[:80], raw, "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	selection := []string{"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"}
	fields, err := parseBitcoinFields(selection)
	if err != nil {
		t.Fatal(err)
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(170, 170, fields), headers: []bitcoinHeaderRecord{{Header: [80]byte(raw)}}}
	if err = s.addBody(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	s.txOrder = bitcoinOrder(len(s.transactions), s.txLess)
	s.inputOrder = bitcoinOrder(len(s.inputs), s.inputLess)
	buf, err := s.encode()
	if err != nil {
		t.Fatal(err)
	}
	s, err = decodeBitcoinFields(context.Background(), buf)
	if err != nil {
		t.Fatal(err)
	}
	reverse := emptyBitcoinResult()
	s.summary(&reverse)
	if err = s.query(bitcoinFieldQuery{height: 170, tx: 1, input: 0, vout: -1}, &reverse); err != nil {
		t.Fatal(err)
	}
	if reverse.SpendStatus != "spent" || len(reverse.Rows) != 0 || len(reverse.Spends) != 1 || reverse.Input["prev_txid"] != b.Transactions[1].Inputs[0].PrevTxID ||
		reverse.Spends[0]["txid"] != "f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16" {
		t.Fatal(reverse)
	}
	// An outpoint has multiple historical occurrences. Keep all positions, in
	// wire order, and never attribute a spend to a guessed creation.
	s.transactions[0].TxID = s.transactions[1].TxID
	s.txOrder = bitcoinOrder(len(s.transactions), s.txLess)
	dup := emptyBitcoinResult()
	s.summary(&dup)
	if err = s.query(bitcoinFieldQuery{height: -1, lookup: true, txid: s.transactions[0].TxID, vout: -1}, &dup); err != nil {
		t.Fatal(err)
	}
	if len(dup.Rows) != 2 || dup.Rows[0]["tx_index"] != uint32(0) || dup.Rows[1]["tx_index"] != uint32(1) {
		t.Fatal(dup)
	}
	dup = emptyBitcoinResult()
	s.outpoint(s.transactions[0].TxID, 0, &dup)
	if dup.SpendStatus != "ambiguous" || len(dup.Rows) != 2 {
		t.Fatal(dup)
	}
}

func TestBitcoinFieldsSelectionCombinations(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	ctx := context.Background()
	for mask := bitcoinFields(1); mask < 1<<len(bitcoinFieldNames); mask++ {
		fields, err := parseBitcoinFields(mask.names())
		if err != nil {
			continue
		}
		if fields != mask {
			t.Fatal("selection mismatch", fields, mask)
		}
		s, err := a.collectBitcoinFields(ctx, newBitcoinFieldMeta(0, 2, fields), nil)
		if err != nil {
			t.Fatal(fields.names(), err)
		}
		b, err := s.encode()
		if err != nil {
			t.Fatal(fields.names(), err)
		}
		reopened, err := decodeBitcoinFields(ctx, b)
		if err != nil {
			t.Fatal(fields.names(), err)
		}
		if reopened.meta.Fields != fields {
			t.Fatal("wrong fields", reopened.meta.Fields)
		}
		r := emptyBitcoinResult()
		reopened.summary(&r)
		for scope, total := range r.Counts {
			if !fields.has(scope) {
				continue
			}
			q := bitcoinFieldQuery{scope: scope, height: -1, limit: 500}
			r.Rows = []bitcoinRow{}
			if err := reopened.query(q, &r); err != nil || r.Total != total || len(r.Rows) != total {
				t.Fatal(fields.names(), scope, r.Total, total, err)
			}
		}
	}
}

func bitcoinBackfillJSON(from, to int, fields []string, previous string) string {
	return strings.Replace(bitcoinSaveJSON(from, to, fields, previous), "{", "{\"mode\":\"backfill\",", 1)
}

func TestBitcoinFieldsBackfill(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	links := []string{"header", "transactions", "inputs", "outputs"}
	amounts := []string{"header", "transactions", "outputs", "value_sats"}
	scripts := []string{"header", "transactions", "outputs", "script_pubkey", "operations"}
	save := func(from, to int, fields []string, old bitcoinFieldResult) bitcoinFieldResult {
		t.Helper()
		return bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(from, to, fields, old.Revision), 200)
	}
	page := func(saved bitcoinFieldResult, q string) bitcoinFieldResult {
		t.Helper()
		got := bitcoinFieldsCall(t, h, "revision="+saved.Revision+"&"+q, "", 200)
		if !reflect.DeepEqual(saved.FieldCoverage, got.FieldCoverage) || got.Revision != saved.Revision || got.State != saved.State {
			t.Fatal("page coverage changed", got)
		}
		return got
	}
	bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(0, 1, links, ""), 409)
	before := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, links, ""), 200)
	once := save(1, 1, amounts, before)
	if once.State != "partial" || once.From != 0 || once.To != 1 || !reflect.DeepEqual(once.Coverage, []bitcoinSpan{{1, 1}}) || !reflect.DeepEqual(once.FieldCoverage["inputs"], []bitcoinSpan{{0, 1}}) || !reflect.DeepEqual(once.FieldCoverage["value_sats"], []bitcoinSpan{{1, 1}}) {
		t.Fatal(once)
	}
	if got := save(1, 1, amounts, once); !reflect.DeepEqual(got, once) {
		t.Fatal("repeated backfill accumulated duplicated segments", once, got)
	}
	bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(0, 2, amounts, once.Revision), 409)
	bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, amounts, before.Revision), 409)
	bitcoinFieldsCall(t, h, "revision="+before.Revision+"&scope=outputs", "", 409)
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	outs := page(once, "scope=outputs")
	if outs.Total != 2 || len(outs.Rows) != 2 || outs.Rows[0]["value_sats"] != nil || outs.Rows[1]["value_sats"] != 5e9 || outs.Rows[1]["script_pubkey"] != nil {
		t.Fatal(outs)
	}
	id := outs.Rows[1]["txid"].(string)
	if got := page(once, "txid="+id); got.Total != 1 || got.Rows[0]["height"] != float64(1) {
		t.Fatal("duplicate TXID from superseded segment", got)
	}
	if got := page(once, "scope=transactions&offset=1&limit=1"); got.Total != 2 || got.Rows[0]["height"] != float64(1) {
		t.Fatal("wrong effective page", got)
	}
	if got := page(once, "txid="+id+"&vout=0"); got.SpendStatus != "unspent" || got.Rows[0]["value_sats"] != 5e9 {
		t.Fatal("amount and spend are independent", got)
	}
	twice := save(0, 0, scripts, once)
	if twice.State != "partial" || len(twice.Coverage) != 0 || !reflect.DeepEqual(twice.FieldCoverage["script_pubkey"], []bitcoinSpan{{0, 0}}) {
		t.Fatal(twice)
	}
	if got := page(twice, "txid="+id+"&vout=0"); got.SpendStatus != "unspent" || got.Rows[0]["script_pubkey"] != nil {
		t.Fatal(got)
	}
	if got := page(twice, "scope=operations&height=1"); got.Total != 0 || len(got.Rows) != 0 {
		t.Fatal(got)
	}
	if got := page(twice, "scope=operations&height=0"); got.Total < 1 || got.Rows[0]["output_index"] != float64(0) {
		t.Fatal(got)
	}
	if got := page(twice, "scope=outputs&height=0"); got.Rows[0]["script_pubkey"] == nil || got.Rows[0]["value_sats"] != nil {
		t.Fatal(got)
	}
	all := save(0, 1, bitcoinFieldNames, twice)
	if all.State != "ready" || all.Counts["block"] != 2 || all.Counts["outputs"] != 2 || all.Counts["inputs"] != 2 || all.Counts["script_pubkey"] != 2 || all.Counts["value_sats"] != 2 {
		t.Fatal(all)
	}
	if got := page(all, "scope=block"); len(got.Rows) != 2 || got.Rows[1]["block_hex"] == nil {
		t.Fatal(got)
	}
	if got := page(all, "txid="+id+"&vout=0"); got.SpendStatus != "unspent" || got.Rows[0]["script_pubkey"] == nil {
		t.Fatal(got)
	}
	// A conventional full replacement is still supported after backfills.
	replacement := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, links, all.Revision), 200)
	if !reflect.DeepEqual(before, replacement) {
		t.Fatal("replace did not reset the backfilled fields", replacement)
	}
}

func TestBitcoinFieldsBackfillSparseSourcesAndConflicts(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	links := []string{"header", "transactions", "inputs", "outputs"}
	saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, links, ""), 200)
	if saved.State != "partial" || !reflect.DeepEqual(saved.FieldCoverage["transactions"], []bitcoinSpan{{0, 0}}) {
		t.Fatal(saved)
	}
	raw, err := os.ReadFile("experiment-b/fixtures/1.raw")
	if err != nil {
		t.Fatal(err)
	}
	installTableBody(t, a, raw)
	filled := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, links, saved.Revision), 200)
	if filled.State != "partial" || !reflect.DeepEqual(filled.Gaps, []bitcoinSpan{{2, 2}}) || filled.Counts["transactions"] != 2 {
		t.Fatal(filled)
	}
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	if got := bitcoinFieldsCall(t, h, "", "", 200); !reflect.DeepEqual(got, filled) {
		t.Fatal("cold backfill verification", got)
	}
	info := bitcoinFieldsCall(t, h, "scope=outputs&height=1&revision="+filled.Revision, "", 200)
	id := info.Rows[0]["txid"].(string)
	if got := bitcoinFieldsCall(t, h, "revision="+filled.Revision+"&txid="+id+"&vout=0", "", 200); got.SpendStatus != "unknown" {
		t.Fatal("missing future data should be unknown", got)
	}
	// A missing source for a new layer cannot erase already verified links.
	target, err := a.blockHashTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block")); err != nil {
		t.Fatal(err)
	}
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	next := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, []string{"header", "transactions", "outputs", "value_sats"}, filled.Revision), 200)
	if !reflect.DeepEqual(next.FieldCoverage["inputs"], []bitcoinSpan{{0, 1}}) || next.Counts["outputs"] != 2 || len(next.FieldCoverage["value_sats"]) > 0 {
		t.Fatal("unavailable heights erased links", next)
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); !reflect.DeepEqual(got, next) {
		t.Fatal("missing-source replay", got)
	}
	path, err := a.bitcoinFieldPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	bad := bitcoinFieldsCall(t, h, "", "", 200)
	if bad.State != "damaged" || len(bad.FieldCoverage) != 0 {
		t.Fatal("invalidated overlay still visible", bad)
	}
	bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, links, bad.Revision), 409)
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != bad.Revision {
		t.Fatal("unsafe restoration", got)
	}
}

// Reproduce the historical outpoint from block 9 spent at 170:1:0. The two
// optional local sources are read-only. All publication happens in t.TempDir.
func TestBitcoinFieldsHistoricalBackfill(t *testing.T) {
	path, sample := os.Getenv("GATEWAY_TABLE_TEST_HEADERS"), os.Getenv("GATEWAY_TABLE_TEST_BODIES")
	if path == "" || sample == "" {
		t.Skip("set GATEWAY_TABLE_TEST_HEADERS and GATEWAY_TABLE_TEST_BODIES for the mainnet 0..170 sample")
	}
	a, _ := tableBodyFixture(t, 0)
	testBitcoinHeaders(t, a, path, 170)
	for height := int64(0); height <= 170; height++ {
		target, err := a.blockHashTarget(height)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(sample, target.HashDisplay+".block"))
		if err != nil {
			t.Fatal(err)
		}
		installTableBody(t, a, raw)
	}
	h := indexInterfaceHandler(a)
	links := []string{"header", "transactions", "inputs", "outputs"}
	start := time.Now()
	saved := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 170, links, ""), 200)
	t.Logf("0..170 links save %s, %d bytes, %v", time.Since(start), saved.Bytes, saved.Counts)
	if saved.State != "ready" || saved.Counts["transactions"] != 172 || saved.Counts["inputs"] != 172 || saved.Counts["outputs"] != 173 {
		t.Fatal(saved)
	}
	const id = "0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9"
	verify := func(snapshot bitcoinFieldResult, amount, script bool) {
		t.Helper()
		h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
		page := func(q string) bitcoinFieldResult {
			t.Helper()
			d := bitcoinFieldsCall(t, h, "revision="+snapshot.Revision+"&"+q, "", 200)
			if !reflect.DeepEqual(d.FieldCoverage, snapshot.FieldCoverage) || d.State != snapshot.State {
				t.Fatal("reopened coverage", d)
			}
			return d
		}
		found := page("txid=" + id + "&vout=0")
		reverse := page("height=170&tx_index=1&input_index=0")
		if found.SpendStatus != "spent" || len(found.Rows) != 1 || len(found.Spends) != 1 || found.Rows[0]["height"] != float64(9) || found.Spends[0]["height"] != float64(170) ||
			found.Spends[0]["tx_index"] != float64(1) || found.Spends[0]["input_index"] != float64(0) || !reflect.DeepEqual(found.Rows, reverse.Rows) ||
			!reflect.DeepEqual(reverse.Spends, found.Spends) || !reflect.DeepEqual(reverse.Input, found.Spends[0]) {
			t.Fatal("historical spend positions", found, reverse)
		}
		if (found.Rows[0]["value_sats"] != nil) != amount || (found.Rows[0]["script_pubkey"] != nil) != script ||
			amount && found.Rows[0]["value_sats"] != 5e9 || script && len(found.Rows[0]["script_pubkey"].(string)) != 134 {
			t.Fatal("incorrect projected fields", found)
		}
		if got := page("scope=transactions&offset=8&limit=3"); got.Total != 172 || len(got.Rows) != 3 || got.Rows[1]["txid"] != id {
			t.Fatal("cross-segment pagination", got)
		}
		unspent := page("scope=outputs&height=1").Rows[0]["txid"].(string)
		if got := page("txid=" + unspent + "&vout=0"); got.SpendStatus != "unspent" {
			t.Fatal("missing amounts must not mask complete input coverage", got)
		}
	}
	verify(saved, false, false)
	next := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(9, 9, []string{"header", "transactions", "outputs", "value_sats"}, saved.Revision), 200)
	if !reflect.DeepEqual(next.FieldCoverage["value_sats"], []bitcoinSpan{{9, 9}}) || !reflect.DeepEqual(next.FieldCoverage["inputs"], []bitcoinSpan{{0, 170}}) {
		t.Fatal(next)
	}
	verify(next, true, false)
	start = time.Now()
	last := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(9, 170, []string{"header", "transactions", "outputs", "script_pubkey"}, next.Revision), 200)
	t.Logf("9..170 scripts fill %s, %d bytes, %v", time.Since(start), last.Bytes, last.Counts)
	if !reflect.DeepEqual(last.FieldCoverage["script_pubkey"], []bitcoinSpan{{9, 170}}) || !reflect.DeepEqual(last.FieldCoverage["value_sats"], []bitcoinSpan{{9, 9}}) || last.Counts["inputs"] != 172 || last.Counts["outputs"] != 173 {
		t.Fatal(last)
	}
	verify(last, true, true)
}
