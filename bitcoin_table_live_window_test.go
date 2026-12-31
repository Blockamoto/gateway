package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func windowBody(headers []byte, from, to int, fields []string, prior string, keep int, owner string) string {
	return strings.TrimSuffix(liveAppendBody(headers, from, to, fields, prior), "}") +
		fmt.Sprintf(",\"keep\":%d,\"owner\":%q}", keep, owner)
}

func windowPin(t testing.TB, a *app) tableStorePin {
	t.Helper()
	p, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	p.live = true
	return p
}

func windowReceipt(t testing.TB, handler http.Handler, head tableSegmentStatus) tableRunSummary {
	t.Helper()
	name := fmt.Sprintf("%s@%d", head.Owner, head.To)
	r := makeRunExample("fields", name, head.ToHash, int(head.To))
	r.scope = fmt.Sprintf("\"from\":%d,\"to\":%d", head.To, head.To)
	return runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(r, "", head), 200)
}

func TestTableLiveWindowSlidesAndRecovers(t *testing.T) {
	a := segmentFindFixture(t)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	p := windowPin(t, a)
	const keep = 3
	fields := []string{"header", "block", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"}
	owner := recipeStoreHash([]byte("test field/3"))
	var head tableSegmentStatus
	var blobs []string
	var receipts []tableRunSummary
	for height := 164; height <= 170; height++ {
		from := int(head.From)
		if head.ID == "" {
			from = height
		}
		body := windowBody(headers, from, height, fields, head.Revision, keep, owner)
		prior := head
		head = liveCall(t, h, body, 200)
		begin := max(164, height-keep+1)
		first := hash256(headers[begin*80 : (begin+1)*80])
		if head.State != "ready" || head.From != int64(begin) || head.To != int64(height) || head.FromHash != reverseHex(first[:]) ||
			head.Through != head.To || head.VerifiedThrough != head.To || head.Next != head.To+1 || head.Checked != head.Segments ||
			head.Segments != height-begin+1 || head.Keep != keep || head.Owner != owner || head.Revision == prior.Revision ||
			prior.ID != "" && head.ID != prior.ID {
			t.Fatalf("wrong window at %d: %+v", height, head)
		}
		headFile, err := p.readHead(head.ID)
		if err != nil || headFile.Window == nil || headFile.Window.Pending != nil {
			t.Fatal("release was not completed", err)
		}
		blobs = append(blobs, p.segmentBlobPath(headFile.Tail[len(headFile.Tail)-1].Hash))
		receipts = append(receipts, windowReceipt(t, h, head))
		if got := liveList(t, h); len(got.Sources) != 1 || len(got.Runs) != head.Segments {
			t.Fatal("old rows leaked", got)
		}
		var bytes int64
		for i, name := range blobs {
			info, e := os.Stat(name)
			receipt := receipts[i]
			if i+164 < begin {
				if !os.IsNotExist(e) {
					t.Fatal("retired data remains", i, e)
				}
				runCall(t, h, tableLiveRunsRoute+"?id="+receipt.ID+"&revision="+receipt.Revision, "", 404)
				continue
			}
			if e != nil {
				t.Fatal(e)
			}
			bytes += info.Size()
			row := liveReceipt(t, h, receipt)
			if row.State != "ready" || row.CurrentSourceRevision != head.Revision || row.SourceRevision != receipt.SourceRevision {
				t.Fatal("lost retained receipt", i, row)
			}
		}
		if bytes != head.Bytes {
			t.Fatal("expired bytes counted", head.Bytes, bytes)
		}
		if prior.ID != "" {
			scanRequest(t, h, prior, "", 409)
		}
		if begin > 164 {
			scanRequest(t, h, head, fmt.Sprintf("&scope=scan&height=%d", begin-1), 400)
		}
		page := scanRequest(t, h, head, fmt.Sprintf("&scope=scan&height=%d&parts=block", begin), 200)
		if page.Chunk != 0 || page.Selected != head.FromHash || page.Parts["block"][0]["block_hex"] == nil {
			t.Fatal("wrong new start", page)
		}
		if height == 168 {
			h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			row := liveList(t, h).Sources[0]
			if row.State != "resume" || row.Checked != 0 || row.VerifiedThrough != head.From-1 {
				t.Fatal(row)
			}
			if liveReceipt(t, h, receipts[len(receipts)-1]).Values != nil {
				t.Fatal("unverified result after restart")
			}
			for i := 0; i < keep; i++ {
				rechecked := liveCall(t, h, head.step("resume"), 200)
				if rechecked.Checked != i+1 || rechecked.Revision != head.Revision || rechecked.Owner != owner ||
					rechecked.Keep != keep || (i == keep-1) != (rechecked.State == "ready") {
					t.Fatal(rechecked)
				}
			}
		}
	}
	// A surviving reference cannot establish complete earlier history.
	page := segmentFindRequest(t, h, head, findReverse, 200)
	if page.From != 168 || page.To != 170 {
		t.Fatal("wrong search bounds", page)
	}
}

func TestTableLiveWindowSharedOwnersAndIsolation(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	p := windowPin(t, a)
	fields := []string{"header", "block"}
	source := func(name string, keep int) tableSegmentStatus {
		return liveCall(t, h, windowBody(headers, 0, 0, fields, "", keep, recipeStoreHash([]byte(name))), 200)
	}
	advance := func(r tableSegmentStatus) tableSegmentStatus {
		return liveCall(t, h, windowBody(headers, int(r.From), 1, fields, r.Revision, r.Keep, r.Owner), 200)
	}
	first, second := source("A", 1), source("B", 1)
	firstReceipt, secondReceipt := windowReceipt(t, h, first), windowReceipt(t, h, second)
	fixed := createSegment(t, h, 0, 0, fields)
	fixed = segmentCall(t, h, fixed.step("advance"), 200)
	start, err := p.readHead(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := p.segmentBlobPath(start.Tail[0].Hash)
	fixedPin := p
	fixedPin.live = false
	fixedFile := fixedPin.segmentBlobPath(start.Tail[0].Hash)
	advance(first)
	if _, err = os.Stat(path); err != nil {
		t.Fatal("second owner lost its data", err)
	}
	if liveReceipt(t, h, secondReceipt).State != "ready" {
		t.Fatal("other receipt changed")
	}
	runCall(t, h, tableLiveRunsRoute+"?id="+firstReceipt.ID+"&revision="+firstReceipt.Revision, "", 404)
	advance(second)
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unshared object not reclaimed", err)
	}
	if _, err = os.Stat(fixedFile); err != nil {
		t.Fatal("finite store changed", err)
	}
	scanRequest(t, h, fixed, "&scope=scan&height=0&parts=block", 200)
	// Existing raw provider bytes are independent of the private Live copy.
	if _, err = os.Stat(filepath.Join(a.dataDir, "indexes", "sources", genesisHashDisplay+".block")); err != nil {
		t.Fatal(err)
	}
	unlimited := liveCall(t, h, liveAppendBody(headers, 0, 0, fields, ""), 200)
	third := source("C", 1)
	otherPolicy := source("C", 2)
	mask := liveCall(t, h, windowBody(headers, 0, 0, []string{"header"}, "", 1, third.Owner), 200)
	seen := map[string]bool{}
	for _, r := range []tableSegmentStatus{first, second, fixed, third, otherPolicy, mask, unlimited} {
		if seen[r.ID] {
			t.Fatal("aliased series", r)
		}
		seen[r.ID] = true
	}
	advance(third)
	advance(otherPolicy)
	if _, err = os.Stat(path); err != nil {
		t.Fatal("unlimited store lost its data", err)
	}
	scanRequest(t, h, unlimited, "&scope=scan&height=0&parts=block", 200)
	scanRequest(t, h, otherPolicy, "", 409)
	scanRequest(t, h, mask, "&scope=scan&height=0", 200)
}

func TestTableLiveWindowRequestBoundaries(t *testing.T) {
	a, headers := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "block"}
	owner := recipeStoreHash([]byte("owner"))
	normal := liveAppendBody(headers, 0, 0, fields, "")
	appendExtra := func(extra string) string { return strings.TrimSuffix(normal, "}") + "," + extra + "}" }
	for _, extra := range []string{
		"\"keep\":1", "\"keep\":null", "\"owner\":\"\"", "\"keep\":0,\"owner\":\"\"",
		"\"keep\":true", "\"keep\":1.0", "\"keep\":\"1\"", "\"keep\":1,\"keep\":1",
		"\"keep\":-1,\"owner\":\"" + owner + "\"", "\"keep\":2147483648,\"owner\":\"" + owner + "\"",
		"\"keep\":1,\"owner\":\"" + strings.ToUpper(owner) + "\"", "\"keep\":1,\"owner\":\"../path\"",
		"\"keep\":1,\"owner\":\"" + owner[1:] + "\"", "\"keep\":1,\"owner\":null",
	} {
		liveCall(t, h, appendExtra(extra), 400)
	}
	segmentCall(t, h, "{\"action\":\"create\",\"from\":0,\"to\":0,\"fields\":[\"header\"],\"keep\":0}", 400)
	liveCall(t, h, windowBody(headers, 0, 1, fields, "", 2, owner), 409)
	if len(liveList(t, h).Sources) != 0 {
		t.Fatal("invalid request changed catalogue")
	}
	plain := liveCall(t, h, appendExtra("\"keep\":0"), 200)
	if plain.Keep != 0 || plain.Owner != "" {
		t.Fatal(plain)
	}
	plainJSON, _ := json.Marshal(plain)
	if strings.Contains(string(plainJSON), "\"keep\"") || strings.Contains(string(plainJSON), "\"owner\"") {
		t.Fatal("ordinary API changed")
	}
	head := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, owner), 200)
	r := windowReceipt(t, h, head)
	for _, body := range []string{
		windowBody(headers, 0, 0, fields, head.Revision, 1, owner),
		windowBody(headers, 0, 2, fields, head.Revision, 1, owner),
		windowBody(headers, 0, 1, fields, plain.Revision, 1, owner),
		windowBody(headers, 0, 1, fields, head.Revision, 2, owner),
		windowBody(headers, 0, 1, fields, head.Revision, 1, genesisHashDisplay),
		windowBody(headers, 0, 1, fields, head.Revision, 1, owner), // body gap
		strings.Replace(windowBody(headers, 0, 1, fields, head.Revision, 1, owner), genesisHashDisplay, owner, 1),
	} {
		liveCall(t, h, body, 409)
	}
	liveCall(t, h, strings.TrimSuffix(head.step("resume"), "}")+",\"keep\":0}", 400)
	if got := liveReceipt(t, h, r); got.State != "ready" || got.CurrentSourceRevision != head.Revision {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var req tableSegmentRequest
	if err := json.Unmarshal([]byte(windowBody(headers, 0, 1, fields, head.Revision, 1, owner)), &req); err != nil {
		t.Fatal(err)
	}
	if _, _, err := newTableSegments(a).appendLive(ctx, req); err == nil {
		t.Fatal("accepted cancelled append")
	}
	if got, err := windowPin(t, a).readHead(head.ID); err != nil || got.Live != head.Revision {
		t.Fatal("cancelled append advanced the stored revision", err)
	}
}

func TestTableLiveWindowLateCalculation(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	handler := indexInterfaceHandler(a)
	fields := []string{"header"}
	start := liveCall(t, handler, windowBody(headers, 0, 0, fields, "", 2, genesisHashDisplay), 200)
	second := liveCall(t, handler, windowBody(headers, 0, 1, fields, start.Revision, 2, start.Owner), 200)
	rangeRun := makeRunExample("fields", start.Owner+"@0", second.ToHash, 1)
	runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(rangeRun, "", second), 400)
	for _, name := range []string{"unrelated", start.Owner + "@1", recipeStoreHash([]byte("other")) + "@0"} {
		wrong := makeRunExample("fields", name, start.ToHash, 0)
		runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(wrong, "", second), 400)
	}
	earlier := makeRunExample("fields", start.Owner+"@0", start.ToHash, 0)
	runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(earlier, "", start), 409)
	old := runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(earlier, "", second), 200)
	current := windowReceipt(t, handler, second)
	if got := liveReceipt(t, handler, old); got.State != "ready" {
		t.Fatal("late receipt missing", got)
	}
	third := liveCall(t, handler, windowBody(headers, 0, 2, fields, second.Revision, 2, start.Owner), 200)
	runCall(t, handler, tableLiveRunsRoute+"?id="+old.ID+"&revision="+old.Revision, "", 404)
	runCall(t, handler, tableLiveRunsRoute, requestSegmentRun(earlier, "", third), 409)
	if got := liveReceipt(t, handler, current); got.State != "ready" || got.CurrentSourceRevision != third.Revision {
		t.Fatal("sibling receipt from the same revision expired too early", got)
	}
}

func TestTableLiveWindowPagedHead(t *testing.T) {
	const depth = 8193
	a, _, _ := tableHashFixture(t)
	p := windowPin(t, a)
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, 1, depth, genesisHashDisplay, genesisHashDisplay, 1}
	head := tableSegmentHead{Plan: plan, Through: plan.To, Tip: plan.ToHash, Window: &tableLiveWindow{Owner: genesisHashDisplay, Keep: depth}}
	base := head.id()
	drop := tableSegmentRef{0, 0, genesisHashDisplay, bitcoinFieldMaxBytes, ""}
	head.Window.Pending = &tableWindowDrop{Ref: drop, Anchor: genesisHashDisplay, Before: base}
	head.Window.Seed = tableLiveNext(base, drop)
	head.Live = head.Window.Seed
	wanted := map[string]int64{}
	for i := int64(1); i <= depth; i++ {
		ref := tableSegmentRef{i, i, recipeStoreHash([]byte(fmt.Sprint(i))), bitcoinFieldMaxBytes, ""}
		head.Tail = append(head.Tail, ref)
		head.Bytes += ref.Bytes
		head.Live = tableLiveNext(head.Live, ref)
		if i == 256 || i == 257 || i == 4096 {
			wanted[head.Live] = -1
		}
	}
	ctx := context.Background()
	p.expiring = true
	tx, e := p.beginRangeWrite()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.close()
	writer := p
	writer.txWrite, writer.book = tx, &tx.book
	if err := head.sealWindow(ctx, writer); err != nil {
		t.Fatal(err)
	}
	if len(head.Tail) != 1 || len(head.Pages) != 32 {
		t.Fatalf("unbounded window %d/%d", len(head.Tail), len(head.Pages))
	}
	if err := writer.writeHead(ctx, &head); err != nil {
		t.Fatal(err)
	}
	got, err := p.readHead(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = got.livePrefixes(ctx, p, wanted); err != nil {
		t.Fatal(err)
	}
	for _, height := range wanted {
		if height < 1 {
			t.Fatal("lost prefix proof after the first page")
		}
		ref, err := got.ref(p, int(height)-1)
		if err != nil || ref.From != height {
			t.Fatal("wrong retained slot", ref, err)
		}
	}
	for _, corrupt := range []func(*tableSegmentHead){
		func(h *tableSegmentHead) { h.Window.Seed = genesisHashDisplay },
		func(h *tableSegmentHead) { h.Window.Pending.Ref.From = 1 },
		func(h *tableSegmentHead) { h.Window.Owner = "" },
		func(h *tableSegmentHead) { h.Window.Keep-- },
		func(h *tableSegmentHead) { h.Tail[0].To++ },
		func(h *tableSegmentHead) { h.Bytes++ },
		func(h *tableSegmentHead) { h.Live = genesisHashDisplay },
	} {
		bad, err := p.readHead(base)
		if err != nil {
			t.Fatal(err)
		}
		corrupt(&bad)
		bad.Checksum = bad.digest()
		if bad.valid(base) {
			t.Fatal("accepted corrupt window")
		}
	}
}

func TestTableLiveWindowReceiptCapacity(t *testing.T) {
	if testing.Short() {
		t.Skip("exercises the full on-disk Live catalogue")
	}
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	p := windowPin(t, a)
	fields := []string{"header"}
	plain := liveCall(t, h, liveAppendBody(headers, 0, 0, fields, ""), 200)
	start := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
	expiring := windowReceipt(t, h, start)
	example := func(i int) string {
		run := makeRunExample("fields", fmt.Sprintf("permanent %d", i), plain.ToHash, 0)
		return requestSegmentRun(run, "", plain)
	}
	permanent := runCall(t, h, tableLiveRunsRoute, example(1), 200)
	if err := os.MkdirAll(p.liveRunsDir(), 0700); err != nil {
		t.Fatal(err)
	}
	// Fill loose slots too. Both layouts count against the same limit.
	// Populate the remaining slots directly to avoid running a full
	// catalogue listing through the HTTP handler for each earlier save.
	for i := 2; i < tableLiveMaxRuns; i++ {
		row, _, err := parseTableRun([]byte(example(i)))
		if err != nil {
			t.Fatal(err)
		}
		data, err := row.encode()
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(p.liveRunsDir(), row.ID+".bin"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	runCall(t, h, tableLiveRunsRoute, example(tableLiveMaxRuns), 409)
	before := time.Now()
	next := liveCall(t, h, windowBody(headers, 0, 1, fields, start.Revision, 1, start.Owner), 200)
	t.Logf("rolling append with %d saved receipts took %s", tableLiveMaxRuns, time.Since(before))
	windowReceipt(t, h, next)
	runCall(t, h, tableLiveRunsRoute+"?id="+expiring.ID+"&revision="+expiring.Revision, "", 404)
	if got := liveReceipt(t, h, permanent); got.State != "ready" {
		t.Fatal("ordinary receipt changed", got)
	}
	if ids, _, err := p.liveRunIDs(context.Background()); err != nil || len(ids) != tableLiveMaxRuns {
		t.Fatal("unexpected receipt count", len(ids), err)
	}
}

func TestRC9PagedSlide(t *testing.T) {
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		t.Skip("provide GATEWAY_TABLE_TEST_HEADERS to test two sealed pages")
	}
	a, _, _ := tableHashFixture(t)
	const keep = 257
	testBitcoinHeaders(t, a, path, keep+258)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	handler := indexInterfaceHandler(a)
	p := windowPin(t, a)
	owner := recipeStoreHash([]byte("test rolling references"))
	var head tableSegmentStatus
	var retired string
	for height := 0; height < keep+258; height++ {
		head = liveCall(t, handler, windowBody(headers, int(head.From), height, []string{"header"}, head.Revision, keep, owner), 200)
		if head.State != "ready" || head.To != int64(height) || head.From != int64(max(0, height-keep+1)) || head.VerifiedThrough != head.To {
			t.Fatal(height, head)
		}
		if height == 255 || height == 300 || height == keep+255 || height == keep+257 {
			got, err := p.readHead(head.ID)
			if err != nil || len(got.Tail) >= tableSegmentPageSize || got.Window.Pending != nil {
				t.Fatal(height, got, err)
			}
			if height == 255 {
				retired = got.Pages[0]
				if f := fixtureBlob(t, p, retired); f.offset == 0 {
					t.Fatal("reference page outside shared store")
				}
			}
			if height >= keep+255 {
				if _, err := p.savedPage(&got, retired); err == nil {
					t.Fatal("old reference page retained")
				}
			}
			var reader tableChunkReader
			for i := 0; i < got.segments(); i++ {
				r, err := reader.ref(&got, p, i)
				if err != nil || r.From != got.Plan.From+int64(i) {
					t.Fatal(height, i, r, err)
				}
			}
			// Exercise cold verification with a partial leading page.
			if height == 300 {
				handler = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
				for step := 0; step < 12; step++ {
					head = liveCall(t, handler, strings.TrimSuffix(head.step("resume"), "}")+`,"max_chunks":32}`, 200)
					if head.State == "ready" {
						break
					}
				}
				if head.State != "ready" {
					t.Fatal("could not reopen", head)
				}
			}
		}
	}
}

func TestRC12WindowAndFixedSelection(t *testing.T) {
	for _, order := range []string{"fixed-first", "window-first"} {
		t.Run(order, func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			h, p := indexInterfaceHandler(a), windowPin(t, a)
			var fixed, row tableSegmentStatus
			fields := []string{"header"}
			save := func() {
				fixed = createSegment(t, h, 0, 0, fields)
				fixed = segmentCall(t, h, fixed.step("advance"), 200)
			}
			if order == "fixed-first" {
				save()
			}
			row = liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			if order == "window-first" {
				save()
			}
			window, err := p.readHead(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			f := p
			f.live = false
			full, err := f.readHead(fixed.ID)
			if err != nil || len(full.Tail) != 1 || full.Tail[0] != window.Tail[0] {
				t.Fatal("different reference", err)
			}
			ref := full.Tail[0].Hash
			before := fixtureBlob(t, p, ref)
			book, err := p.transactionBook()
			if err != nil || before.offset == 0 || len(book.Ranges) != 1 || book.Ranges[0].Size <= txFileHeader {
				t.Fatal("empty part or duplicate", err, book.Ranges)
			}
			receipt := windowReceipt(t, h, row)
			after := liveCall(t, h, windowBody(headers, 0, 1, fields, row.Revision, 1, row.Owner), 200)
			if after.State != "ready" || after.From != 1 || keyExists(t, p, "l/"+receipt.ID) {
				t.Fatal(after)
			}
			keep := fixtureBlob(t, p, ref)
			if order == "fixed-first" && keep != before {
				t.Fatal("unrelated permanent part rewritten")
			}
			cold := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			if got := segmentCall(t, cold, fixed.step("resume"), 200); got.State != "ready" || got.Revision != fixed.Revision {
				t.Fatal(got)
			}
			if got := liveCall(t, cold, after.step("resume"), 200); got.State != "ready" || got.From != 1 || got.Revision != after.Revision {
				t.Fatal(got)
			}
		})
	}
}

func TestRC12WindowDoesNotAdvanceChainState(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	p := windowPin(t, a)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "outputs", "value_sats", "script_pubkey"}
	row := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 2, genesisHashDisplay), 200)
	book, err := p.transactionBook()
	if err != nil || len(book.Columns) != 1 || !book.Columns[0].rangeColumns() || book.Columns[0].Window == nil {
		t.Fatal("not a shared window", row, err)
	}
	book.Spends.Pieces = []locatorPiece{{From: 0, To: 0}}
	if book.commonThrough() != -1 || book.hasOutputColumns() {
		t.Fatal("expiring history counted as permanent")
	}
}
