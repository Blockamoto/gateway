package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
)

// Corrupt an interior byte and put back the exact old modification time.
func rewriteSegmentSameTime(t *testing.T, path string, offset int) {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[offset] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if now, err := os.Stat(path); err != nil || !now.ModTime().Equal(st.ModTime()) || now.Size() != st.Size() {
		t.Fatal("expected identical timestamp and size")
	}
}

func earlierSegmentBlob(t *testing.T, a *app, src tableSegmentStatus) fixtureSection {
	t.Helper()
	p, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	h, err := p.readHead(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Tail) != 2 {
		t.Fatalf("expected two chunks, got %d", len(h.Tail))
	}
	return fixtureBlob(t, p, h.Tail[0].Hash)
}

func TestTableSegmentsSameStampLoss(t *testing.T) {
	for _, mode := range []string{"scan", "scope", "checkpoint write", "save", "reopen", "list", "progress", "cold", "during resume"} {
		t.Run(mode, func(t *testing.T) {
			a, h, src := checkpointFixture(t)
			path := earlierSegmentBlob(t, a, src)
			example := makeRunExample("fields", "amount", src.ToHash, 1)
			saved := runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", src), 200)
			picture := checkpointSample(src, 1)
			checkpoint := checkpointInfo(t, h, src, "none", picture)
			scanRequest(t, h, src, "&scope=scan&height=1", 200)
			if mode == "during resume" {
				h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
				segmentCall(t, h, src.step("resume"), 200)
			}
			path.change(t, 30)
			switch mode {
			case "scan":
				scanRequest(t, h, src, "&scope=scan&height=1", 409)
			case "scope":
				scanRequest(t, h, src, "&scope=header&height=1", 409)
			case "checkpoint write":
				checkpointResponse(t, h, checkpointRequest(src, checkpoint.Version, picture), 409)
			case "save":
				runCall(t, h, tableRunsRoute, requestSegmentRun(example, saved.Revision, src), 409)
			case "list":
				if rows := runList(t, h); len(rows) != 1 || rows[0].State == "ready" {
					t.Fatal("stale calculation list", rows)
				}
			case "progress":
				if st := segmentCall(t, h, "?id="+src.ID, 200); st.State == "ready" || st.Checked != 0 {
					t.Fatal("stale progress", st)
				}
			case "reopen":
				if got := runCall(t, h, saved.route(), "", 200); got.State == "ready" || got.Values != nil {
					t.Fatal("served a saved result with a damaged prefix")
				}
			case "cold":
				h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
				if got := segmentCall(t, h, src.step("resume"), 200); got.State != "damaged" || got.Checked != 0 {
					t.Fatal(got)
				}
			case "during resume":
				segmentCall(t, h, src.step("resume"), 200)
			}
			scanRequest(t, h, src, "", 409)
			checkpointResponse(t, h, checkpointRequest(src, checkpoint.Version, nil), 409)
			if got := runCall(t, h, saved.route(), "", 200); got.State == "ready" || got.Values != nil {
				t.Fatal("served a stale result")
			}
		})
	}
}

func TestTableSegmentsSameStampSelectedHeaderBeforeAnotherScan(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	s := createSegment(t, h, 0, 2, []string{"header"})
	for range 3 {
		s = segmentCall(t, h, segmentLimit(s, 1), 200)
	}
	const scan = "&scope=scan&height=0"
	scanRequest(t, h, s, scan, 200)
	rewriteSegmentSameTime(t, a.headersPath, 100)
	scanRequest(t, h, s, scan, 409)
}

func TestTableSegmentsLargeSourceBoundedVerification(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("no directory events on this platform")
	}
	a, _, _ := tableHashFixture(t)
	service := newTableSegments(a)
	service.verifyBudget = 1 // two tiny chunks take the large-source path
	h := http.HandlerFunc(service.handle)
	src := createSegment(t, h, 0, 1, []string{"header"})
	for range 2 {
		src = segmentCall(t, h, segmentLimit(src, 1), 200)
	}
	// Shared ranges preserve the proof over our own writes. Break the
	// proof deliberately to exercise bounded rechecking.
	if src.State == "ready" {
		a.txFiles.guard.close()
		src = segmentCall(t, h, "?id="+src.ID, 200)
	}
	if src.State != "resume" || src.Through != 1 || src.Checked != 0 || src.VerifiedThrough != -1 {
		t.Fatal(src)
	}
	if first := segmentCall(t, h, src.step("resume"), 200); first.Checked != 1 || first.VerifiedThrough != 0 {
		t.Fatal(first)
	}
	// A lost event queue invalidates the previous cursor even mid-resume.
	a.txFiles.guard.close()
	if state := segmentCall(t, h, "?id="+src.ID, 200); state.State != "resume" || state.Checked != 0 {
		t.Fatal(state)
	}
	for n := 1; n <= 2; n++ {
		state := segmentCall(t, h, src.step("resume"), 200)
		if state.Checked != n || state.Revision != src.Revision || n == 2 && state.State != "ready" {
			t.Fatal(state)
		}
	}
	for range 4 {
		if state := segmentCall(t, h, "?id="+src.ID, 200); state.State != "ready" || state.Checked != 2 {
			t.Fatal(state)
		}
		scanRequest(t, h, src, "&scope=scan&height=1", 200)
	}
	path := earlierSegmentBlob(t, a, src)
	path.change(t, 30)
	if state := segmentCall(t, h, "?id="+src.ID, 200); state.State != "resume" || state.Checked != 0 {
		t.Fatal(state)
	}
	if state := segmentCall(t, h, src.step("resume"), 200); state.State != "damaged" {
		t.Fatal(state)
	}
}

func TestTableSegmentsSealReuseAndRecovery(t *testing.T) {
	a, h, src := checkpointFixture(t)
	path := earlierSegmentBlob(t, a, src)
	svc := newTableSegments(a)
	p, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := p.readHead(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err := svc.read(context.Background(), "", &tableSegmentRequest{ID: src.ID, Previous: src.Revision}); err != nil {
			t.Fatal(err)
		}
	}
	seal := svc.checks[src.ID].seal
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		if seal.data == nil || seal.headers == nil {
			t.Fatal("local fixture did not arm the directory guards")
		}
	}
	for range 50 {
		if err = svc.confirmSegmentLocked(context.Background(), p, &head); err != nil || svc.checks[src.ID].seal != seal {
			t.Fatal("recreated a guard or lost verified data", err)
		}
	}
	path.change(t, 30)
	if err = svc.confirmSegmentLocked(context.Background(), p, &head); err == nil {
		t.Fatal("trusted an altered chunk")
	}
	path.change(t, 30)
	for range 2 {
		if _, _, err := svc.read(context.Background(), "", &tableSegmentRequest{ID: src.ID, Previous: src.Revision}); err != nil {
			t.Fatal(err)
		}
	}
	if err = svc.confirmSegmentLocked(context.Background(), p, &head); err != nil {
		t.Fatal(err)
	}
	scanRequest(t, h, src, "&scope=scan&height=1", 200)
}

// Model a completed file mutation with the exact old timestamp and a delayed
// OS notification. A repeat probe still returns the original generation.
// A verified prefix must fail even when the changed file is on a prior page.
func TestTableSegmentsDelayedNotification(t *testing.T) {
	for _, mode := range []string{"source", "source-headers", "live", "live-headers"} {
		t.Run(mode, func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			service, handler := tablePeerRoutes(a)
			var row tableSegmentStatus
			live := strings.HasPrefix(mode, "live")
			if live {
				row = liveCall(t, handler, liveAppendBody(headers, 0, 0, []string{"header"}, ""), 200)
				row = liveCall(t, handler, liveAppendBody(headers, 0, 1, []string{"header"}, row.Revision), 200)
			} else {
				row = createSegment(t, handler, 0, 1, []string{"header"})
				for range 2 {
					row = segmentCall(t, handler, segmentLimit(row, 1), 200)
				}
			}
			pin, err := a.pinTableStoreLocked()
			if err != nil {
				t.Fatal(err)
			}
			pin.live = live
			head, err := pin.readHead(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row.State != "ready" || len(head.Tail) != 2 || service.requiresSegmentWatch(&head) {
				t.Fatal("expected a small verified source", row)
			}
			mark := service.checks[row.ID]
			// Use a synthetic seal so this works on systems without native events too.
			held := segmentSeal{data: &segmentWatch{}, headers: &segmentWatch{}}
			if live {
				for i := range held.live {
					held.live[i] = &segmentWatch{}
				}
			}
			mark.seal = held
			service.checks[row.ID] = mark
			probe := func(tableStorePin) segmentSeal { return held }
			ctx := context.Background()
			if err := service.confirmWithProbe(ctx, pin, &head, probe); err != nil {
				t.Fatal("unchanged source failed verification", err)
			}
			if strings.HasSuffix(mode, "-headers") {
				rewriteSegmentSameTime(t, a.headersPath, 30)
			} else {
				fixtureBlob(t, pin, head.Tail[0].Hash).change(t, 30)
			}
			if err := service.confirmWithProbe(ctx, pin, &head, probe); err == nil {
				t.Fatal("accepted modified data before the directory change arrived")
			}
			if _, retained := service.checks[row.ID]; retained {
				t.Fatal("kept the earlier verification after a content mismatch")
			}
		})
	}
}

// During a cold restart an unrelated header notification can arrive after
// the first read. A single bounded retry may confirm the very same trace.
// A changed byte or a second change during the retry must invalidate it.
func TestTableSegmentsNoticeDuringResume(t *testing.T) {
	for _, mode := range []string{"late", "changed", "unstable"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := tableBodyFixture(t, 2)
			service, handler := tablePeerRoutes(a)
			row := createSegment(t, handler, 0, 1, []string{"header"})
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
			if row.State != "ready" || head.segments() != 2 {
				t.Fatal(row)
			}
			first := segmentSeal{data: &segmentWatch{}, headers: &segmentWatch{}}
			after := segmentSeal{data: first.data, headers: &segmentWatch{}}
			checks := 0
			probe := func(tableStorePin) segmentSeal {
				checks++
				switch checks {
				case 1:
					return first
				case 2:
					if mode == "changed" {
						fixtureBlob(t, pin, head.Tail[0].Hash).change(t, 30)
					}
				case 3:
					if mode == "unstable" {
						return segmentSeal{data: &segmentWatch{}, headers: after.headers}
					}
				default:
					t.Fatal("verification exceeded its retry budget")
				}
				return after
			}
			got := service.progressWithProbe(context.Background(), pin, &head, probe)
			if got.Revision != row.Revision {
				t.Fatal("verification changed the revision")
			}
			if mode == "late" {
				if got.State != "ready" || got.Checked != 2 || checks != 3 || service.checks[row.ID].seal != after {
					t.Fatalf("delayed notice dropped valid progress after %d checks: %+v", checks, got)
				}
			} else if got.State != "resume" || got.Checked != 0 || got.VerifiedThrough != -1 {
				t.Fatalf("retained a changed source: %+v", got)
			}
		})
	}
}

func TestTableSegmentsWatchBudgetEdges(t *testing.T) {
	s := newTableSegments(nil)
	for _, tc := range []struct {
		count    int
		size     int64
		required bool
	}{
		{1, 64 << 20, false}, {8, 64 << 20, false}, {8, (64 << 20) + 1, true},
		{9, (8 << 20) + 1, true}, {9, 8 << 20, false}, {64, 8 << 20, false},
		{64, (8 << 20) + 1, true}, {65, 1, true},
	} {
		h := tableSegmentHead{Bytes: tc.size, Tail: make([]tableSegmentRef, tc.count)}
		if s.requiresSegmentWatch(&h) != tc.required {
			t.Fatalf("unexpected watch limit: %+v", tc)
		}
	}
	s.verifyBudget = 256
	if !s.requiresSegmentWatch(&tableSegmentHead{Bytes: 257, Tail: make([]tableSegmentRef, 1)}) {
		t.Fatal("ignored smaller verification budget")
	}
}

func TestTableSegmentsUnavailableWatchAndRecovery(t *testing.T) {
	a, _, src := checkpointFixture(t)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := newTableSegments(a)
	ctx := context.Background()
	missing := func(tableStorePin) segmentSeal { return segmentSeal{} }
	check := func(row tableSegmentStatus) {
		t.Helper()
		if row.State != "unavailable" || row.VerifiedThrough != -1 || row.Checked != 0 || row.Through != 1 || row.Revision != src.Revision ||
			!strings.Contains(row.Message, "file change notifications") || strings.Contains(row.Message, "resume") {
			t.Fatalf("missing watch returned misleading progress: %+v", row)
		}
	}
	// Even a cold load should report the limitation before asking a user
	// to recheck all chunks on a drive that cannot hold a stable seal.
	s.verifyBudget = 1
	check(s.progressWithProbe(ctx, pin, &head, missing))
	s.verifyBudget = 4 * bitcoinFieldMaxBytes
	for range 2 {
		if _, _, err = s.read(ctx, "", &tableSegmentRequest{ID: src.ID, Previous: src.Revision}); err != nil {
			t.Fatal(err)
		}
	}
	// Both guards are required for an oversize source. A repeated poll
	// must stop at the first probe, never reach the end of a full rehash.
	s.verifyBudget = 1
	for _, available := range []segmentSeal{{}, {data: &segmentWatch{}}, {headers: &segmentWatch{}}} {
		for range 10 {
			n := 0
			probe := func(tableStorePin) segmentSeal { n++; return available }
			check(s.progressWithProbe(ctx, pin, &head, probe))
			if n != 1 {
				t.Fatalf("unbounded progress work: %d probes", n)
			}
			if err = s.confirmWithProbe(ctx, pin, &head, probe); !errors.Is(err, errTableSegmentNotifications) || n != 2 {
				t.Fatalf("reused unverified data or attempted a full scan: %d %v", n, err)
			}
		}
	}
	// If the secondary guard fails while rechecking selected headers, do
	// not publish a result or tell the user to keep resuming indefinitely.
	mark := s.checks[src.ID]
	if mark.seal.data != nil {
		n := 0
		probe := func(tableStorePin) segmentSeal {
			n++
			if n == 1 {
				return segmentSeal{data: mark.seal.data, headers: &segmentWatch{}}
			}
			return segmentSeal{}
		}
		check(s.progressWithProbe(ctx, pin, &head, probe))
		if n != 2 {
			t.Fatal("did not recheck selected headers")
		}
	}
	s.verifyBudget = 4 * bitcoinFieldMaxBytes
	if row := s.progressWithProbe(ctx, pin, &head, missing); row.State != "ready" {
		t.Fatal("small range should rehash without notifications", row)
	}
	path := earlierSegmentBlob(t, a, src)
	path.change(t, 30)
	if err = s.confirmWithProbe(ctx, pin, &head, missing); !errors.Is(err, errTableSegmentDamage) {
		t.Fatalf("no-watch fallback failed to detect changed bytes: %v", err)
	}
	if saved, err := pin.readHead(src.ID); err != nil || saved.Checksum != src.Revision {
		t.Fatal("verification changed the saved source", err)
	}
}
