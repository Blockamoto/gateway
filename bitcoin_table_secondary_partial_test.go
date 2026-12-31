package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func secondaryListedSource(t *testing.T, h http.Handler, src secondarySource) secondaryOption {
	t.Helper()
	var list struct {
		Sources []secondaryOption `json:"sources"`
	}
	secondaryCall(t, h, secondaryRequest{Action: "sources"}, 200, &list)
	for _, item := range list.Sources {
		if item.secondarySource == src {
			return item
		}
	}
	t.Fatal("missing source", src, list)
	return secondaryOption{}
}

func TestSecondaryPartialLongRun(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	hash := hash256(headers[160:240])
	block := filepath.Join(a.dataDir, "indexes", "sources", reverseHex(hash[:])+".block")
	if err = os.Rename(block, block+".missing"); err != nil {
		t.Fatal(err)
	}
	run := createSegment(t, h, 0, 3, []string{"header", "transactions", "outputs", "value_sats"})
	request := func() secondaryRequest {
		return secondaryRequest{Action: "filter", Source: secondarySource{"segments", run.ID, run.Revision}, Table: "outputs", Field: "value_sats"}
	}
	if item := secondaryListedSource(t, h, request().Source); item.State != "active" || len(item.Coverage) != 0 {
		t.Fatal("empty run advertised rows", item)
	}
	secondaryCall(t, h, request(), 409, nil)
	check := func(stage, mode string) {
		t.Helper()
		q := request()
		listed := secondaryListedSource(t, h, q.Source)
		var desc secondaryDescription
		secondaryCall(t, h, secondaryRequest{Action: "describe", Source: q.Source}, 200, &desc)
		var page secondaryPage
		secondaryCall(t, h, q, 200, &page)
		state := "partial"
		if stage == "" {
			state = "ready"
		}
		if listed.State != state || listed.To != run.Through || desc.To != run.Through || page.To != run.Through ||
			!reflect.DeepEqual(listed.secondaryCoverage, desc.secondaryCoverage) || !reflect.DeepEqual(desc.secondaryCoverage, page.secondaryCoverage) ||
			page.SourceState != stage || page.Partial != (stage != "") || page.TargetTo != 3 || !slices.Equal(page.Coverage, []bitcoinSpan{{0, run.Through}}) ||
			page.Mode != mode || page.Total != run.Through+1 || int64(len(page.Rows)) != page.Total || page.Missing != 0 {
			t.Fatal("incorrect prefix", listed, desc, page)
		}
		for i, row := range page.Rows {
			if row.Location["height"] != float64(i) || row.Key.Value != "5000000000" {
				t.Fatal(row)
			}
		}
	}
	run = segmentCall(t, h, segmentLimit(run, 1), 200)
	check("active", "scan")
	old := request()
	secondaryBuildTest(t, h, old, "")
	check("active", "index")
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	manifest := secondaryManifest{Source: old.Source, Table: old.Table, Field: old.Field}
	index, err := loadSecondaryIndex(pin, old.Source, manifest.id())
	if err != nil || len(index.manifest.Pieces) != 1 {
		t.Fatal(index, err)
	}
	firstPath := secondaryShardPath(manifest.shardDir(pin), index.manifest.Pieces[0].Shard.Digest)
	before, err := os.Stat(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	run = segmentCall(t, h, run.step("advance"), 200)
	if run.State != "blocked" || run.Through != 1 {
		t.Fatal(run)
	}
	secondaryCall(t, h, old, 409, nil)
	check("blocked", "index")
	// A lookup does not authorize a history-dependent calculation or Find.
	scanRequest(t, h, run, "&scope=scan&height=0&parts=outputs", 409)
	segmentFindRequest(t, h, run, findForward, 409)
	r := makeRunExample("fields", "history", run.ToHash, int(run.To))
	runCall(t, h, tableRunsRoute, requestSegmentRun(r, "", run), 409)
	q := request()
	q.Limit = 1
	var page secondaryPage
	secondaryCall(t, h, q, 200, &page)
	if page.Next == "" {
		t.Fatal(page)
	}
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for i := 0; i < 2; i++ {
		secondaryCall(t, h, q, 409, nil)
		if item := secondaryListedSource(t, h, q.Source); item.State != "resume" || len(item.Coverage) != 0 {
			t.Fatal("unverified prefix", item)
		}
		run = segmentCall(t, h, run.step("resume"), 200)
	}
	check("active", "index")
	if err = os.Rename(block+".missing", block); err != nil {
		t.Fatal(err)
	}
	run = segmentCall(t, h, run.step("advance"), 200)
	if run.State != "ready" {
		t.Fatal(run)
	}
	secondaryCall(t, h, q, 409, nil)
	q.Source.Revision, q.Cursor = run.Revision, page.Next
	secondaryCall(t, h, q, 409, nil)
	check("", "index")
	if after, err := os.Stat(firstPath); err != nil || !os.SameFile(before, after) {
		t.Fatal("rewrote old keys", err)
	}
}

func TestSecondaryPartialGuard(t *testing.T) {
	for _, kind := range []string{"bytes", "target", "tip"} {
		t.Run(kind, func(t *testing.T) {
			a, _, _ := tableHashFixture(t)
			h := indexInterfaceHandler(a)
			run := createSegment(t, h, 0, 2, []string{"header"})
			for range 2 {
				run = segmentCall(t, h, segmentLimit(run, 1), 200)
			}
			lower := secondaryValue{"integer", "1"}
			q := secondaryRequest{Action: "filter", Source: secondarySource{"segments", run.ID, run.Revision}, Table: "header", Field: "height", Lower: &lower}
			secondaryBuildTest(t, h, q, "")
			switch kind {
			case "bytes":
				earlierSegmentBlob(t, a, run).change(t, 30)
			case "target":
				rewriteSegmentSameTime(t, a.headersPath, 165)
			case "tip":
				rewriteSegmentSameTime(t, a.headersPath, 85)
			}
			secondaryCall(t, h, q, 409, nil)
			if row := secondaryListedSource(t, h, q.Source); row.State == "partial" || row.State == "ready" || len(row.Coverage) != 0 {
				t.Fatal("stale source advertised checked data", row)
			}
		})
	}
}

func TestSecondaryPartialRefreshRecovery(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	run := createSegment(t, h, 0, 2, []string{"header"})
	run = segmentCall(t, h, segmentLimit(run, 1), 200)
	q := secondaryRequest{Action: "filter", Source: secondarySource{"segments", run.ID, run.Revision}, Table: "header", Field: "height"}
	secondaryBuildTest(t, h, q, "")
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	m := secondaryManifest{Source: q.Source, Table: q.Table, Field: q.Field}
	dir := m.shardDir(pin)
	if err = os.Rename(dir, dir+".offline"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dir, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	run = segmentCall(t, h, segmentLimit(run, 1), 200)
	q.Source.Revision = run.Revision
	var page secondaryPage
	secondaryCall(t, h, q, 200, &page)
	if run.State != "active" || page.Mode != "scan" || page.Total != 2 || !page.Partial {
		t.Fatal("optional refresh interrupted progress or served stale keys", run, page)
	}
	if err = os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(dir+".offline", dir); err != nil {
		t.Fatal(err)
	}
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for range 2 {
		secondaryCall(t, h, q, 409, nil)
		run = segmentCall(t, h, run.step("resume"), 200)
	}
	secondaryCall(t, h, q, 200, &page)
	if page.Mode != "index" || page.Total != 2 || !page.Partial {
		t.Fatal("missing keys not recovered after checking", page)
	}
}

func TestSecondaryPartialLargePrefix(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	s, h := tablePeerRoutes(a)
	h.HandleFunc(tableSecondaryRoute, s.handleSecondary)
	s.verifyBudget = 1
	run := createSegment(t, h, 0, 2, []string{"header"})
	for range 2 {
		run = segmentCall(t, h, segmentLimit(run, 1), 200)
	}
	q := secondaryRequest{Action: "filter", Source: secondarySource{"segments", run.ID, run.Revision}, Table: "header", Field: "height"}
	// Simulate a lost seal. A normal shared-range append now keeps
	// the seal even when the prefix exceeds the recheck budget.
	mark := s.checks[run.ID]
	mark.seal = segmentSeal{}
	s.checks[run.ID] = mark
	if row := secondaryListedSource(t, h, q.Source); row.State == "partial" || len(row.Coverage) != 0 || s.checks[run.ID].checked != 2 {
		t.Fatal("listing trusted or reset an unsealed large prefix", row)
	}
	cold, mux := tablePeerRoutes(a)
	mux.HandleFunc(tableSecondaryRoute, cold.handleSecondary)
	cold.verifyBudget = 1
	for range 2 {
		run = segmentCall(t, mux, run.step("resume"), 200)
		if run.State == "unavailable" && run.Message == errTableSegmentNotifications.Error() {
			t.Skip("storage lacks file change notifications")
		}
	}
	if item := secondaryListedSource(t, mux, q.Source); item.State != "partial" || item.To != 1 || item.TargetTo != 2 {
		t.Fatal(item)
	}
	secondaryBuildTest(t, mux, q, "")
	a.txFiles.guard.close()
	secondaryCall(t, mux, q, 409, nil)
	if item := secondaryListedSource(t, mux, q.Source); item.State != "resume" || len(item.Coverage) != 0 {
		t.Fatal(item)
	}
}

func TestSecondaryPartialSparseBackfill(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	f := []string{"header", "transactions", "outputs"}
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 3, f, ""), 200)
	f = append(f, "value_sats")
	for _, height := range []int{0, 2} {
		first = bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(height, height, f, first.Revision), 200)
	}
	q := secondaryRequest{Action: "filter", Source: secondarySource{Kind: "bitcoin", Revision: first.Revision}, Table: "outputs", Field: "value_sats"}
	want := []bitcoinSpan{{0, 0}, {2, 2}}
	item := secondaryListedSource(t, h, q.Source)
	var d secondaryDescription
	secondaryCall(t, h, secondaryRequest{Action: "describe", Source: q.Source}, 200, &d)
	if item.State != "partial" || !item.Partial || !slices.Equal(item.Coverage, want) || !d.Partial || !slices.Equal(d.Coverage, want) ||
		!slices.Equal(d.FieldCoverage["outputs.value_sats"], want) || d.FieldCoverage["header.height"] != nil {
		t.Fatal("wrong fixed coverage", item, d)
	}
	for _, mode := range []string{"scan", "index"} {
		if mode == "index" {
			secondaryBuildTest(t, h, q, "")
		}
		var page secondaryPage
		secondaryCall(t, h, q, 200, &page)
		if page.Mode != mode || page.Total != 2 || page.Missing != 0 || len(page.Rows) != 2 || !page.Partial || !slices.Equal(page.Coverage, want) ||
			page.Rows[0].Location["height"] != float64(0) || page.Rows[1].Location["height"] != float64(2) {
			t.Fatal(page)
		}
	}
	for _, field := range []string{"height", "transaction_count"} {
		var full secondaryPage
		secondaryCall(t, h, secondaryRequest{Action: "filter", Source: q.Source, Table: "header", Field: field}, 200, &full)
		if full.Partial || full.Total != 4 || !slices.Equal(full.Coverage, []bitcoinSpan{{0, 3}}) {
			t.Fatal("unrelated gap", full)
		}
	}
	done := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 3, f, first.Revision), 200)
	secondaryCall(t, h, q, 409, nil)
	q.Source.Revision = done.Revision
	var page secondaryPage
	secondaryCall(t, h, q, 200, &page)
	if page.Mode != "index" || page.Total != 4 || page.Partial || !slices.Equal(page.Coverage, []bitcoinSpan{{0, 3}}) {
		t.Fatal(page)
	}
}

func TestSecondaryBitcoinTransactionWireKeys(t *testing.T) {
	all, err := parseBitcoinFields(bitcoinFieldNames)
	if err != nil {
		t.Fatal(err)
	}
	columns := secondaryBitcoinColumns(all, true)
	for view, keys := range tableSheetColumns {
		table := view
		if view == "script" {
			table = "operations"
		}
		for key := range keys {
			if !slices.Contains(columns[table], key) {
				t.Fatal("native field missing", table, key)
			}
		}
	}
	minimal, _ := parseBitcoinFields([]string{"header", "transactions"})
	if slices.Contains(secondaryBitcoinColumns(minimal, true)["transactions"], "wtxid") {
		t.Fatal("summary alone lacks witness bytes")
	}
	fields, _ := parseBitcoinFields([]string{"header", "transactions", "inputs", "outputs", "script_sig", "script_pubkey", "value_sats", "witnesses"})
	set := &bitcoinFieldSet{
		meta: newBitcoinFieldMeta(10, 10, fields), headers: []bitcoinHeaderRecord{{Length: 146, TxCount: 1}},
		transactions: []bitcoinTxRecord{{Version: 1, Length: 65, Stripped: 60, Offset: 81, InputCount: 1, OutputCount: 1}},
		inputs:       []bitcoinInputRecord{{Prev: [32]byte{0x11}, Items: 1}},
		outputs:      []bitcoinOutputRecord{{}}, amounts: []uint64{1},
		witnesses: []bitcoinWitnessRecord{{Item: bitcoinScriptRecord{Size: 1}}}, blobs: []byte{0xaa},
	}
	tx := &set.transactions[0]
	w := uint32(0)
	wire := set.appendBitcoinTransaction(nil, *tx, &w)
	base := set.appendBitcoinTransaction(nil, *tx, nil)
	tx.TxID = hash256(base)
	for _, source := range []string{"fields", "raw", "legacy"} {
		if source == "raw" {
			set.meta.Fields = all
			set.blobs = append(make([]byte, 81), wire...)
		}
		if source == "legacy" {
			wire = base
			tx.Length = tx.Stripped
		}
		parsed, err := parseTransaction(&byteParser{b: wire}, 0)
		if err != nil {
			t.Fatal(err)
		}
		sheet := tableSheet{block: &blockView{Transactions: []transactionView{parsed}}}
		for _, key := range []string{"marker", "flag", "weight", "wtxid"} {
			rows, err := set.secondaryBitcoinRows(context.Background(), "transactions", key)
			if err != nil {
				t.Fatal(err)
			}
			value, err := rows.At(0)
			expected := tableSheetColumns["transactions"][key].read(&sheet, 0)
			if err != nil || value != expected {
				t.Fatal(source, key, value, expected, err)
			}
			encoded, _, err := rows.keyAt(0)
			if err != nil || (encoded == "") != (expected == nil) {
				t.Fatal("lost zero or indexed absent marker", source, key, err)
			}
		}
	}
}
