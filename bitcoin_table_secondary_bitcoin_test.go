package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
)

// Exercise the adapter with the same lock lifetime as a secondary query.
func checkSecondaryBitcoin(t *testing.T, service *tableSegments, source secondarySource, check func(secondaryData)) {
	t.Helper()
	service.slot <- struct{}{}
	defer func() { <-service.slot }()
	service.app.headerChainMu.RLock()
	defer service.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := service.app.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	data, err := service.secondaryBitcoinLocked(context.Background(), pin, source)
	if check == nil {
		if err == nil || len(data.Parts) > 0 {
			t.Fatal("accepted an unavailable source", source)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	check(data)
}

func secondaryBitcoinTestRows(t *testing.T, part secondaryPart, table, field string, n int) secondaryRows {
	t.Helper()
	rows, err := part.Open(context.Background(), table, field)
	if err != nil || int(rows.Count) != n {
		t.Fatal(table, field, rows.Count, n, err)
	}
	for _, bad := range []uint32{rows.Count, ^uint32(0)} {
		if _, err = rows.At(bad); err == nil {
			t.Fatal("read outside column", table, field, bad)
		}
		if _, err = rows.Locate(bad); err == nil {
			t.Fatal("located outside column", table, field, bad)
		}
	}
	return rows
}

func checkSecondaryNativeValues(t *testing.T, part secondaryPart, columns map[string][]string, set *bitcoinFieldSet) {
	t.Helper()
	for table, fields := range columns {
		native := emptyBitcoinResult()
		set.summary(&native)
		set.page(bitcoinFieldQuery{scope: table, height: -1, limit: 500}, &native)
		if len(native.Rows) != native.Total {
			t.Fatal("test must cover all native rows")
		}
		for _, field := range fields {
			rows := secondaryBitcoinTestRows(t, part, table, field, len(native.Rows))
			for i, want := range native.Rows {
				got, err := rows.At(uint32(i))
				expected := want[field]
				// The compact saved-row view omits these wire-derived keys.
				// The historical fixtures here contain no witness transactions.
				if table == "transactions" && field == "weight" {
					expected = int(want["stripped_size"].(uint32))*3 + int(want["length"].(uint32))
				}
				if table == "transactions" && field == "wtxid" {
					expected = want["txid"]
				}
				if err != nil || !reflect.DeepEqual(got, expected) {
					t.Fatalf("%s.%s[%d] got %#v, want %#v: %v", table, field, i, got, expected, err)
				}
				address := bitcoinRow{}
				for _, key := range []string{"height", "block_hash", "txid", "tx_index", "input_index", "output_index", "item_index", "token_index"} {
					if v, ok := want[key]; ok {
						address[key] = v
					}
				}
				loc, err := rows.Locate(uint32(i))
				if err != nil || !reflect.DeepEqual(loc, address) {
					t.Fatal(table, i, loc, address, err)
				}
			}
		}
	}
}

func TestSecondaryBitcoinFixedAndSparse(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	service, h := newTableSegments(a), indexInterfaceHandler(a)
	ctx := context.Background()
	source := func(revision string) secondarySource { return secondarySource{Kind: "bitcoin", Revision: revision} }
	first := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	amounts := []string{"header", "transactions", "outputs", "value_sats"}
	one := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, amounts, first.Revision), 200)
	checkSecondaryBitcoin(t, service, source(first.Revision), nil)
	checkSecondaryBitcoin(t, service, source(""), nil)
	checkSecondaryBitcoin(t, service, secondarySource{Kind: "bitcoin", ID: one.Revision, Revision: one.Revision}, nil)
	checkSecondaryBitcoin(t, service, source(one.Revision), func(data secondaryData) {
		if len(data.Parts) != 1 || data.Parts[0].Revision != one.Revision || !data.Scope.Partial || !slices.Contains(data.Fields["header"], "transaction_count") {
			t.Fatal("missing saved body metadata", data.Fields)
		}
		for _, q := range [][2]string{{"header", "transaction_count"}, {"header", "length"}, {"outputs", "value_sats"}} {
			rows := secondaryBitcoinTestRows(t, data.Parts[0], q[0], q[1], 1)
			if loc, err := rows.Locate(0); err != nil || loc["height"] != int64(1) || !slices.Equal(data.FieldCoverage[q[0]+"."+q[1]], []bitcoinSpan{{1, 1}}) {
				t.Fatal("invented data at an unsaved height", q, loc, err)
			}
		}
		rows := secondaryBitcoinTestRows(t, data.Parts[0], "header", "height", 2)
		if v, err := rows.At(1); err != nil || v != int64(1) {
			t.Fatal(v, err)
		}
	})
	// A gap in script retention cannot suppress columns available everywhere.
	two := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(0, 0, bitcoinFieldNames, one.Revision), 200)
	checkSecondaryBitcoin(t, service, source(two.Revision), func(data secondaryData) {
		if !slices.Contains(data.Fields["outputs"], "script_pubkey") || !slices.Contains(data.Fields["outputs"], "value_sats") {
			t.Fatal(data.Fields)
		}
		scripts := secondaryBitcoinTestRows(t, data.Parts[0], "outputs", "script_pubkey", 1)
		if loc, err := scripts.Locate(0); err != nil || loc["height"] != int64(0) || !data.coverage("outputs", "script_pubkey").Partial || data.coverage("outputs", "value_sats").Partial {
			t.Fatal("incorrect per-field coverage", loc, err)
		}
		rows := secondaryBitcoinTestRows(t, data.Parts[0], "outputs", "value_sats", 2)
		for i := range rows.Count {
			v, err := rows.At(i)
			loc, e := rows.Locate(i)
			if err != nil || e != nil || loc["height"] != int64(i) || v != uint64(5000000000) {
				t.Fatal(v, loc, err, e)
			}
		}
		canceled, cancel := context.WithCancel(ctx)
		pending, err := data.Parts[0].Open(canceled, "header", "transaction_count")
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		if _, err = pending.At(0); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if _, err = data.Parts[0].Open(canceled, "header", "height"); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
	full := bitcoinFieldsCall(t, h, "", bitcoinBackfillJSON(1, 1, bitcoinFieldNames, two.Revision), 200)
	mask, err := parseBitcoinFields(bitcoinFieldNames)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := a.collectBitcoinFields(ctx, newBitcoinFieldMeta(0, 1, mask), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkSecondaryBitcoin(t, service, source(full.Revision), func(data secondaryData) {
		if data.From != 0 || data.To != 1 || len(data.Fields) != 6 || !slices.Contains(data.Fields["header"], "transaction_count") {
			t.Fatal(data)
		}
		checkSecondaryNativeValues(t, data.Parts[0], data.Fields, expected)
	})
	rewriteSegmentSameTime(t, a.headersPath, 100)
	checkSecondaryBitcoin(t, service, source(full.Revision), nil)
}

func TestSecondaryBitcoinBlockMetadata(t *testing.T) {
	a, _ := tableBodyFixture(t, 1)
	service := newTableSegments(a)
	saved := bitcoinFieldsCall(t, indexInterfaceHandler(a), "", bitcoinSaveJSON(0, 0, []string{"header", "block"}, ""), 200)
	src := secondarySource{Kind: "bitcoin", Revision: saved.Revision}
	checkSecondaryBitcoin(t, service, src, func(data secondaryData) {
		if len(data.Fields) != 1 || slices.Contains(data.Fields["header"], "block_hex") {
			t.Fatal("raw body exposed", data.Fields)
		}
		if _, err := data.Parts[0].Open(context.Background(), "block", "block_hex"); err == nil {
			t.Fatal("raw block accepted as an index key")
		}
		rows := secondaryBitcoinTestRows(t, data.Parts[0], "header", "transaction_count", 1)
		if got, err := rows.At(0); err != nil || got != uint32(1) {
			t.Fatal(got, err)
		}
	})
	path, err := a.bitcoinFieldPath()
	if err != nil {
		t.Fatal(err)
	}
	rewriteSegmentSameTime(t, path, 30)
	checkSecondaryBitcoin(t, service, src, nil)
	damaged, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src.Revision = recipeStoreHash(damaged)
	checkSecondaryBitcoin(t, service, src, nil)
}

func TestSecondaryBitcoinSegmentPages(t *testing.T) {
	a := segmentFindFixture(t)
	service, h := tablePeerRoutes(a)
	saved := createSegment(t, h, 0, 170, []string{"header", "transactions", "outputs", "value_sats", "script_pubkey"})
	source := func() secondarySource {
		return secondarySource{Kind: "segments", ID: saved.ID, Revision: saved.Revision}
	}
	checkSecondaryBitcoin(t, service, source(), nil)
	for i := range 3 {
		if i > 0 {
			checkSecondaryBitcoin(t, service, source(), func(data secondaryData) {
				if len(data.Parts) != i || data.To != saved.Through || !data.Scope.Partial || data.Scope.TargetTo != 170 {
					t.Fatal("wrong checked prefix", data)
				}
			})
		}
		saved = segmentCall(t, h, segmentLimit(saved, 64), 200)
	}
	checkSecondaryBitcoin(t, newTableSegments(a), source(), nil)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	checkSecondaryBitcoin(t, service, source(), func(data secondaryData) {
		if len(data.Parts) != 3 || data.From != 0 || data.To != 170 {
			t.Fatal("bad interval", data)
		}
		// Read later chunks first. Ordinals are local to each part and
		// addresses keep the original parent coordinates after paging.
		for _, p := range []int{2, 0, 1} {
			part := data.Parts[p]
			if !recipeStoreHashValid(part.Revision) || part.Revision == saved.Revision {
				t.Fatal("bad chunk digest")
			}
			count := []int{64, 64, 45}[p]
			rows := secondaryBitcoinTestRows(t, part, "outputs", "value_sats", count)
			addr, err := rows.Locate(0)
			if err != nil || addr["height"] != int64(64*p) {
				t.Fatal(p, addr, err)
			}
			if p == 2 {
				for i, v := range []uint64{1000000000, 4000000000} {
					at := uint32(43 + i)
					value, err := rows.At(at)
					got, e := rows.Locate(at)
					if err != nil || e != nil || value != v || got["txid"] != findSpender || got["height"] != int64(170) || got["tx_index"] != uint32(1) || got["output_index"] != uint32(i) || len(got) != 5 {
						t.Fatal(value, got, err, e)
					}
				}
			}
		}
		rewriteSegmentSameTime(t, pin.segmentBlobPath(data.Parts[0].Revision), 30)
		if _, err := data.Parts[0].Open(context.Background(), "outputs", "value_sats"); err == nil {
			t.Fatal("served a modified chunk from a warm digest")
		}
	})
	checkSecondaryBitcoin(t, service, source(), nil)
}

func TestSecondaryBitcoinLive(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	service, h := tablePeerRoutes(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	for _, keep := range []int{0, 1} {
		body := func(to int, previous string) string {
			if keep == 0 {
				return liveAppendBody(headers, 0, to, fields, previous)
			}
			return windowBody(headers, 0, to, fields, previous, keep, recipeStoreHash([]byte("secondary-amounts")))
		}
		first := liveCall(t, h, body(0, ""), 200)
		source := secondarySource{Kind: "live", ID: first.ID, Revision: first.Revision}
		var original string
		checkSecondaryBitcoin(t, service, source, func(data secondaryData) { original = data.Parts[0].Revision })
		next := liveCall(t, h, body(1, first.Revision), 200)
		checkSecondaryBitcoin(t, service, source, nil)
		source.Revision = next.Revision
		checkSecondaryBitcoin(t, service, source, func(data secondaryData) {
			if len(data.Parts) != 2-keep || data.From != int64(keep) || data.To != 1 || (data.Parts[0].Revision == original) != (keep == 0) {
				t.Fatal("incorrect retained chunks", data)
			}
			for i, part := range data.Parts {
				rows := secondaryBitcoinTestRows(t, part, "outputs", "height", 1)
				if got, err := rows.At(0); err != nil || got != int64(i+keep) {
					t.Fatal(i, got, err)
				}
			}
		})
		source.Kind = "segments"
		checkSecondaryBitcoin(t, service, source, nil)
	}
}

func TestSecondaryBitcoinChangedBeforePage(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	service, h := tablePeerRoutes(a)
	saved := createSegment(t, h, 0, 1, []string{"header", "transactions"})
	for range 2 {
		saved = segmentCall(t, h, segmentLimit(saved, 1), 200)
	}
	source := secondarySource{Kind: "segments", ID: saved.ID, Revision: saved.Revision}
	checkSecondaryBitcoin(t, service, source, func(data secondaryData) {
		if _, err := data.Parts[1].Open(context.Background(), "header", "transaction_count"); err != nil {
			t.Fatal(err)
		}
	})
	rewriteSegmentSameTime(t, earlierSegmentBlob(t, a, saved), 30)
	checkSecondaryBitcoin(t, service, source, nil)
}

func TestSecondaryBitcoinSealedPage(t *testing.T) {
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		t.Skip("set GATEWAY_TABLE_TEST_HEADERS for a complete manifest page and a tail")
	}
	a, _, _ := tableHashFixture(t)
	testBitcoinHeaders(t, a, path, tableSegmentPageSize)
	service, h := tablePeerRoutes(a)
	saved := createSegment(t, h, 0, tableSegmentPageSize, []string{"header"})
	for range tableSegmentPageSize + 1 {
		saved = segmentCall(t, h, segmentLimit(saved, 1), 200)
		if saved.State == "unavailable" && saved.Message == errTableSegmentNotifications.Error() {
			t.Skip("storage lacks change notifications for a long run")
		}
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(saved.ID)
	if err != nil || len(head.Pages) != 1 || len(head.Tail) != 1 {
		t.Fatal("expected a sealed page and one tail chunk", err)
	}
	src := secondarySource{Kind: "segments", ID: saved.ID, Revision: saved.Revision}
	checkSecondaryBitcoin(t, service, src, func(data secondaryData) {
		if len(data.Parts) != tableSegmentPageSize+1 || slices.Contains(data.Fields["header"], "transaction_count") {
			t.Fatal("invalid header-only interval", len(data.Parts), data.Fields)
		}
		for _, p := range []int{tableSegmentPageSize, 0, tableSegmentPageSize - 1} {
			rows := secondaryBitcoinTestRows(t, data.Parts[p], "header", "height", 1)
			if got, err := rows.At(0); err != nil || got != int64(p) {
				t.Fatal(p, got, err)
			}
		}
		rewriteSegmentSameTime(t, pin.segmentBlobPath(head.Pages[0]), 30)
		if _, err := data.Parts[0].Open(context.Background(), "header", "height"); err == nil {
			t.Fatal("served a chunk from a modified reference page")
		}
	})
	checkSecondaryBitcoin(t, service, src, nil)
}

func TestSecondaryBitcoinWitnessLocators(t *testing.T) {
	// The public 0–170 sample predates witness data. Compare a tiny
	// witness script with the native renderer, including an instruction
	// without pushed data. No output coordinate is available here.
	fields, err := parseBitcoinFields([]string{"header", "transactions", "inputs", "witnesses", "operations"})
	if err != nil {
		t.Fatal(err)
	}
	set := &bitcoinFieldSet{
		meta:         newBitcoinFieldMeta(124, 124, fields),
		headers:      []bitcoinHeaderRecord{{Length: 150, TxCount: 1}},
		transactions: []bitcoinTxRecord{{InputCount: 1}},
		inputs:       []bitcoinInputRecord{{Items: 1}},
		witnesses:    []bitcoinWitnessRecord{{Offset: 90, Item: bitcoinScriptRecord{Offset: 91, Size: 3}, Candidate: 1}},
		operations:   []uint32{bitcoinOpWitness, 0, 0, bitcoinOpWitness, 1, 2},
		blobs:        []byte{1, 0xab, 0xac},
	}
	columns := secondaryBitcoinColumns(fields, true)
	if slices.Contains(columns["operations"], "output_index") || !slices.Contains(columns["operations"], "item_index") {
		t.Fatal("wrong witness operation fields", columns)
	}
	checkSecondaryNativeValues(t, secondaryPart{Open: set.secondaryBitcoinRows}, columns, set)
}
