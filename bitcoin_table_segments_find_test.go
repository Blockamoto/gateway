package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

const (
	findFunding = "0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9"
	findSpender = "f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16"
	findForward = "&txid=" + findFunding + "&vout=0"
	findReverse = "&input_height=170&tx_index=1&input_index=0"
)

func segmentFindRequest(t *testing.T, h http.Handler, run tableSegmentStatus, params string, code int) segmentFindPage {
	t.Helper()
	w := indexInterfaceCall(h, "GET", run.pinned()+"&scope=find"+params, "")
	var page segmentFindPage
	if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || code == 200 &&
		(json.Unmarshal(w.Body.Bytes(), &page) != nil || page.ID != run.ID || page.Revision != run.Revision ||
			page.State != "ready" || page.From != run.From || page.To != run.To || page.Rows == nil || page.Spends == nil ||
			!reflect.DeepEqual(page.Fields, run.Fields) || page.Through < page.PageFrom || page.PageFrom < page.From ||
			page.Through > page.To || (page.NextCursor == 0) != (page.Through == page.To)) {
		t.Fatalf("find %s wanted %d, got %d %.500s", params, code, w.Code, w.Body.String())
	}
	return page
}

// The checked-in mainnet sample is a sequence of Bitcoin Core block frames.
// Use it for both stores, including the spend of block 9's output in 170.
func segmentFindFixture(t *testing.T) *app {
	t.Helper()
	a, _ := tableBodyFixture(t, 0)
	raw, err := os.ReadFile("testdata/table-0-170.bin")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != "5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f" {
		t.Fatal("unexpected public sample", err)
	}
	var headers []byte
	for height := 0; height <= 170; height++ {
		if len(raw) < 8 || binary.LittleEndian.Uint32(raw) != 0xd9b4bef9 {
			t.Fatal("bad frame", height)
		}
		n := int(binary.LittleEndian.Uint32(raw[4:]))
		if n < 80 || n > len(raw)-8 {
			t.Fatal("bad length", height)
		}
		headers = append(headers, raw[8:88]...)
		installTableBody(t, a, raw[8:8+n])
		raw = raw[8+n:]
	}
	if len(raw) != 0 {
		t.Fatal("trailing bytes")
	}
	if err = os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTableSegmentsFindHistoricalSpend(t *testing.T) {
	a := segmentFindFixture(t)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey", "script_sig"}
	single := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 170, fields, ""), 200)
	original := bitcoinFieldsCall(t, h, "revision="+single.Revision+findForward, "", 200)
	if original.SpendStatus != "spent" || len(original.Rows) != 1 || len(original.Spends) != 1 ||
		original.Rows[0]["height"] != float64(9) || original.Rows[0]["spendable"] != true ||
		original.Rows[0]["value_sats"] != 5e9 || original.Spends[0]["txid"] != findSpender {
		t.Fatal("unexpected single-range comparison", original)
	}
	run := createSegment(t, h, 0, 170, fields)
	for _, through := range []int64{63, 127, 170} {
		segmentFindRequest(t, h, run, findForward, 409)
		before := run
		run = segmentCall(t, h, segmentLimit(run, 64), 200)
		if run.Through != through {
			t.Fatal(run)
		}
		segmentFindRequest(t, h, before, findForward, 409)
	}
	for _, query := range []string{findForward, findReverse} {
		for cursor, through := range []int64{63, 127, 170} {
			p := segmentFindRequest(t, h, run, query+fmt.Sprintf("&cursor=%d&limit=1", cursor), 200)
			if p.PageFrom != int64(64*cursor) || p.Through != through || p.NextCursor != (cursor+1)%3 ||
				(cursor == 0 && !reflect.DeepEqual(p.Rows, original.Rows)) || (cursor != 0 && len(p.Rows) != 0) ||
				(cursor == 2 && !reflect.DeepEqual(p.Spends, original.Spends)) || (cursor != 2 && len(p.Spends) != 0) {
				t.Fatal("changed page position or values", p)
			}
			if query == findReverse && cursor == 0 {
				if !reflect.DeepEqual(p.Input, original.Spends[0]) {
					t.Fatal("incorrect reverse reference", p)
				}
			} else if p.Input != nil {
				t.Fatal("unexpected input", p)
			}
		}
		all := segmentFindRequest(t, h, run, query, 200)
		if all.NextCursor != 0 || !reflect.DeepEqual(all.Rows, original.Rows) || !reflect.DeepEqual(all.Spends, original.Spends) {
			t.Fatal("one-page mismatch", all)
		}
	}
	tx := segmentFindRequest(t, h, run, "&txid="+findSpender, 200)
	if len(tx.Rows) != 1 || tx.Rows[0]["tx_index"] != float64(1) || tx.Rows[0]["height"] != float64(170) || len(tx.Spends) != 0 {
		t.Fatal(tx)
	}
	out := segmentFindRequest(t, h, run, "&txid="+findSpender+"&vout=1", 200)
	if len(out.Rows) != 1 || len(out.Spends) != 0 || out.Rows[0]["spendable"] != true {
		t.Fatal(out)
	}
	coinbase := segmentFindRequest(t, h, run, "&input_height=170&tx_index=0&input_index=0&limit=1", 200)
	if coinbase.Input["coinbase"] != true || coinbase.Message == "" || len(coinbase.Rows)+len(coinbase.Spends) != 0 {
		t.Fatal(coinbase)
	}
	// The source of this input predates the requested range. The spend
	// remains visible, with no invented funding row or amount.
	partial := createSegment(t, h, 170, 170, fields)
	partial = segmentCall(t, h, partial.step("advance"), 200)
	p := segmentFindRequest(t, h, partial, findReverse, 200)
	if len(p.Rows) != 0 || !reflect.DeepEqual(p.Spends, original.Spends) || !reflect.DeepEqual(p.Input, original.Spends[0]) {
		t.Fatal(p)
	}
	cold := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for i := 0; i < 3; i++ {
		segmentFindRequest(t, cold, run, findForward+"&cursor=2", 409)
		segmentCall(t, cold, run.step("resume"), 200)
	}
	reopened := segmentFindRequest(t, cold, run, findReverse, 200)
	if !reflect.DeepEqual(reopened.Rows, original.Rows) || !reflect.DeepEqual(reopened.Spends, original.Spends) {
		t.Fatal(reopened)
	}
}

func TestTableSegmentsFindRejectsInvalidCoverage(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	for _, fields := range [][]string{{"header"}, {"header", "transactions"}, {"header", "transactions", "outputs"}, {"header", "transactions", "inputs"}} {
		r := createSegment(t, h, 0, 1, fields)
		r = segmentCall(t, h, r.step("advance"), 200)
		switch fields[len(fields)-1] {
		case "header":
			segmentFindRequest(t, h, r, "&txid="+findFunding, 400)
		case "transactions":
			segmentFindRequest(t, h, r, "&txid="+findFunding, 200)
			segmentFindRequest(t, h, r, findForward, 400)
		case "outputs":
			segmentFindRequest(t, h, r, "&input_height=1&tx_index=0&input_index=0", 400)
			segmentFindRequest(t, h, r, findForward, 200)
		case "inputs":
			bad := []string{"", "&txid=z", "&txid=" + findFunding + "&txid=" + findFunding, "&vout=0", "&txid=" + findFunding + "&vout=4294967296",
				"&input_height=1&input_index=0", "&input_height=1&tx_index=0&input_index=1", "&input_height=1&tx_index=1&input_index=0",
				findReverse, findReverse + findForward, findForward + "&chunk=0", findForward + "&cursor=1", findForward + "&cursor=-1",
				findForward + "&limit=0", findForward + "&limit=9", findForward + "&offset=1", findForward + "&scope=scan"}
			for _, query := range bad {
				segmentFindRequest(t, h, r, query, 400)
			}
			if w := indexInterfaceCall(h, "GET", tableSegmentsRoute+"?id="+r.ID+"&scope=find"+findForward, ""); w.Code != 400 {
				t.Fatal("accepted missing revision")
			}
			p := segmentFindRequest(t, h, r, "&txid="+strings.Repeat("0", 64)+"&vout=4294967295", 200)
			if len(p.Rows)+len(p.Spends) != 0 {
				t.Fatal("treated coinbase as a spend")
			}
		}
	}
}

func TestTableSegmentsFindChangedEarlierData(t *testing.T) {
	for _, which := range []string{"headers", "chunk"} {
		t.Run(which, func(t *testing.T) {
			a, _ := tableBodyFixture(t, 2)
			h := indexInterfaceHandler(a)
			run := createSegment(t, h, 0, 1, []string{"header", "transactions", "inputs", "outputs"})
			for range 2 {
				run = segmentCall(t, h, segmentLimit(run, 1), 200)
			}
			segmentFindRequest(t, h, run, findForward+"&limit=1", 200)
			path := a.headersPath
			if which == "chunk" {
				path = earlierSegmentBlob(t, a, run)
			}
			rewriteSegmentSameTime(t, path, 30)
			segmentFindRequest(t, h, run, findForward+"&cursor=1", 409)
		})
	}
}

// Simulate a large source whose change notification has not arrived. The
// actual search must verify the previous boundary even with a warm guard.
func TestTableSegmentsFindBoundaryContent(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	service, handler := tablePeerRoutes(a)
	row := createSegment(t, handler, 0, 1, []string{"header", "transactions", "inputs", "outputs"})
	for range 2 {
		row = segmentCall(t, handler, segmentLimit(row, 1), 200)
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	service.verifyBudget = 1 // exercise the large-source path with two small chunks
	params := url.Values{"scope": {"find"}, "revision": {row.Revision},
		"txid": {findFunding}, "vout": {"0"}, "cursor": {"1"}}
	query, err := parseSegmentFind(params)
	if err != nil {
		t.Fatal(err)
	}
	find := func(want int) {
		t.Helper()
		_, code, err := service.findLocked(context.Background(), pin, &head, row, *query)
		if code != want || (err != nil) != (want == 409) {
			t.Fatal("unexpected cursor result", code, err)
		}
	}
	find(200)
	rewriteSegmentSameTime(t, earlierSegmentBlob(t, a, row), 30)
	find(409)
	if _, ok := service.checks[row.ID]; ok {
		t.Fatal("kept a damaged verification")
	}
}

func TestTableSegmentsFindRepeatsAndBounds(t *testing.T) {
	fields, err := parseBitcoinFields([]string{"header", "transactions", "outputs"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := displayHashRaw(findFunding)
	if err != nil {
		t.Fatal(err)
	}
	// Two synthetic chunks with a deliberately repeated txid. The client
	// needs both positions to recognise ambiguity across pages.
	set := bitcoinFieldSet{headers: []bitcoinHeaderRecord{{TxCount: 1}}, transactions: []bitcoinTxRecord{{TxID: id, OutputCount: 1}}, outputs: []bitcoinOutputRecord{{Eligible: 1}}}
	set.finishBitcoinFields()
	q := segmentFindQuery{bitcoinFieldQuery: bitcoinFieldQuery{txid: id, lookup: true, vout: 0}}
	var page segmentFindPage
	budget := findMaxOutput
	for _, height := range []int64{9, 10} {
		set.meta = newBitcoinFieldMeta(height, height, fields)
		if err = page.collect(context.Background(), &set, q, &budget); err != nil {
			t.Fatal(err)
		}
	}
	if page.Matches != 2 || len(page.Rows) != 2 || page.Rows[0]["height"] != int64(9) || page.Rows[1]["height"] != int64(10) {
		t.Fatal(page)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = page.collect(ctx, &set, q, &budget); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	budget = 1
	if err = page.collect(context.Background(), &set, q, &budget); !errors.Is(err, errSegmentFindSize) || len(page.Rows) != 2 {
		t.Fatal(err)
	}
}
