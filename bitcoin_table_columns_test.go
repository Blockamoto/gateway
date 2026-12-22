package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func rc9Projection(t testing.TB, v blockView, fields ...string) *bitcoinFieldSet {
	t.Helper()
	f, err := parseBitcoinFields(append([]string{"header"}, fields...))
	if err != nil {
		t.Fatal(err)
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(v.Height, v.Height, f), headers: []bitcoinHeaderRecord{{Header: [80]byte(v.verifiedRaw[:80])}}}
	if err = s.addBody(context.Background(), &v); err != nil {
		t.Fatal(err)
	}
	s.finishBitcoinFields()
	if len(s.txOrder)+len(s.inputOrder) > 0 {
		t.Fatal("implicit reverse index")
	}
	return s
}

func rc9CheckColumns(t *testing.T, v blockView) {
	t.Helper()
	ctx := context.Background()
	rc9JoinCheck(t, v)
	full := bitcoinFields((1<<28)-1) &^ ((1 << columnBase) - 2)
	for _, mask := range []bitcoinFields{columnCountOnly, columnMask("outputs.value_sats"), columnMask("inputs.script_sig") | columnMask("witnesses.data"), full} {
		compact, err := expandedWire(v.verifiedRaw, mask, false)
		if err != nil || len(compact) != len(v.verifiedRaw) {
			t.Fatalf("%x %v", mask, err)
		}
		restored, err := expandedWire(compact, mask, true)
		if err != nil || !bytes.Equal(v.verifiedRaw, restored) {
			t.Fatalf("lost block bytes, %x %v", mask, err)
		}
		if _, err = expandedWire(compact[:len(compact)-1], mask, true); err == nil {
			t.Fatal("truncation")
		}
	}
	for _, names := range [][]string{
		{"blocks.transaction_count"}, {"transactions.offset"}, {"transactions.txid"}, {"outputs.script_pubkey", "outputs.value_sats"},
		{"transactions.input_count", "transactions.version", "transactions.output_count", "transactions.marker", "transactions.locktime"},
		{"inputs.item_count", "inputs.sequence", "inputs.prev_txid", "inputs.prev_vout", "inputs.script_sig"},
		{"witnesses.item_count"}, {"witnesses.data", "witnesses.item_count"}, {"script.token_bytes", "script.data"},
	} {
		s := rc9Projection(t, v, names...)
		b, err := s.encodeColumns()
		if err != nil {
			t.Fatal(err)
		}
		r := &bitcoinFieldSet{meta: s.meta, headers: []bitcoinHeaderRecord{{Header: s.headers[0].Header}}}
		if err = r.decodeColumns(ctx, b[columnReceiptSize:]); err != nil {
			t.Fatalf("%s %v", names, err)
		}
		re, err := r.encodeColumns()
		if err != nil || !bytes.Equal(b, re) {
			t.Fatalf("round trip %s: %v", names, err)
		}
		if names[0] == "blocks.transaction_count" && (len(b) != columnReceiptSize+4 || len(r.transactions) != 0) {
			t.Fatal("count grew")
		}
		if names[0] == "transactions.offset" && len(b) != columnReceiptSize+4+4*len(v.Transactions) {
			t.Fatal("offset grew")
		}
		for scope, columns := range s.meta.Fields.columnKeys() {
			_, n := s.window(0, scope)
			_, m := r.window(0, scope)
			if n != m {
				t.Fatalf("lost %s %d -> %d", scope, n, m)
			}
			if n == 0 {
				continue
			}
			for _, i := range []uint32{0, n / 2, n - 1} {
				first, last := s.secondaryBitcoinRow(scope, i), r.secondaryBitcoinRow(scope, i)
				for _, key := range columns {
					if !reflect.DeepEqual(first.value(key), last.value(key)) {
						t.Fatalf("wrong %s %s.%s[%d]", names, scope, key, i)
					}
				}
				if !s.meta.Fields.has("transactions.txid") && last.locate()["txid"] != nil {
					t.Fatal("phantom ID")
				}
			}
		}
	}
}

func TestRC9Columns(t *testing.T) {
	_, _, b, _ := tablePeerFixture(t)
	for i, raw := range b {
		v, err := parseBlockAtTarget(columnTarget(int64(i), raw[:80]), raw, "test", false)
		if err != nil {
			t.Fatal(err)
		}
		rc9CheckColumns(t, v)
	}
}

func rc9ArchiveSample(t testing.TB, h int64) blockView {
	t.Helper()
	root := os.Getenv("GATEWAY_RC9_SAMPLE_ROOT")
	if root == "" {
		t.Skip("optional read-only mainnet archive")
	}
	headers, err := os.Open(filepath.Join(root, "headers", "headers.bin"))
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 80)
	_, err = headers.ReadAt(b, h*80)
	headers.Close()
	if err != nil {
		t.Fatal(err)
	}
	target := columnTarget(h, b)
	r, err := rawBodyCatalogReceipt(context.Background(), root, target)
	if err != nil || r == nil {
		t.Fatal(h, err)
	}
	n, size, err := rawCatalogCount(context.Background(), root, target)
	if err != nil || int(size) != r.Bytes || uint64(n) != r.transactionCount {
		t.Fatal("wrong block count or size", n, size, err)
	}
	_, v, err := readRawSegment(root, target, r)
	if err != nil {
		t.Fatal(h, err)
	}
	return v
}
func TestRC9MainnetColumns(t *testing.T) {
	for _, h := range []int64{170, 481824, 612000, 767430, 908657, 981101} {
		v := rc9ArchiveSample(t, h)
		rc9CheckColumns(t, v)
		t.Logf("height %d, %d transactions, %d bytes", h, len(v.Transactions), len(v.verifiedRaw))
	}
}

func TestRC9SharedExtraction(t *testing.T) {
	a, _, b, _ := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldTestBlocks(t, a, b, 1, 2, 3)
	tracks := []fieldRunTrack{fieldSelect(t, a, "outputs.value_sats", 1, 3, false), fieldSelect(t, a, "outputs.script_pubkey", 1, 3, false)}
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: tracks}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	pin := windowPin(t, a)
	pin.live = false
	ids, err := pin.listHeads()
	if err != nil || len(ids) != 1 {
		t.Fatalf("shared sources %s %v", ids, err)
	}
	head, err := pin.readHead(ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if head.segments() != 1 || !head.Plan.Fields.has("outputs.value_sats") || !head.Plan.Fields.has("outputs.script_pubkey") {
		t.Fatal(head)
	}
	s, ref, err := head.openChunk(context.Background(), pin, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.transactions) != 3 || len(s.outputs) != 3 || s.amounts[0] != 5000000000 {
		t.Fatal("wrong saved columns")
	}
	if got := s.columnRow("outputs", 0); len(got) != 6 || got["txid"] != nil || got["offset"] != nil || got["script_pubkey"] == nil {
		t.Fatal(got)
	}
	if ref.Bytes >= 3*(80+80+29+8) {
		t.Fatal("duplicated payload", ref)
	}
	file := pin.segmentBlobPath(ref.Hash)
	broken, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	broken[len(broken)-1] ^= 1
	if err = os.WriteFile(file, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = head.openChunk(context.Background(), pin, 0); err == nil {
		t.Fatal("damaged column accepted")
	}
}

func TestRC10ExtractionReopen(t *testing.T) {
	a, _, b, _ := tablePeerFixture(t)
	m := fieldTest(t, a)
	ctx := context.Background()
	for _, j := range []int{1, 2, 3} {
		v, e := parseBlockAtTarget(columnTarget(int64(j), b[j][:80]), b[j], "test", false)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = retainVerifiedRawBlock(ctx, a.dataDir, v, nil); e != nil {
			t.Fatal(e)
		}
	}
	rawfile := rawSegmentPath(a.dataDir, 0)
	before, err := os.ReadFile(rawfile)
	if err != nil {
		t.Fatal(err)
	}
	track := fieldSelect(t, a, "outputs.value_sats", 1, 2, false)
	track.Fields = append(track.Fields, "expanded")
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{track}}, 409)
	track.Fields = track.Fields[:len(track.Fields)-1]
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{track}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	pin := windowPin(t, a)
	pin.live = false
	ids, err := pin.listHeads()
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	head, err := pin.readHead(ids[0])
	if err != nil {
		t.Fatal(err)
	}
	s, r, err := head.openChunk(ctx, pin, 0)
	if err != nil || r.Bytes == 0 || head.Plan.Fields.has("expanded") || !slices.Equal(s.amounts, []uint64{5000000000, 5000000000}) {
		t.Fatal(r, err)
	}
	after, err := os.ReadFile(rawfile)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("an extraction modified the raw archive", err)
	}
	for _, j := range []int{1, 2, 3} {
		target := columnTarget(int64(j), b[j][:80])
		r, err := rawBodyCatalogReceipt(ctx, a.dataDir, target)
		if err != nil || r == nil {
			t.Fatal(err)
		}
		raw, _, err := readRawSegment(a.dataDir, target, r)
		if err != nil || !bytes.Equal(raw, b[j]) {
			t.Fatal("restored", j, err)
		}
		mask, _ := rawFrameMask(after[r.Segment.Offset:])
		if mask != 0 {
			t.Fatal("wire bytes unexpectedly expanded", mask)
		}
	}
	// Exercise the old reader and interrupted collapse solely on a fixture.
	// RC10 cannot request a new in-place expansion through a user track.
	if err = pin.reflowBlocks(ctx, 1, 2, head.Plan.Fields, false); err != nil {
		t.Fatal(err)
	}
	after, err = os.ReadFile(rawfile)
	if err != nil || bytes.Equal(before, after) {
		t.Fatal("test fixture did not expand", err)
	}
	for _, j := range []int{1, 2, 3} {
		target := columnTarget(int64(j), b[j][:80])
		r, err := rawBodyCatalogReceipt(ctx, a.dataDir, target)
		if err != nil || r == nil {
			t.Fatal(err)
		}
		mask, _ := rawFrameMask(after[r.Segment.Offset:])
		if mask.has("outputs.value_sats") != (j != 3) {
			t.Fatal("fixture range", mask)
		}
		raw, _, err := readRawSegment(a.dataDir, target, r)
		if err != nil || !bytes.Equal(raw, b[j]) {
			t.Fatal("expanded readback", err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err = pin.reflowBlocks(cancelled, 1, 2, head.Plan.Fields, true); err == nil {
		t.Fatal("cancelled")
	}
	again, _ := os.ReadFile(rawfile)
	if !bytes.Equal(again, after) {
		t.Fatal("cancelled layout changed")
	}
	if err = pin.reflowBlocks(ctx, 1, 2, head.Plan.Fields, true); err != nil {
		t.Fatal(err)
	}
	plain, _ := os.ReadFile(rawfile)
	if !bytes.Equal(before, plain) {
		t.Fatal("collapse lost bytes")
	}
}

func TestRC9BlockPartitions(t *testing.T) {
	// Distinguish zero-length script, zero-length witness, multi-byte
	// CompactSize and marker/flag with no witness on an adjacent record.
	raw := make([]byte, 80)
	raw = append(raw, 2)
	for tx := 0; tx < 2; tx++ {
		raw = binary.LittleEndian.AppendUint32(raw, 2)
		if tx == 0 {
			raw = append(raw, 0, 1)
		}
		raw = append(raw, 1)
		raw = append(raw, make([]byte, 36)...)
		raw = append(raw, 0, 255, 255, 255, 255, 1)
		raw = append(raw, 1, 2, 3, 4, 5, 6, 7, 8, 253, 253, 0)
		raw = append(raw, make([]byte, 253)...)
		if tx == 0 {
			raw = append(raw, 2, 0, 1, 10)
		}
		raw = append(raw, 0, 0, 0, 0)
	}
	for _, field := range bitcoinColumnNames[:18] {
		f := columnMask(field)
		packed, err := expandedWire(raw, f, false)
		if err != nil {
			t.Fatal(field, err)
		}
		back, err := expandedWire(packed, f, true)
		if err != nil || !bytes.Equal(back, raw) {
			t.Fatal(field, err)
		}
	}
}

func TestRC9SharedRolling(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldHeaders(t, a, h, 3)
	fieldTestBlocks(t, a, b, 1, 2, 3)
	var tracks []fieldRunTrack
	for _, id := range []string{"source.block", "outputs.value_sats", "outputs.script_pubkey"} {
		track := fieldSelect(t, a, id, 2, 3, true)
		track.Owner = indexDigest("window full blocks")
		track.Keep = 2
		tracks = append(tracks, track)
	}
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: tracks}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[2].Through == 3 })
	fieldHeaders(t, a, h, 5)
	fieldTestBlocks(t, a, b, 4, 5)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "following" && v.Tracks[2].Through == 5 })
	p := windowPin(t, a)
	ids, err := p.listHeads()
	if err != nil || len(ids) != 1 {
		t.Fatal("one window expected", ids, err)
	}
	head, err := p.readHead(ids[0])
	if err != nil || head.Plan.From != 4 || head.Through != 5 || head.segments() != 2 {
		t.Fatal(head, err)
	}
	for i := range 2 {
		part, ref, err := head.openChunk(context.Background(), p, i)
		if err != nil {
			t.Fatal(err)
		}
		raw := b[4+i]
		if !bytes.Equal(raw, part.blobs[:len(raw)]) || ref.Bytes != int64(len(raw)+columnReceiptSize+4) || len(part.amounts) != 1 {
			t.Fatal("duplicate or missing bytes", ref)
		}
	}
}

var rc9NativeGroups = [][]string{
	{"transactions.version", "transactions.locktime", "transactions.marker"},
	{"inputs.prev_txid", "inputs.prev_vout", "inputs.sequence"},
	{"inputs.script_sig", "witnesses.data"},
	{"outputs.value_sats"},
	{"outputs.script_pubkey"},
}

func rc9JoinCheck(t testing.TB, v blockView) {
	t.Helper()
	target := columnTarget(v.Height, v.verifiedRaw[:80])
	var j bitcoinColumnJoin
	ctx := context.Background()
	for _, group := range rc9NativeGroups {
		if _, err := j.block(ctx, target); err != errTableMissing {
			t.Fatalf("wrong partial result %s: %v", group, err)
		}
		src := rc9Projection(t, v, group...)
		data, err := src.encodeColumns()
		if err != nil {
			t.Fatal(err)
		}
		r := &bitcoinFieldSet{meta: src.meta, headers: []bitcoinHeaderRecord{{Header: src.headers[0].Header}}}
		if err = r.decodeColumns(ctx, data[columnReceiptSize:]); err != nil {
			t.Fatal(err)
		}
		if err = j.add(r, v.Height); err != nil {
			t.Fatal(err)
		}
	}
	body, err := j.block(ctx, target)
	if err != nil || !bytes.Equal(body.view.verifiedRaw, v.verifiedRaw) {
		t.Fatalf("reconstruct %d: %v", v.Height, err)
	}
	mismatch := rc9Projection(t, v, "outputs.value_sats")
	mismatch.amounts[0]++
	if err = j.add(mismatch, v.Height); err == nil {
		t.Fatal("conflicting rows")
	}
	j.data[13][0] ^= 1
	if _, err = j.block(ctx, target); err == nil {
		t.Fatal("corrupt amount verified")
	}
}

func TestRC9JoinedRead(t *testing.T) {
	a, _, b, _ := tablePeerFixture(t)
	fieldTestBlocks(t, a, b, 1, 2, 3)
	h := indexInterfaceHandler(a)
	for i, group := range rc9NativeGroups {
		status := createSegment(t, h, 1+i%2, 3, append([]string{"header"}, group...))
		status = segmentCall(t, h, status.step("advance"), 200)
		if status.State != "ready" {
			t.Fatal(status)
		}
	}
	for at := int64(1); at <= 3; at++ {
		target, err := a.blockHashTarget(at)
		if err != nil {
			t.Fatal(err)
		}
		result, err := a.openSavedBitcoinTableBlock(context.Background(), target, new(nativeTableHint))
		if at == 1 && err == errTableMissing {
			continue
		}
		if at == 1 || err != nil || result.storage != "table-segment-fields" || !bytes.Equal(result.view.verifiedRaw, b[at]) {
			t.Fatal(at, err, result.storage)
		}
	}
}

func TestRC9CountAfterExtraction(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	mux := indexInterfaceHandler(a)
	st := createSegment(t, mux, 0, 1, []string{"header", "blocks.transaction_count"})
	st = segmentCall(t, mux, segmentLimit(st, 2), 200)
	if st.State != "ready" {
		t.Fatal(st)
	}
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "without")); err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache = tableBlockCache{}
	page := sheetBlocksGET(t, mux, "from=0&to=2")
	if len(page.Rows) != 3 {
		t.Fatal(page)
	}
	for _, row := range page.Rows[:2] {
		if row.SheetBody == nil || row.Count != 1 || row.CountLength != 1 || row.Length != 0 || row.Source != "Saved column" {
			t.Fatalf("saved count lost: %+v", row)
		}
		if k := sheetValue("length", row.Height, [32]byte{}, nil, row.SheetBody); !k.missing {
			t.Fatal("a count cannot supply the block length")
		}
	}
	if page.Rows[2].SheetBody != nil {
		t.Fatal("invented count for unsaved block")
	}
}

func TestRC10CaptureAlwaysWireOrder(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	mux := indexInterfaceHandler(a)
	tr := fieldRunTrack{ID: "outputs.value_sats", Fields: []string{"header", "outputs.value_sats", "expanded"}, From: 1, To: 1}
	ctx := context.Background()
	a.fieldRun.mu.Lock()
	a.fieldRun.view = fieldRunView{State: "indexing", Tracks: []fieldRunProgress{{fieldRunTrack: tr, Through: 0}}}
	a.fieldRun.mu.Unlock()
	for h := int64(0); h <= 1; h++ {
		target := columnTarget(h, headers[h*80:h*80+80])
		src, e := a.tableOpenBlock(ctx, target, false)
		if e != nil {
			t.Fatal(e)
		}
		rec, e := retainVerifiedRawBlock(ctx, a.dataDir, src.view, nil, a)
		if e != nil {
			t.Fatal(e)
		}
		f, e := os.ReadFile(rawSegmentPath(a.dataDir, 0))
		if e != nil {
			t.Fatal(e)
		}
		start := rec.RawBody.Segment.Offset
		frame := f[start : start+rawSegmentFrameBytes]
		got, ok := rawFrameMask(frame)
		if !ok || got != 0 {
			t.Fatalf("wrong capture layout %d %v %x", h, ok, got)
		}
		back, _, e := readRawSegment(a.dataDir, target, rec.RawBody)
		if e != nil || !bytes.Equal(back, src.view.verifiedRaw) {
			t.Fatal("capture readback", e)
		}
	}
	if n, e := windowPin(t, a).listHeads(); e != nil || len(n) != 0 {
		t.Fatal("layout hint advanced index", n, e)
	}
	before, _ := os.Stat(rawSegmentPath(a.dataDir, 0))
	st := createSegment(t, mux, 1, 1, tr.Fields[:2])
	st = segmentCall(t, mux, segmentLimit(st, 1), 200)
	after, _ := os.Stat(rawSegmentPath(a.dataDir, 0))
	if st.State != "ready" || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("extra archive rewrite", st)
	}
}
