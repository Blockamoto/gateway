package main

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
)

func TestGlobalHeadersProjectedValues(t *testing.T) {
	a, raw, want := tableHashFixture(t)
	ctx := context.Background()
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	d, release, err := a.globalHeadersLocked(ctx)
	defer release()
	if err != nil || d.From != 0 || d.To != 2 || d.Scope.Partial || d.partCount() != 1 || d.Parts[0].Revision != want.Rows[2].Value {
		t.Fatal(d, err)
	}
	if _, err := d.Parts[0].Open(ctx, "header", "transaction_count"); err == nil {
		t.Fatal("synced headers supplied a body-only field")
	}
	if _, err := d.Parts[0].Open(ctx, "transactions", "version"); err == nil {
		t.Fatal("supplied a transaction field from a block header")
	}
	set := &bitcoinFieldSet{}
	for i := 0; i < 3; i++ {
		set.headers = append(set.headers, bitcoinHeaderRecord{Header: [80]byte(raw[80*i : 80*i+80])})
	}
	for _, key := range []string{"height", "block_hash", "version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce",
		"offset", "header_offset", "header_length", "difficulty_period", "halving_era", "subsidy_sats"} {
		if !d.allows("header", key) {
			t.Fatal("missing field", key)
		}
		rows := secondaryBitcoinTestRows(t, d.Parts[0], "header", key, 3)
		if _, err := rows.order(rows.Count); err == nil {
			t.Fatal("read outside header order")
		}
		for _, i := range []uint32{2, 0, 1} {
			if p, err := rows.order(i); err != nil || p != (globalPosition{int64(i), -1, -1, -1, -1, -1}) {
				t.Fatal("header position", p, err)
			}
			ref := set.headerRow(i, false)
			ref["offset"], ref["header_offset"], ref["header_length"] = 0, 0, 80
			ref["difficulty_period"], ref["halving_era"], ref["subsidy_sats"] = int64(0), int64(0), uint64(5_000_000_000)
			if v, err := rows.At(i); err != nil || v != ref[key] {
				t.Fatalf("height %d, %s got %v (%T), want %v (%T), error %v", i, key, v, v, ref[key], ref[key], err)
			}
			where, err := rows.Locate(i)
			if err != nil || !reflect.DeepEqual(where, bitcoinRow{"height": int64(i), "block_hash": want.Rows[i].Value}) {
				t.Fatal(i, key, where, err)
			}
		}
	}
	release()
	if _, err := d.Parts[0].Open(ctx, "header", "height"); !errors.Is(err, os.ErrClosed) {
		t.Fatal("retained released window", err)
	}
	if entries, err := os.ReadDir(a.dataDir); err != nil || len(entries) != 1 || entries[0].Name() != "headers.bin" {
		t.Fatal("header view changed the profile", entries, err)
	}
}

func TestGlobalHeadersVerifiedRange(t *testing.T) {
	a, raw, want := tableHashFixture(t)
	ctx := context.Background()
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	write := func(b []byte) {
		t.Helper()
		if err := os.WriteFile(a.headersPath, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(to int64, fail bool) secondaryData {
		t.Helper()
		d, release, err := a.globalHeadersLocked(ctx)
		defer release()
		if (err != nil) != fail || d.To != to || (to < 0) != (d.partCount() == 0) {
			t.Fatalf("expected through %d, fail %v, got %+v, %v", to, fail, d, err)
		}
		return d
	}
	if err := os.Remove(a.headersPath); err != nil {
		t.Fatal(err)
	}
	check(-1, false)
	if _, err := os.Stat(a.headersPath); !os.IsNotExist(err) {
		t.Fatal("created a missing header file", err)
	}
	write(nil)
	check(-1, false)
	write(raw[:80])
	if got := check(0, false); got.Parts[0].Revision != genesisHashDisplay {
		t.Fatal(got)
	}
	write(raw[:159])
	check(-1, true)
	write(raw[80:])
	check(-1, true)
	write(raw)
	check(2, false)
	before, err := os.Stat(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	bad := slices.Clone(raw)
	bad[112] ^= 1
	write(bad)
	if a.tableHeaders.watch != nil {
		if err = os.Chtimes(a.headersPath, before.ModTime(), before.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	prefix := check(0, false)
	if prefix.Parts[0].Revision != want.Rows[0].Value || !prefix.Scope.Partial || prefix.Scope.TargetTo != 2 ||
		prefix.Scope.SourceState == "" || !slices.Equal(prefix.Scope.Coverage, []bitcoinSpan{{From: 0, To: 0}}) {
		t.Fatal("incorrect coverage after damage", prefix)
	}
	write(raw)
	check(2, false)
	if err := os.WriteFile(headerAppendMarkerPath051(a.headersPath), []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	check(-1, true)
}

func TestGlobalHeadersInterrupted(t *testing.T) {
	a, raw, _ := tableHashFixture(t)
	ctx := context.Background()
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	d, release, err := a.globalHeadersLocked(ctx)
	defer release()
	if err != nil {
		t.Fatal(err)
	}
	query, cancel := context.WithCancel(ctx)
	defer cancel()
	r, err := d.Parts[0].Open(query, "header", "version")
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := r.At(0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.Locate(0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.order(0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	_, stop, err := a.globalHeadersLocked(query)
	stop()
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	r = secondaryBitcoinTestRows(t, d.Parts[0], "header", "nonce", 3)
	if err := os.WriteFile(a.headersPath, raw[:160], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.At(0); err == nil {
		t.Fatal("file changed before the first window read")
	}
	if _, err := d.Parts[0].Open(ctx, "header", "version"); err == nil {
		t.Fatal("opened a new column after file changed")
	}
}

func TestGlobalHeadersNoTableReceipt(t *testing.T) {
	a, raw, want := tableHashFixture(t)
	service := newTableSegments(a)
	query := globalRequest{Group: "headers", Limit: 1, Offset: 1, Order: "desc",
		Fields: []string{"blocks.version", "blocks.previous_hash", "blocks.merkle_root", "blocks.timestamp", "blocks.bits", "blocks.nonce"}}
	page := func() globalPage {
		t.Helper()
		p, err := service.readGlobal(context.Background(), query)
		if err != nil || len(p.Rows) != 1 {
			t.Fatal(p, err)
		}
		return p
	}
	p := page()
	row := p.Rows[0]
	if p.Total != 3 || len(row.Values) != 6 || row.Position["height"] != int64(1) ||
		row.Position["block_hash"] != want.Rows[1].Value || row.Values["blocks.previous_hash"] != genesisHashDisplay ||
		row.Values["blocks.nonce"] != binary.LittleEndian.Uint32(raw[156:]) {
		t.Fatal(p)
	}
	zero := &secondaryValue{Kind: "integer", Value: "0"}
	query.Offset = 0
	query.Where = []globalCondition{{Key: "position:height", Lower: zero, Upper: zero}}
	if p = page(); p.Total != 1 || p.Rows[0].Position["height"] != int64(0) || len(p.Rows[0].Values) != 6 {
		t.Fatal("genesis locator", p)
	}
	query = globalRequest{Group: "blocks", Limit: 1, Fields: []string{"blocks.height", "blocks.transaction_count", "blocks.header_length"}}
	if p = page(); p.Total != 3 || p.Rows[0].Values["blocks.header_length"] != 80 || len(p.Rows[0].Values) != 2 {
		t.Fatal("header-only block supplied body data", p)
	}
	raw[90] ^= 1
	if err := os.WriteFile(a.headersPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if p = page(); p.Total != 1 || len(p.Warnings) == 0 || !slices.Equal(p.Coverage, []bitcoinSpan{{From: 0, To: 0}}) {
		t.Fatal("did not report lost coverage after header damage", p)
	}
}

// Readers queued on either side of an append may see different tips. Every
// individual result must describe a single selected chain from start to end.
func TestGlobalHeadersConcurrentAppend(t *testing.T) {
	a, raw, want := tableHashFixture(t)
	if err := os.WriteFile(a.headersPath, raw[:80], 0600); err != nil {
		t.Fatal(err)
	}
	s := newTableSegments(a)
	ctx := context.Background()
	q := globalRequest{Group: "headers", Limit: 3, Order: "desc", Fields: []string{"blocks.previous_hash", "blocks.nonce"}}
	check := func(p globalPage, err error, lo, hi int64) {
		t.Helper()
		if err != nil || p.Total < lo || p.Total > hi || int64(len(p.Rows)) != p.Total ||
			!slices.Equal(p.Coverage, []bitcoinSpan{{From: 0, To: p.Total - 1}}) {
			t.Fatal(p, err)
		}
		for i, row := range p.Rows {
			h := p.Total - int64(i) - 1
			if row.Position["height"] != h || row.Position["block_hash"] != want.Rows[h].Value ||
				row.Values["blocks.nonce"] != binary.LittleEndian.Uint32(raw[h*80+76:]) ||
				h > 0 && row.Values["blocks.previous_hash"] != want.Rows[h-1].Value {
				t.Fatal("mixed snapshots", p)
			}
		}
	}
	p, err := s.readGlobal(ctx, q)
	check(p, err, 1, 1)
	type result struct {
		page globalPage
		err  error
	}
	for n := int64(1); n < 3; n++ {
		start, done := make(chan struct{}), make(chan result, 4)
		for range cap(done) {
			go func() {
				<-start
				p, err := s.readGlobal(ctx, q)
				done <- result{p, err}
			}()
		}
		close(start)
		next, err := a.appendCheckedHeaders(ctx, a.headersPath, n, [][]byte{raw[80*n : 80*(n+1)]})
		for range cap(done) {
			r := <-done
			check(r.page, r.err, n, n+1)
		}
		if err != nil || next != n+1 {
			t.Fatal(next, err)
		}
		p, err = s.readGlobal(ctx, q)
		check(p, err, next, next)
	}
}

// Use a real connected prefix when supplied. The cold consensus check and
// independent reads at both sides of a batch boundary are outside the timer.
func BenchmarkGlobalHeadersProjection(b *testing.B) {
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		b.Skip("provide GATEWAY_TABLE_TEST_HEADERS for a full projection")
	}
	a := &app{headersPath: path}
	ctx := context.Background()
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	d, release, err := a.globalHeadersLocked(ctx)
	defer release()
	if err != nil || d.To < globalHeaderBatch || d.Scope.Partial {
		b.Fatal(d, err)
	}
	rows, err := d.Parts[0].Open(ctx, "header", "nonce")
	if err != nil {
		b.Fatal(err)
	}
	for _, h := range []int64{d.To, globalHeaderBatch - 1, globalHeaderBatch, 0} {
		raw, err := readHeaderAt(path, h)
		if err != nil {
			b.Fatal(err)
		}
		if got, err := rows.At(uint32(h)); err != nil || got != binary.LittleEndian.Uint32(raw[76:]) {
			b.Fatal(h, got, err)
		}
	}
	b.ReportAllocs()
	b.SetBytes(int64(rows.Count) * 80)
	b.ResetTimer()
	for range b.N {
		for i := range rows.Count {
			if _, err := rows.At(i); err != nil {
				b.Fatal(i, err)
			}
		}
	}
	b.ReportMetric(float64(rows.Count), "headers/op")
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(rows.Count)*float64(b.N)), "ns/header")
}
