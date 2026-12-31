package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Optional desktop check against an existing mainnet archive. The new profile
// and every writer belong to the test. Only read headers and catalogued blocks
// from the supplied directory.
func TestGatewaySourceMainnet(t *testing.T) {
	root := os.Getenv("GATEWAY_READONLY_SOURCE_TEST")
	if root == "" {
		t.Skip("requires an earlier read-only Gateway source")
	}
	a, _, _ := readyFixture(t, 170)
	a.settingsMu.Lock()
	a.settings.NetworkDisabled = true
	a.settingsMu.Unlock()
	data, err := os.ReadFile(filepath.Join(root, "headers", "headers.bin"))
	if err != nil {
		t.Fatal(err)
	}
	fieldHeaders(t, a, data, len(data)/80-1)
	a.primeHeaderStatus()
	ctx := t.Context()
	start := time.Now()
	useSource(t, a, root)
	t.Log("connect", time.Since(start))
	start = time.Now()
	info, err := inspectGatewaySource(ctx, root, false)
	if err != nil || info.Count < 171 || info.Ranges[0].From != 0 || info.Ranges[0].To < 170 {
		t.Fatal(info, err)
	}
	t.Log("review", time.Since(start), "blocks", info.Count, "bytes", info.Bytes, "spans", len(info.Ranges), "first", info.Ranges[0])
	covered := gatewaySourceProjectedTest(t, a, "catalog_header_match")
	if len(covered.Coverage) != len(info.Ranges) || covered.RetainedCoverage == nil || covered.RetainedCoverage.Total == nil || *covered.RetainedCoverage.Total != 0 {
		t.Fatalf("availability/retention mix-up: %d ranges, retained %v", len(covered.Coverage), covered.RetainedCoverage)
	}
	for i, r := range info.Ranges {
		if (heightInterval{r.From, r.To}) != covered.Coverage[i] {
			t.Fatalf("range %d: %+v, expected %+v", i, covered.Coverage[i], r)
		}
	}
	mux := fieldTest(t, a)
	req := fieldRunRequest{Action: "start"}
	for _, id := range append([]string{transactionsValue, transactionsScript}, locatorIDs[:]...) {
		req.Tracks = append(req.Tracks, fieldSelect(t, a, id, 0, 170, false))
	}
	fieldPost(t, mux, req, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	if h := checkedTipTest(t, a).tip(); h.Rows != 171 || h.Height != 170 || h.Total != 850000000000 {
		t.Fatal(h)
	}
	height, tx, n := int64(170), 1, 1
	for _, full := range []bool{false, true} {
		got, e := a.readLocator(ctx, locatorQuery{ID: locatorOutputs, Height: &height, Tx: &tx, Child: &n, Verify: full, AmountOnly: true})
		if e != nil || got.Value == nil || *got.Value != 4000000000 || got.Source != gatewaySourceKey {
			t.Fatal(got, e)
		}
		t.Log("block 170, tx 1 output 1", got.Verification, *got.Value, got.Offset)
	}
	end := info.Ranges[0].To
	for _, h := range []int64{0, 9, 170, 3309, 72046, 91842, 91880, 250000, 481824, 612000, 767430, 908657, end} {
		if h > end {
			continue
		}
		t1, e := a.blockHashTarget(h)
		if e != nil {
			t.Fatal(e)
		}
		v, e := a.tableOpenBlock(ctx, t1, false)
		if e != nil || v.storage != gatewaySourceKey || !integrityVerified(v.view) {
			t.Fatal(h, v.storage, e)
		}
		t.Log("checked", h, len(v.view.verifiedRaw), "bytes", v.view.TransactionCount, "transactions")
	}
	if _, e := os.Stat(rawSegmentPath(a.dataDir, 0)); !os.IsNotExist(e) {
		t.Fatal("unexpected copy", e)
	}
}

// Exercise the actual progress route. It reuses details between polls, so
// source changes cannot rely on a new full status snapshot.
func gatewaySourceProjectedTest(t *testing.T, a *app, want string) indexTimelineTrack {
	t.Helper()
	mux := indexInterfaceHandler(a)
	var last string
	until := time.Now().Add(30 * time.Second)
	for {
		r := sourceRequest()
		r.Method = http.MethodGet
		r.URL.Path = "/api/v1/index/progress"
		r.RequestURI = r.URL.Path
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		var view indexStatusView
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &view) != nil {
			t.Fatal(rec.Code, rec.Body.String())
		}
		for _, track := range view.Timeline.Tracks {
			if track.ID != "blocks" {
				continue
			}
			last = ""
			for _, s := range track.Sources {
				if s.ID == gatewaySourceKey {
					if last != "" {
						t.Fatal("duplicate archive source")
					}
					last = s.Verification
				}
			}
			if last == want && view.Timeline.GatewaySource == (want != "") {
				return track
			}
			if last != "checking" || time.Now().After(until) {
				t.Fatalf("source state %q, want %q; selected header %+v", last, want, view.HeaderFields)
			}
		}
		if time.Now().After(until) {
			t.Fatal("no Raw Blocks track", last)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestGatewaySourceVisibleWithoutOwnership(t *testing.T) {
	a, root, blocks := sourceFixture(t, true, 168, 170)
	check := func(got indexTimelineTrack, want []heightInterval, owned int64) {
		t.Helper()
		if !reflect.DeepEqual(got.Coverage, want) || got.RetainedCoverage == nil || got.RetainedCoverage.Total == nil || *got.RetainedCoverage.Total != owned {
			t.Fatalf("local availability %v, retained %+v, want %v and %d", got.Coverage, got.RetainedCoverage, want, owned)
		}
	}
	original := sourceFiles(t, root)
	check(gatewaySourceProjectedTest(t, a, ""), []heightInterval{}, 0)
	useSource(t, a, root)
	track := gatewaySourceProjectedTest(t, a, "catalog_header_match")
	check(track, []heightInterval{{168, 168}, {170, 170}}, 0)
	if !reflect.DeepEqual(track.Gaps, []heightInterval{{0, 167}, {169, 169}}) {
		t.Fatal("bad sparse gap", track.Gaps)
	}
	if !reflect.DeepEqual(original, sourceFiles(t, root)) {
		t.Fatal("read-only inventory altered the source")
	}
	// Simulate a local copy overlapping the connected archive. The union
	// contains two distinct blocks, while owned data covers just one.
	if _, e := retainVerifiedRawBlock(t.Context(), a.dataDir, *stateViewTest(t, blocks, 170), nil); e != nil {
		t.Fatal(e)
	}
	a.rawCoverageState()
	a.indexStatusSnapshot()
	check(gatewaySourceProjectedTest(t, a, "catalog_header_match"), []heightInterval{{168, 168}, {170, 170}}, 1)
	if e := os.Rename(root, root+"-offline"); e != nil {
		t.Fatal(e)
	}
	check(gatewaySourceProjectedTest(t, a, "unavailable"), []heightInterval{{170, 170}}, 1)
	if e := os.Rename(root+"-offline", root); e != nil {
		t.Fatal(e)
	}
	check(gatewaySourceProjectedTest(t, a, "catalog_header_match"), []heightInterval{{168, 168}, {170, 170}}, 1)
	useSource(t, a, "")
	check(gatewaySourceProjectedTest(t, a, ""), []heightInterval{{170, 170}}, 1)
}

func TestGatewaySourceAvailabilityExcludesOtherChain(t *testing.T) {
	a, root, _ := sourceFixture(t, false, 168, 170)
	headers, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	headers[168*80+22] ^= 1
	// The selected chain here is a synthetic header fixture, not a node.
	p := filepath.Join(t.TempDir(), "chosen.bin")
	if e = os.WriteFile(p, headers, 0600); e != nil {
		t.Fatal(e)
	}
	h := hash256(headers[170*80 : 171*80])
	key, e := gatewayInventoryStamp(root, 170, reverseHex(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	v, e := checkedGatewayInventory(t.Context(), key, p)
	if e != nil || !reflect.DeepEqual(v.Ranges, []heightInterval{{170, 170}}) {
		t.Fatal(v, e)
	}
	key.hash = genesisHashDisplay
	if _, e = checkedGatewayInventory(t.Context(), key, p); e == nil {
		t.Fatal("accepted stale tip")
	}
}

func sourceRequest() *http.Request {
	r := httptest.NewRequest("POST", "http://127.0.0.1:24630/api/v1/settings", nil)
	r.RemoteAddr = "127.0.0.1:11000"
	return r
}

func sourceFixture(t *testing.T, legacy bool, heights ...int) (*app, string, [][]byte) {
	t.Helper()
	a, _, blocks := readyFixture(t, 170)
	a.settingsMu.Lock()
	a.settings.NetworkDisabled = true
	a.settingsMu.Unlock()
	root := filepath.Join(t.TempDir(), "Gateway Data")
	for _, dir := range []string{rawSegmentDir(root), filepath.Join(root, "headers")} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	headers, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(root, "headers", "headers.bin"), headers, 0600); e != nil {
		t.Fatal(e)
	}
	if legacy {
		if e := os.WriteFile(filepath.Join(rawSegmentDir(root), "catalog00000000.dat"), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if len(heights) == 0 {
		for h := range blocks {
			heights = append(heights, h)
		}
	}
	for _, h := range heights {
		b := stateViewTest(t, blocks, int64(h))
		if _, e = retainVerifiedRawBlock(t.Context(), root, *b, nil); e != nil {
			t.Fatal(e)
		}
	}
	return a, root, blocks
}

func sourceFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	if err := filepath.Walk(root, func(path string, info os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if !info.IsDir() {
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			files[path] = fmt.Sprintf("%d %x", info.ModTime().UnixNano(), sha256.Sum256(b))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func useSource(t *testing.T, a *app, root string) {
	t.Helper()
	a.settingsMu.RLock()
	old := a.settings
	a.settingsMu.RUnlock()
	next := old
	next.GatewaySourceDir = root
	if e := a.checkGatewaySourceSetting(sourceRequest(), &next, old); e != nil {
		t.Fatal(e)
	}
	a.settingsMu.Lock()
	a.settings = next
	a.settingsMu.Unlock()
}

func TestGatewaySourceSharedEngine(t *testing.T) {
	a, root, blocks := sourceFixture(t, true)
	before := sourceFiles(t, root)
	useSource(t, a, filepath.Dir(root))
	if a.gatewaySourceRoot() != root || rawMapWidth(rawBodyCatalogHeightPath(root, 0)) != rawLegacyMapBytes {
		t.Fatal("expected legacy Gateway catalog")
	}
	ctx := t.Context()
	mux := fieldTest(t, a)
	req := fieldRunRequest{Action: "start"}
	for _, id := range append([]string{transactionsValue, transactionsScript}, locatorIDs[:]...) {
		req.Tracks = append(req.Tracks, fieldSelect(t, a, id, 0, 170, false))
	}
	fieldPost(t, mux, req, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	var saved fieldRunIntent
	if err := utxoReadJSON(ctx, fieldIntentPath(a.dataDir), 12<<20, &saved); err != nil || saved.Run.State != "complete" {
		t.Fatalf("completion before the final checkpoint: state=%q error=%v", saved.Run.State, err)
	}
	fieldRestart(t, a)
	if got := a.fieldRun.snapshot(); got.State != "complete" || got.ID != saved.Run.ID {
		t.Fatalf("finished scan restarted on reopen: %+v", got)
	}
	if h := checkedTipTest(t, a).tip(); h.Rows != 171 || h.Total != 850000000000 || h.Height != 170 {
		t.Fatal(h)
	}
	height, tx, child := int64(170), 1, 1
	target := stateViewTest(t, blocks, 170).Transactions[1]
	for _, verify := range []bool{false, true} {
		q := locatorQuery{ID: locatorOutputs, Height: &height, Tx: &tx, Child: &child, Verify: verify, AmountOnly: true}
		got, e := a.readLocator(ctx, q)
		if e != nil || got.Value == nil || *got.Value != target.Outputs[1].ValueSats || got.Source != gatewaySourceKey || verify != (got.Verification == "body_checked") {
			t.Fatalf("%+v %v", got, e)
		}
	}
	ids, _, e := a.locatorSearch(ctx, locatorTransactions, target.TxID, nil)
	if e != nil || len(ids) != 1 || ids[0].Height != height || ids[0].Tx != tx {
		t.Fatal(e, ids)
	}
	prev := target.Inputs[0]
	spends, _, e := a.locatorSearch(ctx, locatorSpenders, prev.PrevTxID, &prev.PrevVout)
	if e != nil || len(spends) != 1 || spends[0].Tx != tx || *spends[0].Input != 0 {
		t.Fatal(e, spends)
	}
	for _, id := range locatorIDs {
		h, e := readLocatorHead(windowPin(t, a), id)
		if e != nil || !reflect.DeepEqual(h.coverage(), []bitcoinSpan{{0, 170}}) {
			t.Fatal(id, e, h.coverage())
		}
	}
	anchor, e := a.blockHashTarget(height)
	if e != nil {
		t.Fatal(e)
	}
	if !a.hasLocalBlockSource(anchor) {
		t.Fatal("would prefetch a local block")
	}
	if _, e = a.storageBlockForServing(ctx, anchor.HashDisplay); e == nil {
		t.Fatal("offered private archive to peers")
	}
	if v, e := a.fetchBlockWithPolicyContext(ctx, anchor, ""); e != nil || v.SourceNetwork != gatewaySourceKey || v.CacheVisibility != "private" || !bytes.Equal(v.verifiedRaw, blocks[170]) {
		t.Fatal(v.SourceNetwork, v.CacheVisibility, e)
	}
	if e := os.WriteFile(a.visitPolicyPath(), []byte(`{"enabled":true}`), 0600); e != nil {
		t.Fatal(e)
	}
	view, e := a.tableOpenBlock(ctx, anchor, true)
	if e != nil {
		t.Fatal(e)
	}
	if copied, e := a.retainVisitedBlock(ctx, view.view); e != nil || copied {
		t.Fatal("automatic visitor copy", e)
	}
	if _, e := os.Stat(rawSegmentPath(a.dataDir, 0)); !os.IsNotExist(e) {
		t.Fatal("reading the source copied raw blocks", e)
	}
	if after := sourceFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("source profile was modified")
	}
	useSource(t, a, "")
	query := locatorQuery{ID: locatorOutputs, Height: &height, Tx: &tx, Child: &child}
	if v, e := a.readLocator(ctx, query); e != nil || v.Verification != "location_only" {
		t.Fatal("detached read", v.Verification, e)
	}
	if h := checkedTipTest(t, a); h.tip().Rows != 171 || !h.Policy.positionsOnly() {
		t.Fatal("disconnect lost derived Chain State")
	}
	vout := uint32(child)
	q := chainStateQuery{TxID: target.TxID, Vout: &vout}
	r := chainStateReply(t, mux, q)
	if !r.Derived || r.Page == nil || len(r.Page.Entries) != 1 {
		t.Fatal("detached Chain State", r)
	}
	m := r.Page.Entries[0]
	if m.Amount == nil || *m.Amount != target.Outputs[child].ValueSats || m.Script == nil || *m.Script != target.Outputs[child].ScriptPubKey {
		t.Fatal("wrong detached row", m)
	}
}

func TestGatewaySourceSparseAndDisconnected(t *testing.T) {
	a, root, blocks := sourceFixture(t, false, 168, 170)
	ctx := t.Context()
	previous := a.settings
	useSource(t, a, rawSegmentDir(root))
	mux := indexInterfaceHandler(a)
	page := sheetBlocksGET(t, mux, "from=168&to=170")
	if len(page.Rows) != 3 || page.Rows[0].SheetBody == nil || page.Rows[1].SheetBody != nil || page.Rows[2].SheetBody == nil || page.Rows[2].Count != 2 || page.Rows[2].Source != "Earlier Gateway (read-only)" {
		t.Fatal("incorrect sparse source metadata", page)
	}
	if p := sheetBlocksGET(t, mux, "field=transaction_count&min=2&sort=length"); p.Total != 1 || p.Rows[0].Height != 170 {
		t.Fatal("source metadata scan", p)
	}
	if p := sheetBlocksGET(t, mux, "from=170&to=170&headers_only=1"); p.Rows[0].SheetBody != nil {
		t.Fatal("header-only page borrowed metadata")
	}

	if _, e := candidateProfile(t.TempDir(), root); e == nil {
		t.Fatal("mounted archive became writable")
	}
	if next := a.settings; next.GatewaySourceDir == "" || next.public().GatewaySourceDir == previous.GatewaySourceDir {
		t.Fatal("source missing from settings")
	}
	want := []bitcoinSpan{{168, 168}, {170, 170}}
	if s, e := inspectGatewaySource(ctx, root, true); e != nil || s.Count != 2 || !s.Connected || !reflect.DeepEqual(s.Ranges, want) || s.Bytes != int64(len(blocks[168])+len(blocks[170])) {
		t.Fatal(s, e)
	}
	r := sourceRequest()
	r.Method = "GET"
	w := httptest.NewRecorder()
	a.handleGatewaySource(w, r)
	var status gatewaySourceStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil || !reflect.DeepEqual(status.Ranges, want) {
		t.Fatal(w.Code, w.Body.String())
	}
	t169, _ := a.blockHashTarget(169)
	t170, _ := a.blockHashTarget(170)
	if _, e := a.tableOpenBlock(ctx, t169, false); !errors.Is(e, errTableMissing) {
		t.Fatal("gap", e)
	}
	if v, e := a.tableOpenBlock(ctx, t170, true); e != nil || v.storage != gatewaySourceKey || !bytes.Equal(v.view.verifiedRaw, blocks[170]) {
		t.Fatal("present", e)
	}
	other := t170
	other.HashDisplay = t169.HashDisplay
	if b, _, e := a.gatewaySourceBlock(ctx, other); b != nil || e != nil {
		t.Fatal("wrong branch resolved", e)
	}
	if e := os.Rename(root, root+"-offline"); e != nil {
		t.Fatal(e)
	}
	if _, e := a.tableOpenBlock(ctx, t170, true); !errors.Is(e, errGatewaySource) {
		t.Fatal("disconnected source returned cached bytes or requested peers", e)
	}
	if _, _, e := a.gatewaySourceBlock(ctx, t170); !errors.Is(e, errGatewaySource) {
		t.Fatal(e)
	}
	if _, e := os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("offline source was created")
	}
	useSource(t, a, "")
	if _, e := a.tableOpenBlock(ctx, t170, false); !errors.Is(e, errTableMissing) {
		t.Fatal("source still connected", e)
	}
	if p := sheetBlocksGET(t, mux, "from=170&to=170"); p.Rows[0].SheetBody != nil {
		t.Fatal("stale metadata after disconnect")
	}
}

func TestGatewaySourceDamageAndPruning(t *testing.T) {
	a, root, _ := sourceFixture(t, true, 168, 170)
	ctx := t.Context()
	useSource(t, a, root)
	target, _ := a.blockHashTarget(170)
	receipt, err := gatewaySourceReceipt(ctx, root, target)
	if err != nil || receipt == nil {
		t.Fatal(err)
	}
	p := rawSegmentPruneState{Schema: 3, Locations: []rawSegmentLocation{*receipt.Segment}}
	p.Digest = indexDigest(p)
	data, _ := json.Marshal(p)
	if err = os.WriteFile(rawSegmentPrunePath(root), data, 0600); err != nil {
		t.Fatal(err)
	}
	if s, e := inspectGatewaySource(ctx, root, false); e != nil || s.Count != 1 {
		t.Fatal("prune inventory", s, e)
	}
	if r, e := gatewaySourceReceipt(ctx, root, target); r != nil || e != nil {
		t.Fatal("resurrected a removed row", e)
	}
	if err = os.Remove(rawSegmentPrunePath(root)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{rawSegmentPath(root, 0), rawBodyCatalogHeightPath(root, 170)} {
		old, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		x := bytes.Clone(old)
		x[len(x)-1] ^= 1
		if e = os.WriteFile(path, x, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e = a.tableOpenBlock(ctx, target, true); !errors.Is(e, errGatewaySource) {
			t.Fatal("failed to reject damaged source", path, e)
		}
		if e = os.WriteFile(path, old, 0600); e != nil {
			t.Fatal(e)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := a.gatewaySourceBlock(canceled, target); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestGatewaySourceRejectUnsafePaths(t *testing.T) {
	a, root, _ := sourceFixture(t, false, 0)
	old := a.settings
	for _, p := range []string{"relative", "//invalid/share", a.dataDir, filepath.Dir(a.dataDir), t.TempDir(), filepath.Join(root, "headers", "headers.bin")} {
		s := old
		s.GatewaySourceDir = p
		if e := a.checkGatewaySourceSetting(sourceRequest(), &s, old); e == nil {
			t.Fatal("accepted", p)
		}
	}
	s := old
	s.GatewaySourceDir = root
	s.ArchiveDir = filepath.Join(root, "archive")
	if e := a.checkGatewaySourceSetting(sourceRequest(), &s, old); e == nil {
		t.Fatal("accepted overlapping writable path")
	}
	s.ArchiveDir = ""
	r := sourceRequest()
	r.RemoteAddr = "192.0.2.1:9999"
	if e := a.checkGatewaySourceSetting(r, &s, old); e == nil {
		t.Fatal("allowed remote change")
	}
	if link := filepath.Join(t.TempDir(), "link"); os.Symlink(root, link) == nil {
		s.GatewaySourceDir = link
		if e := a.checkGatewaySourceSetting(sourceRequest(), &s, old); e == nil {
			t.Fatal("accepted link")
		}
	}
}
