package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func tableNativeRequest(t *testing.T, handler http.Handler, height int64, query string, status int) map[string]any {
	t.Helper()
	url := fmt.Sprintf("/api/v1/table/block?height=%d&formula_data=1%s", height, query)
	result := indexInterfaceCall(handler, "GET", url, "")
	if result.Code != status {
		t.Fatalf("GET %s: got %d expected %d %.320s", url, result.Code, status, result.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(result.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if status != 200 && out["rows"] != nil {
		t.Fatal("stale rows returned")
	}
	return out
}

func withoutNativeSources(t *testing.T, a *app, heights ...int64) *app {
	t.Helper()
	for _, height := range heights {
		target, err := a.blockHashTarget(height)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block")); err != nil {
			t.Fatal(err)
		}
	}
	return &app{dataDir: a.dataDir, headersPath: a.headersPath}
}

func TestTableNativeSingleRangeAndUnavailableFields(t *testing.T) {
	for _, item := range []struct {
		fields   []string
		storage  string
		metadata bool
	}{
		{[]string{"header"}, "", false},
		{[]string{"header", "transactions"}, "", true},
		{[]string{"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"}, "", true},
		{[]string{"header", "block"}, "table-block", true},
		{[]string{"header", "transactions", "inputs", "outputs", "value_sats", "script_sig", "script_pubkey"}, "table-fields", true},
	} {
		a, _ := tableBodyFixture(t, 2)
		handler := indexInterfaceHandler(a)
		paths := []string{"", "&view=transactions", "&view=inputs&tx_index=0", "&view=outputs&tx_index=0", "&view=script&tx_index=0&output_index=0"}
		expected := map[string]map[string]any{}
		for _, path := range paths {
			expected[path] = tableNativeRequest(t, handler, 1, path, 200)
		}
		saved := bitcoinFieldsCall(t, handler, "", bitcoinSaveJSON(0, 2, item.fields, ""), 200)
		b := withoutNativeSources(t, a, 0, 1)
		h := indexInterfaceHandler(b)
		if rows := sheetBlocksGET(t, h, "from=2&to=2"); len(rows.Rows) != 1 || rows.Rows[0].SheetBody != nil {
			t.Fatal(rows)
		}
		list := sheetBlocksGET(t, h, "from=0&to=1&formula_data=1")
		for _, row := range list.Rows {
			if row.SheetHeader == nil || (row.SheetBody != nil) != item.metadata {
				t.Fatalf("wrong body metadata %v %+v", item.fields, row)
			}
			if item.metadata && (row.Count != 1 || row.CountOffset != 80 || row.BodyEnd != row.Length) {
				t.Fatal(row)
			}
		}
		if sorted := sheetBlocksGET(t, h, "from=0&to=2&min.transaction_count=1&sort=length"); (sorted.Total == 2) != item.metadata {
			t.Fatal(sorted)
		}
		for _, path := range paths {
			got := tableNativeRequest(t, h, 1, path, 200)
			if item.storage == "" {
				if got["state"] != "missing_body" || len(got["rows"].([]any)) != 0 {
					t.Fatal(got)
				}
				continue
			}
			if got["storage"] != item.storage || got["state"] != "ready" {
				t.Fatal(got)
			}
			want := expected[path]
			for _, key := range []string{"storage", "verification"} {
				delete(got, key)
				delete(want, key)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("changed native row %s\n%v\n%v", path, got, want)
			}
		}
		if got := tableNativeRequest(t, h, 2, "", 200); got["state"] != "missing_body" {
			t.Fatal(got)
		}
		target, err := b.blockHashTarget(1)
		if err != nil {
			t.Fatal(err)
		}
		if b.tableBlockCache.lookup(target).view.Hash != "" {
			t.Fatal("saved fields leaked into shared cache")
		}
		if _, err = b.tableOpenBlock(context.Background(), target, false); !errors.Is(err, errTableMissing) {
			t.Fatalf("general block reader consumed Table index: %v", err)
		}
		if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != saved.Revision {
			t.Fatal("changed saved range")
		}
	}
}

func TestTableNativeBackfilledBlockAndDamage(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, []string{"header", "block"}, first.Revision), 200)
	b := withoutNativeSources(t, a, 0, 1)
	h = indexInterfaceHandler(b)
	if got := tableNativeRequest(t, h, 0, "", 200); got["state"] != "missing_body" {
		t.Fatal(got)
	}
	if got := tableNativeRequest(t, h, 1, "", 200); got["storage"] != "table-block" {
		t.Fatal(got)
	}
	path, err := b.bitcoinFieldPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := sheetBlocksGET(t, h, "from=1&to=1"); got.Rows[0].SheetBody == nil {
		t.Fatal("missing metadata")
	}
	broken := bytes.Clone(raw)
	broken[len(broken)-100] ^= 1
	for _, data := range [][]byte{broken, raw[:len(raw)-1]} {
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		tableNativeRequest(t, h, 1, "", 409)
		if got := sheetBlocksGET(t, h, "from=1&to=1"); got.Rows[0].SheetBody != nil {
			t.Fatal("stale metadata")
		}
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(headers)
	changed[178] ^= 1
	if err = os.WriteFile(b.headersPath, changed, 0600); err != nil {
		t.Fatal(err)
	}
	tableNativeRequest(t, h, 1, "", 409)
	if got := sheetBlocksGET(t, h, "from=1&to=1"); got.Rows[0].SheetBody != nil {
		t.Fatal("changed suffix retained body")
	}
	if err = os.WriteFile(b.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	if got := tableNativeRequest(t, h, 1, "", 200); got["state"] != "ready" {
		t.Fatal(got)
	}
	tableNativeRequest(t, h, 1, "&block_hash="+genesisHashDisplay, 409)
}

func TestTableNativeOfflineSegment(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	service := newTableSegments(a)
	s, err := a.collectBitcoinFields(context.Background(), newBitcoinFieldMeta(0, 0, 3), nil)
	if err != nil {
		t.Fatal(err)
	}
	service.budget = s.size() + 1
	handler := http.HandlerFunc(service.handle)
	status := createSegment(t, handler, 0, 1, []string{"header", "block"})
	status = segmentCall(t, handler, status.step("advance"), 200)
	status = segmentCall(t, handler, status.step("advance"), 200)
	if status.Segments != 2 || status.State != "ready" {
		t.Fatal(status)
	}
	b := withoutNativeSources(t, a, 0, 1)
	h := indexInterfaceHandler(b)
	page := sheetBlocksGET(t, h, "from=0&to=2&formula_data=1")
	if len(page.Rows) != 3 || page.Rows[2].SheetBody != nil {
		t.Fatal(page)
	}
	for i, n := range []int{285, 215} {
		if page.Rows[i].SheetBody == nil || page.Rows[i].Count != 1 || page.Rows[i].Length != n {
			t.Fatal(page.Rows[i])
		}
	}
	if got := sheetBlocksGET(t, h, "from=0&to=2&min.transaction_count=1&sort=length"); got.Total != 2 || got.Rows[0].Height != 1 {
		t.Fatal(got)
	}
	for i := int64(0); i < 2; i++ {
		got := tableNativeRequest(t, h, i, "&view=transactions", 200)
		if got["storage"] != "table-segment-block" || got["total"] != float64(1) {
			t.Fatal(got)
		}
	}
	pin, err := b.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(status.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(pin.segmentBlobPath(head.Tail[1].Hash), 20); err != nil {
		t.Fatal(err)
	}
	after := sheetBlocksGET(t, h, "from=0&to=1")
	if after.Rows[0].SheetBody == nil || after.Rows[1].SheetBody != nil {
		t.Fatal("damaged segment leaked metadata")
	}
	tableNativeRequest(t, h, 1, "", 409)
	if got := tableNativeRequest(t, h, 0, "", 200); got["storage"] != "table-segment-block" {
		t.Fatal(got)
	}
}

func TestTableNativeWitness(t *testing.T) {
	headers := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if headers == "" {
		t.Skip("optional mainnet headers")
	}
	const height = 908657
	raw, err := os.ReadFile("experiment-b/fixtures/908657.raw")
	if os.IsNotExist(err) {
		// Also accept the explicit read-only mainnet archive used by the
		// column round-trip tests. Never write a fixture into the checkout.
		raw = rc9ArchiveSample(t, height).verifiedRaw
	} else if err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw[:80])
	original, err := parseBlockDetailed(height, reverseHex(digest[:]), raw[:80], raw, "source", false)
	if err != nil {
		t.Fatal(err)
	}
	txi, ini := 0, 0
	for i, tx := range original.Transactions {
		if i == 0 {
			continue
		}
		for k, in := range tx.Inputs {
			if len(in.Witness) > 1 {
				txi, ini = i, k
				break
			}
		}
		if txi != 0 {
			break
		}
	}
	if txi == 0 {
		t.Fatal("expected a non-coinbase spend with multiple witness items")
	}
	queries := []string{
		fmt.Sprintf("&view=transactions&offset=%d&limit=1", txi),
		fmt.Sprintf("&view=inputs&tx_index=%d&offset=%d&limit=1", txi, ini),
		fmt.Sprintf("&view=outputs&tx_index=%d&limit=3", txi),
		fmt.Sprintf("&view=witnesses&tx_index=%d&input_index=%d", txi, ini),
		fmt.Sprintf("&view=script&tx_index=%d&output_index=0", txi),
	}
	expected := map[string]map[string]any{}
	for _, last := range []string{"block", "witnesses", ""} {
		a, _ := tableBodyFixture(t, 0)
		testBitcoinHeaders(t, a, headers, height)
		installTableBody(t, a, raw)
		if len(expected) == 0 {
			direct := indexInterfaceHandler(a)
			for _, q := range queries {
				want := tableNativeRequest(t, direct, height, q, 200)
				if want["state"] != "ready" || len(want["rows"].([]any)) == 0 {
					t.Fatalf("missing source rows for %s", q)
				}
				delete(want, "storage")
				delete(want, "verification")
				expected[q] = want
			}
		}
		fields := []string{"header", "transactions", "inputs", "outputs", "script_sig", "script_pubkey", "value_sats"}
		if last != "" {
			fields = append(fields, last)
		}
		if last == "block" {
			fields = []string{"header", "block"}
		}
		bitcoinFieldsCall(t, indexInterfaceHandler(a), "", bitcoinSaveJSON(height, height, fields, ""), 200)
		b := withoutNativeSources(t, a, height)
		target, err := b.blockHashTarget(height)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := b.openSavedBitcoinTableBlock(context.Background(), target, new(nativeTableHint))
		if last == "" {
			if !errors.Is(err, errTableMissing) {
				t.Fatal("incomplete witness set", err)
			}
			got := tableNativeRequest(t, indexInterfaceHandler(b), height, queries[3], 200)
			if got["state"] != "missing_body" || len(got["rows"].([]any)) != 0 {
				t.Fatal("incomplete witness source was used")
			}
			continue
		}
		if err != nil || !bytes.Equal(restored.view.verifiedRaw, raw) {
			t.Fatalf("incorrect SegWit reconstruction %s: %v", last, err)
		}
		if restored.view.Verification.P2PChecksum {
			t.Fatal("invented peer checksum")
		}
		if !reflect.DeepEqual(original.Transactions, restored.view.Transactions) {
			t.Fatal("decoded transactions changed after reopening")
		}
		h := indexInterfaceHandler(b)
		for _, q := range queries {
			got := tableNativeRequest(t, h, height, q, 200)
			delete(got, "storage")
			delete(got, "verification")
			if !reflect.DeepEqual(got, expected[q]) {
				t.Fatalf("%s restored rows differ at %s", last, q)
			}
		}
		t.Logf("%s restored %d bytes with %d transactions", last, len(raw), len(restored.view.Transactions))
	}
}

func TestTableNativeCrossWindow(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	writer := indexInterfaceHandler(a)
	first := bitcoinFieldsCall(t, writer, "", bitcoinSaveJSON(0, 1, []string{"header", "block"}, ""), 200)
	reader := withoutNativeSources(t, a, 0, 1)
	h := indexInterfaceHandler(reader)
	const filtered = "from=0&to=1&min.transaction_count=1&sort=length"
	if got := sheetBlocksGET(t, h, filtered); got.Total != 2 {
		t.Fatal(got)
	}
	ctx := context.Background()
	reader.headerChainMu.RLock()
	page := reader.sheetSavedBodies(ctx)
	if page == nil {
		reader.headerChainMu.RUnlock()
		t.Fatal("expected a saved page")
	}
	body := page.at(0, hash256(headers[:80]))
	reader.headerChainMu.RUnlock()
	if body == nil || page.confirm() != nil {
		t.Fatal("initial metadata unavailable")
	}
	target, err := reader.blockHashTarget(0)
	if err != nil {
		t.Fatal(err)
	}
	var token nativeTableHint
	_, err = reader.openSavedBitcoinTableBlock(ctx, target, &token)
	if err != nil || token.stat == nil {
		t.Fatal("missing read generation", err)
	}

	// Replace the file in a separate app instance while the reader is
	// still preparing the original page. Neither rows nor counts are valid.
	next := bitcoinFieldsCall(t, writer, "", bitcoinSaveJSON(0, 1, []string{"header"}, first.Revision), 200)
	if page.confirm() == nil || token.confirm(reader) == nil {
		t.Fatal("old generation accepted")
	}
	if got := sheetBlocksGET(t, h, filtered); got.Total != 0 {
		t.Fatal("stale count after replacement")
	}
	if got := sheetBlocksGET(t, h, "from=0&to=1"); got.Rows[0].SheetBody != nil {
		t.Fatal("stale metadata")
	}
	if got := tableNativeRequest(t, h, 0, "", 200); got["state"] != "missing_body" {
		t.Fatal("stale transaction rows")
	}

	for i := 0; i < 2; i++ {
		raw, err := os.ReadFile(fmt.Sprintf("experiment-b/fixtures/%d.raw", i))
		if err != nil {
			t.Fatal(err)
		}
		installTableBody(t, a, raw)
	}
	third := bitcoinFieldsCall(t, writer, "", bitcoinSaveJSON(0, 1, []string{"header", "block"}, next.Revision), 200)
	withoutNativeSources(t, a, 0, 1)
	if got := sheetBlocksGET(t, h, filtered); got.Total != 2 {
		t.Fatal("metadata did not recover")
	}
	if got := tableNativeRequest(t, h, 0, "", 200); got["state"] != "ready" || got["storage"] != "table-block" {
		t.Fatal("rows did not recover")
	}
	if got := bitcoinFieldsCall(t, h, "", "", 200); got.Revision != third.Revision {
		t.Fatal("reader changed snapshot")
	}
}

func TestTableNativeExactColumns(t *testing.T) {
	for _, full := range []bool{false, true} {
		a, _ := tableBodyFixture(t, 2)
		fields := []string{"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"}
		if full {
			fields = append(fields, "script_sig")
		}
		bitcoinFieldsCall(t, indexInterfaceHandler(a), "", bitcoinSaveJSON(0, 1, fields, ""), 200)
		b := withoutNativeSources(t, a, 0, 1)
		bitcoinFieldCache.Lock()
		bitcoinFieldCache.set = nil
		bitcoinFieldCache.Unlock()
		for height := int64(0); height <= 1; height++ {
			target, err := b.blockHashTarget(height)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := b.openSavedBitcoinTableBlock(context.Background(), target, new(nativeTableHint))
			if !full {
				if !errors.Is(err, errTableMissing) {
					t.Fatal("incomplete columns returned a block", err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(fmt.Sprintf("experiment-b/fixtures/%d.raw", height))
			if err != nil || !bytes.Equal(raw, restored.view.verifiedRaw) {
				t.Fatal("serialized block mismatch", height, err)
			}
			t.Logf("height %d exact %d bytes from fields", height, len(raw))
		}
	}
}
