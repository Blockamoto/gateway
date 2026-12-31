package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"

	"strings"
	"testing"
)

func liveAppendBody(headers []byte, from, to int, fields []string, previous string) string {
	hash := func(height int) string {
		h := hash256(headers[height*80 : height*80+80])
		return reverseHex(h[:])
	}
	request, _ := json.Marshal(map[string]any{
		"action": "append", "from": from, "to": to, "from_hash": hash(from), "to_hash": hash(to),
		"fields": fields, "previous": previous,
	})
	return string(request)
}

func liveCall(t testing.TB, h http.Handler, body string, status int) tableSegmentStatus {
	t.Helper()
	w := indexInterfaceCall(h, "POST", tableLiveRoute, body)
	var r tableSegmentStatus
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || status == 200 &&
		(json.Unmarshal(w.Body.Bytes(), &r) != nil || !r.Live || !recipeStoreHashValid(r.ID) || !recipeStoreHashValid(r.Revision)) {
		t.Fatalf("Live request %s wanted %d got %d %.500s", body, status, w.Code, w.Body.String())
	}
	return r
}

func liveList(t testing.TB, h http.Handler) tableLiveCatalogue {
	t.Helper()
	w := indexInterfaceCall(h, "GET", tableLiveRoute, "")
	var list tableLiveCatalogue
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || list.Sources == nil || list.Runs == nil {
		t.Fatalf("invalid Live catalogue %d %.500s", w.Code, w.Body.String())
	}
	for _, r := range list.Runs {
		if !r.Live || r.Values != nil || (r.State == "ready") != recipeStoreHashValid(r.CurrentSourceRevision) {
			t.Fatal("invalid Live result summary", r)
		}
	}
	return list
}

func liveReceipt(t testing.TB, h http.Handler, saved tableRunSummary) tableLiveRun {
	t.Helper()
	w := indexInterfaceCall(h, "GET", tableLiveRunsRoute+"?id="+saved.ID+"&revision="+saved.Revision, "")
	var row tableLiveRun
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &row) != nil || !row.Live || row.Revision != saved.Revision ||
		(row.State == "ready") != (row.Values != nil && recipeStoreHashValid(row.CurrentSourceRevision)) {
		t.Fatalf("invalid Live receipt %d %.500s", w.Code, w.Body.String())
	}
	return row
}

// Use real local fixture blocks and grow the selected chain one header at
// a time. The worker owns calculation semantics, Go stores exact JSON and
// must prove both its source prefix and its selected anchor on every read.
func TestTableLiveSequentialTips(t *testing.T) {
	a := segmentFindFixture(t)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "inputs", "outputs", "value_sats"}
	var head tableSegmentStatus
	var first, last tableRunSummary
	var original runExample
	for height := 0; height <= 170; height++ {
		if err = os.WriteFile(a.headersPath, headers[:(height+1)*80], 0600); err != nil {
			t.Fatal(err)
		}
		prior := head
		head = liveCall(t, h, liveAppendBody(headers, 0, height, fields, prior.Revision), 200)
		if head.State == "unavailable" && head.Message == errTableSegmentNotifications.Error() {
			t.Skip("storage lacks change notifications for a long run")
		}
		if head.State != "ready" || head.Through != int64(height) || head.Checked != height+1 || head.VerifiedThrough != head.Through ||
			head.Revision == prior.Revision || (height > 0 && head.ID != prior.ID) || head.Blocked {
			t.Fatal("bad Live frontier", height, head)
		}
		page := scanRequest(t, h, head, fmt.Sprintf("&scope=scan&height=%d&parts=outputs", height), 200)
		if page.Chunk != height || page.Selected != head.ToHash || len(page.Parts["outputs"]) == 0 {
			t.Fatal("Live scan missing retained output", height, page)
		}
		r := makeRunExample("fields", fmt.Sprintf("Double height %d", height), head.ToHash, height)
		r.scope = fmt.Sprintf("\"from\":%d,\"to\":%d", height, height)
		r.definition = fmt.Sprintf(`{"format":"gateway.table-run/1","runtime":"table-scan/1","mode":"fields","name":"Double height %d","recipe":{"formula":"height * 2"}}`, height)
		r.values = fmt.Sprintf(`{"tables":{"rows":[{"double":%d}]},"head":{"height":%d,"block_hash":%q},"summary":{}}`, height*2, height, head.ToHash)
		last = runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", head), 200)
		if last.State != "ready" || last.SourceID != head.ID || last.SourceRevision != head.Revision {
			t.Fatal("bad receipt", last)
		}
		if height == 0 {
			first, original = last, r
		}
	}
	list := liveList(t, h)
	if len(list.Sources) != 1 || len(list.Runs) != 171 || len(runList(t, h)) != 0 {
		t.Fatal("Live data consumed a manual slot or disappeared", len(list.Sources), len(list.Runs))
	}
	for _, r := range list.Runs {
		if r.State != "ready" || r.SourceID != head.ID || r.CurrentSourceRevision != head.Revision {
			t.Fatal("old Live result lost its proof", r)
		}
	}
	if got := liveReceipt(t, h, first); got.SourceRevision != first.SourceRevision || got.CurrentSourceRevision != last.SourceRevision || string(got.Values) != original.values {
		t.Fatal("receipt changed after appends", got)
	}
	byHash := scanRequest(t, h, head, "&scope=scan&hash="+genesisHashDisplay+"&parts=outputs", 200)
	if byHash.Height != 0 || byHash.Parts["outputs"][0]["value_sats"] != float64(5000000000) {
		t.Fatal("old raw data unavailable", byHash)
	}
	// A fresh app cannot use cached coverage until rechecking every chunk.
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	cold := liveList(t, h)
	if len(cold.Sources) != 1 || cold.Sources[0].State != "resume" || cold.Sources[0].Checked != 0 ||
		len(cold.Runs) != 171 || liveReceipt(t, h, first).Values != nil {
		t.Fatal("cold app exposed unverified Live data")
	}
	scanRequest(t, h, head, "", 409)
	if got := indexInterfaceCall(h, "GET", head.page(0), ""); got.Code != 409 {
		t.Fatal("unverified Live chunk exposed on restart", got.Code)
	}
	for i := 0; i < head.Segments; i++ {
		next := liveCall(t, h, head.step("resume"), 200)
		if next.Checked != i+1 || next.Revision != head.Revision || (next.State == "ready") != (i+1 == head.Segments) {
			t.Fatal("incorrect cold verification cursor", i, next)
		}
	}
	if got := liveReceipt(t, h, first); got.CurrentSourceRevision != head.Revision || string(got.Values) != original.values {
		t.Fatal("verified original receipt unavailable after restart", got)
	}
}

func TestTableLiveGapInterruptionAndStaleWriters(t *testing.T) {
	a, headers := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = true
	if got := liveList(t, h); len(got.Sources)+len(got.Runs) != 0 {
		t.Fatal(got)
	}
	if _, err := os.Stat(pin.segmentsDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read created a Live directory", err)
	}

	// A gap at the first height leaves no head. A complete prefix before a
	// later gap is immediately readable but its range never spans the gap.
	liveCall(t, h, liveAppendBody(headers, 1, 2, bitcoinFieldNames, ""), 409)
	if len(liveList(t, h).Sources) != 0 {
		t.Fatal("saved missing first block")
	}
	request := liveAppendBody(headers, 0, 2, bitcoinFieldNames, "")
	first := liveCall(t, h, request, 200)
	if first.State != "ready" || !first.Blocked || first.To != 0 || first.Next != 1 ||
		!strings.Contains(first.Message, "Missing local block 1") {
		t.Fatal("bad prefix", first)
	}
	liveCall(t, h, request, 409)
	liveCall(t, h, liveAppendBody(headers, 0, 2, bitcoinFieldNames, first.Revision), 409)
	liveCall(t, h, liveAppendBody(headers, 0, 1, []string{"header"}, first.Revision), 409)
	liveCall(t, h, liveAppendBody(headers, 0, 0, bitcoinFieldNames, first.Revision), 409)
	if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].Revision != first.Revision {
		t.Fatal(got)
	}

	// Interrupt publication after writing temporary head bytes. Readers
	// must still see the original digest, then exactly one writer can win.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = pin.publish(ctx, pin.segmentHeadPath(first.ID), 3, func(w io.Writer) error {
		_, err := io.WriteString(w, "bad")
		cancel()
		return err
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("interrupted write", err)
	}
	if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].Revision != first.Revision {
		t.Fatal(got)
	}
	block, err := os.ReadFile("experiment-b/fixtures/1.raw")
	if err != nil {
		t.Fatal(err)
	}
	installTableBody(t, a, block)
	body := liveAppendBody(headers, 0, 1, bitcoinFieldNames, first.Revision)
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() { codes <- indexInterfaceCall(h, "POST", tableLiveRoute, body).Code }()
	}
	if c, d := <-codes, <-codes; c+d != 609 || (c != 200 && c != 409) {
		t.Fatalf("stale append results %d %d", c, d)
	}
	head := liveList(t, h).Sources[0]
	if head.Blocked || head.To != 1 || head.ID != first.ID || head.Revision == first.Revision {
		t.Fatal("bad extension", head)
	}
	scanRequest(t, h, first, "", 409)
	scanRequest(t, h, head, "&scope=scan&height=0", 200)
	liveCall(t, h, first.step("resume"), 409)
	segmentCall(t, h, head.step("resume"), 404)
	segmentCall(t, h, head.step("advance"), 404)
}

func TestTableLiveReceiptIsolationAndProof(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	fields := []string{"header"}
	manual := createSegment(t, h, 0, 0, fields)
	manual = segmentCall(t, h, manual.step("advance"), 200)
	r := makeRunExample("fields", "same definition", genesisHashDisplay, 0)
	snapshot := runCall(t, h, tableRunsRoute, requestSegmentRun(r, "", manual), 200)
	first := liveCall(t, h, liveAppendBody(headers, 0, 0, fields, ""), 200)
	if first.ID == manual.ID || first.Revision == manual.Revision {
		t.Fatal("Live and finite source alias")
	}
	runCall(t, h, tableRunsRoute, requestSegmentRun(r, "", first), 409)
	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", manual), 409)
	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(makeRunExample("project", "invalid mode", genesisHashDisplay, 0), "", first), 400)
	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(makeRunExample("fields", "wrong anchor", first.ID, 0), "", first), 409)
	live := runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", first), 200)
	if live.ID != snapshot.ID || live.Revision == snapshot.Revision {
		t.Fatal("invalid namespace separation")
	}
	fixedRef := resultFixture(t, a, snapshot.ID, false)
	liveRef := resultFixture(t, a, live.ID, true)
	if fixedRef.path != liveRef.path || fixedRef.offset == liveRef.offset {
		t.Fatal("expected distinct sections of the same range", fixedRef, liveRef)
	}

	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", first), 409)
	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, live.Revision, first), 400)
	head := liveCall(t, h, liveAppendBody(headers, 0, 1, fields, first.Revision), 200)
	next := makeRunExample("fields", "partial recipe", genesisHashDisplay, 0)
	runCall(t, h, tableLiveRunsRoute, requestSegmentRun(next, "", first), 409)
	partial := runCall(t, h, tableLiveRunsRoute, requestSegmentRun(next, "", head), 200)
	if got := liveReceipt(t, h, partial); got.State != "ready" || got.SourceRevision != head.Revision || got.To != 0 {
		t.Fatal(got)
	}
	if got := liveReceipt(t, h, live); got.State != "ready" || got.SourceRevision != first.Revision || got.CurrentSourceRevision != head.Revision {
		t.Fatal(got)
	}
	if got := runCall(t, h, snapshot.route(), "", 200); got.State != "ready" || string(got.Values) != r.values {
		t.Fatal("manual snapshot changed", got)
	}
	if got := runList(t, h); len(got) != 1 || got[0].Revision != snapshot.Revision {
		t.Fatal("manual catalogue changed", got)
	}
	bad := strings.Replace(live.route(), tableRunsRoute, tableLiveRunsRoute, 1)
	runCall(t, h, strings.Replace(bad, live.Revision, snapshot.Revision, 1), "", 409)

	// Even a structurally valid receipt with an unknown revision or a
	// genuine prefix shorter than the result must never expose values.
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = true
	for _, rev := range []string{first.Revision, manual.Revision} {
		source := head
		source.Revision = rev
		forged, _, err := parseTableRun([]byte(requestSegmentRun(makeRunExample("fields", "unproven "+rev[:8], head.ToHash, 1), "", source)))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := forged.encode()
		if err != nil {
			t.Fatal(err)
		}
		forged.Revision = recipeStoreHash(raw)
		if err := pin.saveRun(t.Context(), pin.liveRunsDir(), forged, raw, false); err != nil {
			t.Fatal(err)
		}
		if got := liveReceipt(t, h, forged); got.State != "stale" || got.Values != nil || got.CurrentSourceRevision != "" {
			t.Fatal("unproven result disclosed", got)
		}
	}
}

func TestTableLiveDamageAndChainChange(t *testing.T) {
	for _, mode := range []string{"old data", "historical header", "missing tip", "forged rolling revision"} {
		t.Run(mode, func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			h := indexInterfaceHandler(a)
			fields := []string{"header"}
			first := liveCall(t, h, liveAppendBody(headers, 0, 0, fields, ""), 200)
			r := makeRunExample("fields", "amount", first.ToHash, 0)
			saved := runCall(t, h, tableLiveRunsRoute, requestSegmentRun(r, "", first), 200)
			end := 1
			if mode == "historical header" {
				end = 2
			}
			head := liveCall(t, h, liveAppendBody(headers, 0, end, fields, first.Revision), 200)
			pin, err := a.pinTableStoreLocked()
			if err != nil {
				t.Fatal(err)
			}
			pin.live = true
			stored, err := pin.readHead(head.ID)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "old data":
				fixtureBlob(t, pin, stored.Tail[0].Hash).change(t, 30)
			case "historical header":
				// Keep both selected endpoints and file metadata identical.
				rewriteSegmentSameTime(t, a.headersPath, 80+10)
			case "missing tip":
				if err := os.Truncate(a.headersPath, 80); err != nil {
					t.Fatal(err)
				}
			case "forged rolling revision":
				stored.Live = genesisHashDisplay
				if err := pin.writeHead(context.Background(), &stored); err != nil {
					t.Fatal(err)
				}
				head.Revision = stored.Live
				h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
				for i := 0; i < head.Segments; i++ {
					step := liveCall(t, h, head.step("resume"), 200)
					if step.State == "ready" {
						t.Fatal("accepted forged rolling digest", step)
					}
				}
			}
			if got := liveReceipt(t, h, saved); got.Values != nil || got.State == "ready" {
				t.Fatal("damaged source served result", got)
			}
			scanRequest(t, h, head, "&scope=scan&height=1", 409)
			liveCall(t, h, liveAppendBody(headers, 0, 2, fields, head.Revision), 409)
			if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].State == "ready" || got.Runs[0].State == "ready" {
				t.Fatal(got)
			}
		})
	}
}

func TestTableLiveParentGuard(t *testing.T) {
	dir := t.TempDir()
	watch := func(path string) *segmentWatch {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return &segmentWatch{dir: info}
	}
	start := segmentSeal{data: watch(dir), headers: &segmentWatch{}}
	start.live[4] = &segmentWatch{}
	fresh := start
	fresh.data = watch(dir)
	if !sameLiveGuards(start, start) || !sameLiveGuards(start, fresh) {
		t.Fatal("refreshing only the same parent invalidated all unchanged buckets")
	}
	for _, change := range []func(*segmentSeal){
		func(s *segmentSeal) { s.data = watch(t.TempDir()) },
		func(s *segmentSeal) { s.data = nil },
		func(s *segmentSeal) { s.headers = &segmentWatch{} },
		func(s *segmentSeal) { s.headers = nil },
		func(s *segmentSeal) { s.live[4] = &segmentWatch{} },
		func(s *segmentSeal) { s.live[4] = nil },
		func(s *segmentSeal) { s.live[8] = &segmentWatch{} },
	} {
		changed := fresh
		change(&changed)
		if sameLiveGuards(start, changed) || sameLiveGuards(changed, start) {
			t.Fatal("accepted a changed or missing guard")
		}
	}
}

func TestTableLiveWatchBudget(t *testing.T) {
	a, headers := tableBodyFixture(t, 0)
	s := newTableSegments(a)
	h := http.NewServeMux()
	h.HandleFunc(tableLiveRoute, s.handle)
	h.HandleFunc(tableSegmentsRoute, s.handle)
	fields := []string{"header"}
	first := liveCall(t, h, liveAppendBody(headers, 0, 0, fields, ""), 200)
	mark := s.checks[first.ID]
	if mark.seal.headers == nil || mark.seal.data == nil {
		t.Skip("storage lacks file change notifications")
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = true
	before, err := pin.readHead(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The original data plus the new chunk exceeds this verification
	// budget. Keeping the guard on the other bucket must allow the append.
	s.verifyBudget = first.Bytes
	next := liveCall(t, h, liveAppendBody(headers, 0, 1, fields, first.Revision), 200)
	after, err := pin.readHead(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	firstBucket := tableLiveBucket(before.Tail[0].Hash)
	secondBucket := tableLiveBucket(after.Tail[1].Hash)
	if firstBucket == secondBucket {
		t.Fatal("test needs two distinct fixture buckets")
	}
	if next.State != "ready" || next.Bytes <= s.verifyBudget || s.checks[first.ID].seal.data != mark.seal.data {
		t.Fatal("shared range guard lost", next)
	}
	// Altering a future read's *other* bucket with identical metadata
	// revokes its trust. A later scan cannot inspect even the intact tip.
	fixtureBlob(t, pin, before.Tail[0].Hash).change(t, 30)
	scanRequest(t, h, next, "&scope=scan&height=1", 409)
	if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].State == "ready" {
		t.Fatal("bucket change went undetected", got)
	}
}

func TestTableLiveGuards(t *testing.T) {
	a, headers := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	body := liveAppendBody(headers, 0, 0, []string{"header"}, "")
	for _, route := range []string{tableLiveRoute, tableLiveRunsRoute} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:9090"+route, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", "https://example.invalid")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal("cross-origin write", route, w.Code)
		}
		req.Header.Set("Origin", "http://127.0.0.1:9090")
		req.Header.Set("Content-Type", "text/plain")
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 415 {
			t.Fatal("non-JSON write", route, w.Code)
		}
		req.Header.Set("Content-Type", "application/json")
		req.ContentLength = tableRunRequestBytes + 1
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 413 {
			t.Fatal("oversize write", route, w.Code)
		}
		if route == tableLiveRoute {
			large := strings.TrimSuffix(body, "}") + strings.Repeat(" ", 4096) + "}"
			liveCall(t, h, large, 413)
		}
		if got := indexInterfaceCall(h, "GET", route+"?id=no", ""); got.Code != 400 {
			t.Fatal("bad query", got.Code)
		}
	}
	for _, bad := range []string{
		strings.Replace(body, "\"previous\":\"\"", "\"previous\":null", 1),
		strings.Replace(body, "\"previous\":\"\",", "", 1),
		strings.Replace(body, "append", "advance", 1),
		strings.Replace(body, "append", "create", 1),
		strings.Replace(body, "append", "live-resume", 1),
		strings.Replace(body, "\"fields\"", "\"fields\":[],\"fields\"", 1),
		strings.Replace(body, "header", "bad-field", 1),
		strings.Replace(body, "\"to\":0", "\"to\":1048576", 1),
	} {
		if bad == body {
			t.Fatal("test did not alter payload", bad)
		}
		liveCall(t, h, bad, 400)
	}
	stale := strings.Replace(body, genesisHashDisplay, strings.Repeat("0", 64), 1)
	liveCall(t, h, stale, 409)
	segmentCall(t, h, body, 400)
	if got := liveList(t, h); len(got.Sources)+len(got.Runs) != 0 {
		t.Fatal("invalid request changed Live catalogue")
	}
}

// Exercise the metadata boundary separately from header and block
// verification. A receipt issued before sealing a page must keep the same
// proof when the next tip lands in a new tail.
func TestTableLivePrefixAcrossPages(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = true
	ctx := context.Background()
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, 0, tableSegmentPageSize, genesisHashDisplay, genesisHashDisplay, 1}
	head := tableSegmentHead{Plan: plan, Live: plan.liveID(), Through: tableSegmentPageSize - 2, Bytes: tableSegmentPageSize - 1}
	for i := int64(0); i <= head.Through; i++ {
		ref := tableSegmentRef{i, i, genesisHashDisplay, 1, ""}
		head.Tail = append(head.Tail, ref)
		head.Live = tableLiveNext(head.Live, ref)
	}
	before := head.Live
	var boundary string
	for i := int64(tableSegmentPageSize - 1); i <= tableSegmentPageSize; i++ {
		head.Plan.To = i
		part := &bitcoinFieldSet{meta: newBitcoinFieldMeta(i, i, 1), headers: []bitcoinHeaderRecord{{}}}
		if err := head.append(ctx, pin, part, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
		if i == tableSegmentPageSize-1 {
			boundary = head.Live
		}
	}
	saved, err := pin.readHead(plan.liveID())
	if err != nil || len(saved.Pages) != 1 || len(saved.Tail) != 1 {
		t.Fatal("incorrect Live page boundary", err)
	}
	proofs := map[string]int64{before: -1, boundary: -1, saved.Live: -1, genesisHashDisplay: -1}
	if err := saved.livePrefixes(ctx, pin, proofs); err != nil || proofs[before] != tableSegmentPageSize-2 ||
		proofs[boundary] != tableSegmentPageSize-1 || proofs[saved.Live] != tableSegmentPageSize || proofs[genesisHashDisplay] != -1 {
		t.Fatal("incorrect historical proofs", err, proofs)
	}
	fixtureBlob(t, pin, saved.Pages[0]).change(t, 0)
	if err := saved.livePrefixes(ctx, pin, proofs); !errors.Is(err, errTableSegmentDamage) {
		t.Fatal("damaged page accepted as receipt proof", err)
	}
}

func TestTableLiveIndexFolder(t *testing.T) {
	for _, external := range []bool{false, true} {
		a, headers := tableBodyFixture(t, 0)
		chosen, other := a.dataDir, t.TempDir()
		if external {
			chosen, other = other, chosen
			if _, err := setGatewayIndexFolder(a.dataDir, chosen); err != nil {
				t.Fatal(err)
			}
		}
		h := indexInterfaceHandler(a)
		first := liveCall(t, h, liveAppendBody(headers, 0, 0, []string{"header"}, ""), 200)
		if _, err := setGatewayIndexFolder(a.dataDir, other); err == nil {
			t.Fatal("index folder changed despite existing Live data")
		}
		if gatewayIndexSelection(a.dataDir) != chosen {
			t.Fatal("index folder selection lost")
		}
		if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].Revision != first.Revision {
			t.Fatal("saved Live source no longer available", got)
		}
	}
}
