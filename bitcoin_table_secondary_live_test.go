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
)

func secondaryLiveHeight(head tableSegmentStatus) secondaryRequest {
	return secondaryRequest{Action: "filter", Source: secondarySource{Kind: "live", ID: head.ID, Revision: head.Revision}, Table: "header", Field: "height"}
}

func secondaryLiveText(receipt tableRunSummary) secondaryRequest {
	return secondaryRequest{Action: "filter", Source: secondarySource{Kind: "live-calculation", ID: receipt.ID, Revision: receipt.Revision}, Table: "rows", Field: "text"}
}

func savedLiveIndex(t *testing.T, p tableStorePin, q secondaryRequest) secondaryManifest {
	t.Helper()
	m := secondaryManifest{Source: q.Source, Table: q.Table, Field: q.Field}
	f, err := loadSecondaryIndex(p, q.Source, m.id())
	if err != nil || f.broken || f.tag == "" {
		t.Fatal("missing or damaged Live lookup", q, err)
	}
	return f.manifest
}

func checkLiveHeights(t *testing.T, h http.Handler, head tableSegmentStatus, mode string) {
	t.Helper()
	var page secondaryPage
	secondaryCall(t, h, secondaryLiveHeight(head), 200, &page)
	if head.State != "ready" || page.Mode != mode || int64(len(page.Rows)) != head.To-head.From+1 {
		t.Fatal(head, page)
	}
	for i, match := range page.Rows {
		height := head.From + int64(i)
		if match.Part != i || match.Location["height"] != float64(height) || match.Key.Value != fmt.Sprint(height) {
			t.Fatal(i, height, match)
		}
	}
}

func TestSecondaryLiveRetainsKeys(t *testing.T) {
	for _, keep := range []int{0, 2} {
		t.Run(fmt.Sprint("keep", keep), func(t *testing.T) {
			a, headers, _ := tableHashFixture(t)
			h, p := indexInterfaceHandler(a), windowPin(t, a)
			next := func(prev tableSegmentStatus, to int) tableSegmentStatus {
				body := liveAppendBody(headers, 0, to, []string{"header"}, prev.Revision)
				if keep > 0 {
					body = windowBody(headers, 0, to, []string{"header"}, prev.Revision, keep, genesisHashDisplay)
				}
				return liveCall(t, h, body, 200)
			}
			head := next(next(tableSegmentStatus{}, 0), 1)
			q := secondaryLiveHeight(head)
			if _, err := os.Stat(q.Source.dir(p)); !os.IsNotExist(err) {
				t.Fatal("unchosen lookup created", err)
			}
			secondaryBuildTest(t, h, q, "")
			m := savedLiveIndex(t, p, q)
			lookup := func(i int) fixtureSection {
				digest := m.Pieces[i].Shard.Digest
				return keyFixture(t, p, m.shardKey(digest))
			}
			before := lookup(1)
			names := keyNames(t, p, m)
			head = next(head, 2)
			secondaryCall(t, h, q, 409, nil)
			checkLiveHeights(t, h, head, "index")
			fresh := savedLiveIndex(t, p, secondaryLiveHeight(head))
			if fresh.Source.Revision != head.Revision || len(fresh.Pieces) != head.Segments {
				t.Fatal("lookup did not advance", fresh)
			}
			if after := lookup(1); keep == 0 && before != after || fresh.Pieces[1-int(head.From)].Shard != m.Pieces[1].Shard {
				t.Fatal("retained keys rewritten")
			}
			seen := make(map[string]bool)
			for _, name := range keyNames(t, p, fresh) {
				seen[name] = true
			}
			for _, name := range names {
				if strings.HasPrefix(name, m.shardKey(m.Pieces[1].Shard.Digest)+"/") && !seen[name] {
					t.Fatal("retained shard was replaced")
				}
			}
			if keyExists(t, p, m.shardKey(m.Pieces[0].Shard.Digest)) != (keep == 0) {
				t.Fatal("wrong first shard retention")
			}
		})
	}
}

func TestSecondaryLiveSharedAndReceipts(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h, p := indexInterfaceHandler(a), windowPin(t, a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	start := func(name string) (tableSegmentStatus, secondaryRequest) {
		head := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, recipeStoreHash([]byte(name))), 200)
		receipt := secondaryLiveText(windowReceipt(t, h, head))
		secondaryBuildTest(t, h, secondaryLiveHeight(head), "")
		secondaryBuildTest(t, h, receipt, "")
		return head, receipt
	}
	first, q := start("first")
	second, other := start("second")
	native, receipt := savedLiveIndex(t, p, secondaryLiveHeight(first)), savedLiveIndex(t, p, q)
	unrelated := secondaryShardPath(receipt.shardDir(p), recipeStoreHash([]byte("unrelated")))
	if err := os.MkdirAll(filepath.Dir(unrelated), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	after := liveCall(t, h, windowBody(headers, 0, 1, fields, first.Revision, 1, first.Owner), 200)
	checkLiveHeights(t, h, after, "index")
	checkLiveHeights(t, h, second, "index")
	secondaryCall(t, h, q, 409, nil)
	var page secondaryPage
	secondaryCall(t, h, other, 200, &page)
	if page.Mode != "index" || len(page.Rows) != 1 {
		t.Fatal("lost another owner's receipt", page)
	}
	for _, key := range []string{receipt.indexKey(), receipt.shardKey(receipt.Pieces[0].Shard.Digest), native.shardKey(native.Pieces[0].Shard.Digest), "l/" + q.Source.ID} {
		if keyExists(t, p, key) {
			t.Fatal("expired entry retained", key)
		}
	}
	if b, err := os.ReadFile(unrelated); err != nil || string(b) != "unrelated" {
		t.Fatal("swept unknown file", err)
	}
	if part := fixtureBlob(t, p, native.Pieces[0].Revision); part.offset == 0 {
		t.Fatal("missing shared primary")
	}
}

func TestSecondaryLiveNoExtraDownloads(t *testing.T) {
	a, peer, blocks, headers := tablePeerFixture(t)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	var head tableSegmentStatus
	var q secondaryRequest
	for height := 1; height <= 3; height++ {
		done := tablePeerReplies(peer, blocks[height])
		body := windowBody(headers, 1, height, fields, head.Revision, 2, genesisHashDisplay)
		head = liveCall(t, h, tableAllowPeers(body), 200)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		q = secondaryRequest{Action: "filter", Source: secondaryLiveHeight(head).Source, Table: "outputs", Field: "value_sats"}
		if height == 1 {
			secondaryBuildTest(t, h, q, "")
		}
		tablePeerNoRaw(t, a, int64(height))
	}
	for _, session := range a.network.listSessions() {
		session.close("finished supplying the three test blocks")
	}
	var page secondaryPage
	secondaryCall(t, h, q, 200, &page)
	if page.Mode != "index" || len(page.Rows) != 2 || page.Rows[0].Location["height"] != float64(2) ||
		page.Rows[1].Location["height"] != float64(3) || a.bSourceStatus()["download_requests"] != uint64(3) {
		t.Fatal("incorrect rolling values or extra download", page)
	}
}

func TestSecondaryLiveRefreshFailure(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	svc, h := tablePeerRoutes(a)
	h.HandleFunc(tableSecondaryRoute, svc.handleSecondary)
	p := windowPin(t, a)
	next := func(to int, rev string) tableSegmentStatus {
		return liveCall(t, h, liveAppendBody(headers, 0, to, []string{"header"}, rev), 200)
	}
	first := next(0, "")
	q := secondaryLiveHeight(first)
	secondaryBuildTest(t, h, q, "")
	m := savedLiveIndex(t, p, q)
	allow := failLookupSpace(svc, p)
	// Optional maintenance cannot roll back the append or serve old values.
	second := next(1, first.Revision)
	checkLiveHeights(t, h, second, "scan")
	if old := savedLiveIndex(t, p, q); old.Seal != m.Seal {
		t.Fatal("failed refresh advanced the catalogue")
	}
	allow(t)
	checkLiveHeights(t, h, next(2, second.Revision), "index")
}

func TestSecondaryLivePausedWindow(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	h, p := indexInterfaceHandler(a), windowPin(t, a)
	first := liveCall(t, h, windowBody(headers, 0, 0, []string{"header"}, "", 1, genesisHashDisplay), 200)
	q := secondaryLiveHeight(first)
	secondaryBuildTest(t, h, q, "")
	m := savedLiveIndex(t, p, q)
	m.Paused = true
	if err := m.save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	shard := m.shardKey(m.Pieces[0].Shard.Digest)
	head := first
	for height := 1; height <= 2; height++ {
		head = liveCall(t, h, windowBody(headers, height-1, height, []string{"header"}, head.Revision, 1, head.Owner), 200)
		checkLiveHeights(t, h, head, "scan")
		paused := savedLiveIndex(t, p, q)
		if !paused.Paused || len(paused.Pieces) != 0 || paused.Source.Revision == head.Revision {
			t.Fatal(paused)
		}
		if keyExists(t, p, shard) {
			t.Fatal("paused lookup retained expired keys")
		}
	}
}

func TestSecondaryLiveRefusesUnsafeDrop(t *testing.T) {
	for _, damage := range []string{"catalogue", "shard", "binding", "receipt"} {
		t.Run(damage, func(t *testing.T) {
			a, headers, _ := tableHashFixture(t)
			h, p := indexInterfaceHandler(a), windowPin(t, a)
			fields := []string{"header"}
			first := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			receipt := secondaryLiveText(windowReceipt(t, h, first))
			q := secondaryLiveHeight(first)
			secondaryBuildTest(t, h, q, "")
			secondaryBuildTest(t, h, receipt, "")
			m := savedLiveIndex(t, p, q)
			if damage == "receipt" {
				m = savedLiveIndex(t, p, receipt)
			}
			shard := m.shardKey(m.Pieces[0].Shard.Digest)
			switch damage {
			case "catalogue":
				keyFixture(t, p, m.indexKey()).change(t, 30)
			case "shard":
				keyFixture(t, p, shard).change(t, int(m.Pieces[0].Shard.Bytes)-1)
			case "binding":
				m.Pieces[0].Revision = recipeStoreHash([]byte("unrelated"))
				if err := m.save(context.Background(), p); err != nil {
					t.Fatal(err)
				}
			case "receipt":
				m.Source.Revision = recipeStoreHash([]byte("different receipt"))
				if err := m.save(context.Background(), p); err != nil {
					t.Fatal(err)
				}
			}
			liveCall(t, h, windowBody(headers, 0, 1, fields, first.Revision, 1, first.Owner), 503)
			if saved, err := p.readHead(first.ID); err != nil || saved.Live != first.Revision || saved.Window.Pending != nil {
				t.Fatal("unsafe release published a head", err)
			}
			for _, key := range []string{m.indexKey(), shard, "l/" + receipt.Source.ID} {
				if !keyExists(t, p, key) {
					t.Fatal("deleted before publication", key)
				}
			}
		})
	}
}

// Raw windows can stop between file removals. A shared window can
// stop before (or during) the single change to its shared catalogue.
func TestSecondaryLiveInterruptedRelease(t *testing.T) {
	for _, stage := range []string{"publication", "shard", "catalogue", "range", "range-abort"} {
		t.Run(stage, func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			h, p := indexInterfaceHandler(a), windowPin(t, a)
			packed := stage == "range" || stage == "range-abort"
			fields := []string{"header"}
			if !packed {
				fields = append(fields, "block")
			}
			first := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			q := secondaryLiveHeight(first)
			receipt := secondaryLiveText(windowReceipt(t, h, first))
			secondaryBuildTest(t, h, q, "")
			secondaryBuildTest(t, h, receipt, "")
			m, r := savedLiveIndex(t, p, q), savedLiveIndex(t, p, receipt)
			shard := secondaryShardPath(m.shardDir(p), m.Pieces[0].Shard.Digest)
			stored, err := p.readHead(first.ID)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			old, ref, err := stored.openChunk(ctx, p, 0)
			if err != nil {
				t.Fatal(err)
			}
			mark := tableSegmentCheck{live: stored.liveSeed(), checked: stored.segments(), through: stored.Through, bytes: stored.Bytes}
			mark.note(ref, old)
			next, err := a.collectBitcoinFields(ctx, newBitcoinFieldMeta(1, 1, stored.Plan.Fields), nil)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := next.encodeSegment()
			if err != nil {
				t.Fatal(err)
			}
			last := hash256(headers[80:160])
			stored.Plan.To, stored.Plan.ToHash = 1, reverseHex(last[:])
			if err = newTableSegments(a).appendWindow(ctx, p, &stored, &mark, next, raw); err != nil {
				t.Fatal(err)
			}
			switch stage {
			case "range-abort":
				files, e := p.windowReleases(ctx, &stored, true)
				if e != nil {
					t.Fatal(e)
				}
				p.expiring = true
				if e = p.editResults(ctx, stored.Through, true, func(pin tableStorePin) error {
					if e := pin.releaseWindowSecondaries(ctx, &stored, files, true); e != nil {
						t.Fatal(e)
					}
					if e := pin.resultEdit.writer.flush(ctx); e != nil {
						t.Fatal(e)
					}
					return context.Canceled
				}); e != context.Canceled {
					t.Fatal("interrupted staged removal", e)
				}
			case "shard":
				if err = os.Remove(shard); err != nil {
					t.Fatal(err)
				}
			case "catalogue":
				files, err := p.windowReleases(ctx, &stored, true)
				if err != nil {
					t.Fatal(err)
				}
				if err = p.releaseWindowSecondaries(ctx, &stored, files, true); err != nil {
					t.Fatal(err)
				}
				if interim := savedLiveIndex(t, p, q); len(interim.Pieces) != 0 || interim.Source.Revision == stored.Live {
					t.Fatal("incomplete lookup made current", interim)
				}
			}
			cold := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			pending := liveList(t, cold).Sources[0]
			if pending.State != "resume" {
				t.Fatal(pending)
			}
			secondaryCall(t, cold, secondaryLiveHeight(pending), 409, nil)
			primary := p.segmentBlobPath(ref.Hash)
			if packed {
				primary = fixtureBlob(t, p, ref.Hash).path
				for _, key := range []string{m.shardKey(m.Pieces[0].Shard.Digest), r.indexKey(), r.shardKey(r.Pieces[0].Shard.Digest), "l/" + receipt.Source.ID} {
					if !keyExists(t, p, key) {
						t.Fatal("released before resume", key)
					}
				}
			}
			if _, err := os.Stat(primary); err != nil {
				t.Fatal("read removed the primary", err)
			}
			finished := liveCall(t, cold, pending.step("resume"), 200)
			checkLiveHeights(t, cold, finished, "index")
			if packed {
				for _, key := range []string{m.shardKey(m.Pieces[0].Shard.Digest), r.indexKey(), r.shardKey(r.Pieces[0].Shard.Digest), "l/" + receipt.Source.ID} {
					if keyExists(t, p, key) {
						t.Fatal("orphaned after resume", key)
					}
				}
			}
			for _, file := range []string{shard, primary, r.path(p), r.Source.dir(p), secondaryShardPath(r.shardDir(p), r.Pieces[0].Shard.Digest), filepath.Join(p.liveRunsDir(), receipt.Source.ID+".bin")} {
				if _, err := os.Stat(file); !os.IsNotExist(err) {
					t.Fatal("interrupted release left expired data", file, err)
				}
			}
		})
	}
}

func TestRC9ManualAndLive(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	appendTo := func(s tableSegmentStatus, n int) tableSegmentStatus {
		return liveCall(t, h, liveAppendBody(headers, 0, n, []string{"header"}, s.Revision), 200)
	}
	st := appendTo(tableSegmentStatus{}, 0)
	q := secondaryLiveHeight(st)
	var report secondaryDescription
	call := func(action, tag string, manual bool) {
		q.Action = action
		q.Previous = tag
		q.Manual = manual
		report = secondaryDescription{}
		secondaryCall(t, h, q, 200, &report)
	}
	inventory := func() storedLookups {
		var list storedLookups
		w := indexInterfaceCall(h, "GET", tableLookupsRoute, "")
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil {
			t.Fatalf("read inventory %d %s", w.Code, w.Body)
		}
		if list.Unavailable != 0 {
			t.Fatalf("incomplete inventory %+v", list)
		}
		return list
	}
	if len(inventory().Rows) != 0 {
		t.Fatal("an empty inventory created an index")
	}
	if w := indexInterfaceCall(h, "POST", tableLookupsRoute, "{}"); w.Code != 405 {
		t.Fatal("write command accepted by read-only route", w.Code)
	}
	if w := indexInterfaceCall(h, "GET", tableLookupsRoute+"?build=1", ""); w.Code != 400 {
		t.Fatal("arguments accepted by lookup list", w.Code)
	}
	call("build", "", true)
	list := inventory()
	if len(list.Rows) != 1 || !list.Rows[0].Available || list.Rows[0].Index.State != "ready" || !list.Rows[0].Index.Manual ||
		list.Rows[0].Index.Field != "height" || list.Rows[0].Index.ETag != report.Indexes[0].ETag ||
		list.Rows[0].secondarySource != q.Source || !recipeStoreHashValid(list.Rows[0].Key) {
		t.Fatalf("bad manual lookup %+v", list)
	}
	if len(report.Indexes) != 1 || !report.Indexes[0].Manual {
		t.Fatal(report.Indexes)
	}
	st = appendTo(st, 1)
	q = secondaryLiveHeight(st)
	checkLiveHeights(t, h, st, "scan")
	changed := inventory()
	if len(changed.Rows) != 1 || changed.Rows[0].Index.State != "stale" || changed.Rows[0].Key != list.Rows[0].Key {
		t.Fatal(changed)
	}
	call("policy", report.Indexes[0].ETag, false)
	if report.Indexes[0].Manual {
		t.Fatal(report.Indexes)
	}
	st = appendTo(st, 2)
	checkLiveHeights(t, h, st, "index")
	q = secondaryLiveHeight(st)
	var current secondaryDescription
	secondaryCall(t, h, secondaryRequest{Action: "describe", Source: q.Source}, 200, &current)
	call("remove", current.Indexes[0].ETag, false)
	if len(report.Indexes) != 0 || len(inventory().Rows) != 0 {
		t.Fatal("retained lookup")
	}
	checkLiveHeights(t, h, st, "scan")
}
