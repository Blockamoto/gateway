package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type scanResult struct {
	ID, Revision, State, Selected string
	Chunk                         int
	From, To, Height              int64
	Header                        bitcoinRow
	Parts                         map[string][]bitcoinRow
	Blocks                        []scanResult
}

func (r tableSegmentStatus) pinned() string {
	return tableSegmentsRoute + "?id=" + r.ID + "&revision=" + r.Revision
}
func segmentLimit(state tableSegmentStatus, n int) string {
	return strings.TrimSuffix(state.step("advance"), "}") + fmt.Sprintf(",\"max_blocks\":%d}", n)
}
func scanRequest(t *testing.T, h http.Handler, state tableSegmentStatus, q string, code int) scanResult {
	t.Helper()
	w := indexInterfaceCall(h, "GET", state.pinned()+q, "")
	var page scanResult
	if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || code == 200 &&
		(json.Unmarshal(w.Body.Bytes(), &page) != nil || page.ID != state.ID || page.Revision != state.Revision || page.State != "ready") {
		t.Fatalf("query %s expected %d got %d %.400s", q, code, w.Code, w.Body.String())
	}
	return page
}
func TestTableSegmentsScanAcrossChunks(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, bitcoinFieldNames, ""), 200)
	run := createSegment(t, h, 0, 1, bitcoinFieldNames)
	const scan = "&scope=scan&height=0"
	scanRequest(t, h, run, scan, 409)
	first := segmentCall(t, h, segmentLimit(run, 1), 200)
	if first.Through != 0 || first.Revision == run.Revision {
		t.Fatal(first)
	}
	scanRequest(t, h, first, scan, 409)
	full := segmentCall(t, h, segmentLimit(first, 1), 200)
	if full.State != "ready" || full.Segments != 2 {
		t.Fatal(full)
	}
	scanRequest(t, h, first, scan, 409)
	scanRequest(t, h, full, "", 200)
	const parts = "transactions,inputs,outputs,witnesses,operations,block"
	for height := 0; height <= 1; height++ {
		at := fmt.Sprintf("&height=%d", height)
		page := scanRequest(t, h, full, "&scope=scan"+at+"&parts="+parts, 200)
		if page.Height != int64(height) || page.Chunk != height || page.From != page.Height || page.To != page.Height ||
			page.Selected != page.Header["block_hash"] || page.Header["height"] != float64(height) {
			t.Fatal(page)
		}
		for _, scope := range strings.Split(parts, ",") {
			query := fmt.Sprintf("scope=%s%s&limit=500", scope, at)
			base := bitcoinFieldsCall(t, h, query+"&revision="+primary.Revision, "", 200)
			if !reflect.DeepEqual(base.Rows, page.Parts[scope]) {
				t.Fatalf("scan changed %s at %d", scope, height)
			}
			wide := strings.Replace(query, "limit=500", "limit=8192", 1)
			bitcoinFieldsCall(t, h, wide+"&revision="+primary.Revision, "", 400)
			scanRequest(t, h, full, "&"+strings.Replace(wide, "8192", "8193", 1), 400)
			w := indexInterfaceCall(h, "GET", full.pinned()+"&"+wide, "")
			var result bitcoinFieldResult
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Revision != full.Revision ||
				!reflect.DeepEqual(result.Rows, base.Rows) {
				t.Fatalf("paged %s %d %.250s", scope, height, w.Body.String())
			}
		}
		byHash := scanRequest(t, h, full, "&scope=scan&hash="+page.Selected+"&parts="+parts, 200)
		if !reflect.DeepEqual(page, byHash) {
			t.Fatal("hash and height disagree")
		}
		batch := scanRequest(t, h, full, "&scope=scan"+at+"&parts="+parts+"&limit=512", 200)
		if len(batch.Blocks) != 1 || !reflect.DeepEqual(batch.Blocks[0], page) {
			t.Fatal("batch crossed a chunk")
		}
	}
	b := withoutNativeSources(t, a, 0, 1)
	h = indexInterfaceHandler(b)
	scanRequest(t, h, full, scan, 409)
	segmentCall(t, h, full.step("resume"), 200)
	scanRequest(t, h, full, scan, 409)
	segmentCall(t, h, full.step("resume"), 200)
	scanRequest(t, h, full, scan, 200)
	scanRequest(t, h, full, "&scope=scan&height=1&parts=outputs", 200)
}

func TestTableSegmentsScanHeaderBatchAndGuards(t *testing.T) {
	a, headers := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	s := createSegment(t, h, 0, 2, []string{"header"})
	for _, n := range []int{-1, 0, 513} {
		segmentCall(t, h, segmentLimit(s, n), 400)
	}
	segmentCall(t, h, strings.Replace(segmentLimit(s, 1), "advance", "resume", 1), 400)
	s = segmentCall(t, h, segmentLimit(s, 2), 200)
	s = segmentCall(t, h, s.step("advance"), 200)
	const scan = "&scope=scan&height=0"
	p := scanRequest(t, h, s, scan+"&limit=512", 200)
	if len(p.Blocks) != 2 || len(p.Blocks[0].Parts) > 0 || p.Blocks[0].Parts == nil || p.Blocks[1].Header["previous_hash"] != p.Blocks[0].Selected {
		t.Fatal("header-only scan lost order")
	}
	for _, q := range []string{"&height=0", "&scope=scan", "&scope=header", "&scope=scan&height=3", scan + "&parts=inputs", scan + "&limit=0", scan + "&limit=513", scan + "&parts=block,block",
		scan + "&hash=" + s.FromHash, scan + "&height=1", scan + "&offset=1", scan + "&chunk=0", "&scope=scan&hash=z"} {
		scanRequest(t, h, s, q, 400)
	}
	scanRequest(t, h, s, "&scope=scan&hash="+strings.Repeat("0", 64), 404)
	// Replacing only the middle header while retaining the timestamp must
	// invalidate the explicit run pin before use of a saved calculation.
	st, err := os.Stat(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	fork := bytes.Clone(headers)
	fork[100] ^= 1
	if err = os.WriteFile(a.headersPath, fork, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(a.headersPath, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	scanRequest(t, h, s, "", 409)
	scanRequest(t, h, s, scan, 409)
}

func TestTableSegmentsScanBoundedBatch(t *testing.T) {
	// Use only the cursor lengths to force the dense-block fallback. A
	// dense second height must not drop any rows from the first height.
	selected, err := parseBitcoinFields(bitcoinFieldNames)
	if err != nil {
		t.Fatal(err)
	}
	set := &bitcoinFieldSet{
		meta:       newBitcoinFieldMeta(0, 1, selected),
		headers:    []bitcoinHeaderRecord{{Length: 100}, {Length: 101}},
		operations: make([]uint32, 3*(segmentScanMaxRows+1)),
	}
	q := segmentScanQuery{bundle: true, parts: []string{"operations"}, limit: 2}
	result, code, err := q.blocks(context.Background(), set, tableSegmentStatus{}, 0, 0)
	if code != 200 || err != nil {
		t.Fatal(code, err)
	}
	rows := result.(bitcoinRow)["blocks"].([]bitcoinRow)
	if len(rows) != 1 || rows[0]["height"] != int64(0) {
		t.Fatal("unexpected block boundary")
	}
	result, code, err = q.blocks(context.Background(), set, tableSegmentStatus{}, 0, 1)
	if code != 413 || err == nil || result != nil {
		t.Fatal("oversized block was truncated")
	}
}

func TestTableSegmentsScanOrderedFixture(t *testing.T) {
	// These public Bitcoin blocks are already in the repository. Exercise
	// two complete chunks and a shorter tail on a clean offline checkout.
	a, _ := tableBodyFixture(t, 2)
	const total = 20
	var headers []byte
	heights := make([]int64, 0, total)
	for i := 0; i < total; i++ {
		path := fmt.Sprintf("experiment-b/fixtures/%d.raw", i)
		if i >= 2 {
			folder := "scheduler-blocks"
			if i >= 5 {
				folder = "scheduler-fairness"
			}
			files, err := filepath.Glob(filepath.Join("docs", "bitmap-evidence", folder, fmt.Sprintf("%d-*.raw", i)))
			if err != nil || len(files) != 1 {
				t.Fatalf("missing block %d", i)
			}
			path = files[0]
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if i >= 2 {
			installTableBody(t, a, data)
		}
		headers = append(headers, data[:80]...)
		heights = append(heights, int64(i))
	}
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	s := createSegment(t, h, 0, total-1, []string{"header", "transactions", "outputs", "value_sats"})
	for _, through := range []int64{6, 13, 19} {
		s = segmentCall(t, h, segmentLimit(s, 7), 200)
		if s.Through != through {
			t.Fatal(s)
		}
	}
	s0 := s
	b := withoutNativeSources(t, a, heights...)
	h = indexInterfaceHandler(b)
	for i := 0; i < 3; i++ {
		s = segmentCall(t, h, s.step("resume"), 200)
	}
	if s.State != "ready" || s.Revision != s0.Revision {
		t.Fatal(s)
	}
	scanRequest(t, h, s, "", 200)
	previous := strings.Repeat("0", 64)
	height := 0
	for chunk, size := range []int{7, 7, 6} {
		batch := scanRequest(t, h, s, fmt.Sprintf("&scope=scan&height=%d&parts=transactions,outputs&limit=512", height), 200)
		if len(batch.Blocks) != size {
			t.Fatalf("received %d heights, expected %d", len(batch.Blocks), size)
		}
		for _, block := range batch.Blocks {
			digest := hash256(headers[height*80 : (height+1)*80])
			if block.Chunk != chunk || block.Height != int64(height) || block.Selected != reverseHex(digest[:]) || block.Header["previous_hash"] != previous {
				t.Fatalf("lost chain order at %d", height)
			}
			txs, outs := block.Parts["transactions"], block.Parts["outputs"]
			if len(txs) != 1 || len(outs) != 1 || txs[0]["txid"] != outs[0]["txid"] || outs[0]["value_sats"] != float64(5000000000) {
				t.Fatalf("incorrect output binding at %d", height)
			}
			previous = block.Selected
			height++
		}
	}
	if height != total || previous != s.ToHash {
		t.Fatal("lost the tail")
	}
	scanRequest(t, h, s, "", 200)
}
