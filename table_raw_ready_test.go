package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// The first block remains missing while the remaining bytes are checked
// and durably written. A prefix acknowledgement is a separate promise.
func readyFixture(t *testing.T, n int) (*app, net.Conn, [][]byte) {
	t.Helper()
	a, peer, bodies, _ := tablePeerFixture(t)
	if n < len(bodies) {
		return a, peer, bodies
	}
	all, err := os.ReadFile("testdata/table-0-170.bin")
	if err != nil {
		t.Fatal(err)
	}
	var headers []byte
	bodies = nil
	for h := 0; h <= n; h++ {
		if len(all) < 8 || binary.LittleEndian.Uint32(all) != 0xd9b4bef9 {
			t.Fatal("test fixture")
		}
		size := int(binary.LittleEndian.Uint32(all[4:]))
		if size < 81 || size > len(all)-8 {
			t.Fatal("test body")
		}
		bodies = append(bodies, all[8:8+size])
		headers = append(headers, all[8:88]...)
		all = all[8+size:]
	}
	if err := os.WriteFile(a.headersPath, headers, 0600); err != nil {
		t.Fatal(err)
	}
	a.primeHeaderStatus()
	return a, peer, bodies
}
func readyRequest(t *testing.T, peer net.Conn, bodies [][]byte) int {
	t.Helper()
	m, err := readMessage(peer)
	if err != nil || m.command != "getdata" {
		t.Fatalf("expected getdata: %v %s", err, m.command)
	}
	for i, b := range bodies {
		if bytes.Equal(m.payload, sessionRepairBlockRequest(b)) {
			return i
		}
	}
	t.Fatal("out-of-scope request")
	return -1
}
func readyReceipt(t *testing.T, a *app, height int64) *indexedRawBody {
	t.Helper()
	target, err := a.blockHashTarget(height)
	if err != nil {
		t.Fatal(err)
	}
	var r *indexedRawBody
	eventually051(t, func() bool {
		rawSegmentMu.Lock()
		defer rawSegmentMu.Unlock()
		r, err = rawSegmentReceiptAt(context.Background(), a.dataDir, target)
		return err == nil && r != nil
	})
	return r
}
func readyRun(ctx context.Context, a *app, end int) (chan int64, chan error) {
	saved := make(chan int64, end+1)
	done := make(chan error, 1)
	go func() {
		done <- a.retainRawWindow(ctx, 1, int64(end), ctx.Err, func(h int64, hash string) error {
			if !validHash(hash) {
				return fmt.Errorf("bad hash at %d", h)
			}
			saved <- h
			return nil
		})
	}()
	return saved, done
}
func readyDone(t *testing.T, ch chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not finish")
		return nil
	}
}
func readyReply(t *testing.T, p net.Conn, raw []byte) {
	t.Helper()
	if err := writeMessage(p, "block", raw); err != nil {
		t.Fatal(err)
	}
}
func TestRawReadyLateGapAndBound(t *testing.T) {
	const n = rawVerifiedLead + 6
	a, p, bodies := readyFixture(t, n)
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	saved, done := readyRun(ctx, a, n)
	seen := make(map[int]bool)
	for len(seen) < rawVerifiedLead {
		h := readyRequest(t, p, bodies)
		if h < 1 || h > rawVerifiedLead || seen[h] {
			t.Fatalf("height %d out of window or duplicate", h)
		}
		seen[h] = true
		if h != 1 {
			readyReply(t, p, bodies[h])
		}
	}
	for h := int64(2); h <= rawVerifiedLead; h++ {
		readyReceipt(t, a, h)
	}
	rawWindowReceipt(t, a, 1, nil)
	if len(saved) != 0 {
		t.Fatal("acknowledged across gap")
	}
	d := a.network.blockDownloader()
	snap := d.snapshot()
	if snap["requests"].(uint64) != rawVerifiedLead || snap["in_flight"].(int) != 1 || snap["reserved_bytes"].(int64) > gatewayBlockDownloadBudget {
		t.Fatal(snap)
	}
	readyReply(t, p, bodies[1])
	for len(seen) < n {
		h := readyRequest(t, p, bodies)
		if h <= rawVerifiedLead || h > n || seen[h] {
			t.Fatalf("bad late request %d", h)
		}
		seen[h] = true
		readyReply(t, p, bodies[h])
	}
	if err := readyDone(t, done); err != nil {
		t.Fatal(err)
	}
	if len(saved) != n {
		t.Fatal(len(saved))
	}
	for h := int64(1); h <= n; h++ {
		if got := <-saved; got != h {
			t.Fatalf("expected %d got %d", h, got)
		}
		rawWindowReceipt(t, a, h, bodies[h])
	}
}
func TestRawReadyCancelAndReopen(t *testing.T) {
	a, p, bodies := readyFixture(t, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	saved, done := readyRun(ctx, a, 4)
	seen := map[int]bool{}
	for j := 0; j < 4; j++ {
		h := readyRequest(t, p, bodies)
		if h < 1 || h > 4 || seen[h] {
			t.Fatal(h)
		}
		seen[h] = true
	}
	for i := 4; i > 1; i-- {
		readyReply(t, p, bodies[i])
		readyReceipt(t, a, int64(i))
	}
	first := readyReceipt(t, a, 2)
	cancel()
	if err := readyDone(t, done); !errors.Is(err, context.Canceled) || len(saved) != 0 {
		t.Fatalf("cancelled: %v, %d", err, len(saved))
	}
	rawWindowReceipt(t, a, 1, nil)
	eventually051(t, func() bool { return a.network.blockDownloader().snapshot()["reserved_bytes"].(int64) == 0 })
	// A new owner asks for exactly the missing body. The other three must
	// reopen and reverify locally without publishing a second payload.
	ctx2, stop := context.WithTimeout(context.Background(), 12*time.Second)
	defer stop()
	saved, done = readyRun(ctx2, a, 4)
	if h := readyRequest(t, p, bodies); h != 1 {
		t.Fatalf("redownloaded %d", h)
	}
	readyReply(t, p, bodies[1])
	if err := readyDone(t, done); err != nil || len(saved) != 4 {
		t.Fatalf("reopen: %v (%d)", err, len(saved))
	}
	if requests := a.network.blockDownloader().snapshot()["requests"].(uint64); requests != 5 {
		t.Fatal(requests)
	}
	second := readyReceipt(t, a, 2)
	if *first.Segment != *second.Segment {
		t.Fatal("saved a duplicate frame")
	}
	for h := int64(1); h <= 4; h++ {
		if got := <-saved; got != h {
			t.Fatal(got)
		}
		rawWindowReceipt(t, a, h, bodies[h])
	}
}
func TestRawReadyDamagedBeforeGapCloses(t *testing.T) {
	for _, what := range []string{"body", "header", "count", "withdrawn", "frame"} {
		t.Run(what, func(t *testing.T) {
			a, p, bodies := readyFixture(t, 2)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			saved, done := readyRun(ctx, a, 2)
			if readyRequest(t, p, bodies)+readyRequest(t, p, bodies) != 3 {
				t.Fatal("expected two heights")
			}
			readyReply(t, p, bodies[2])
			r := readyReceipt(t, a, 2)
			if len(saved) != 0 {
				t.Fatal("premature checkpoint")
			}
			path := rawSegmentPath(a.dataDir, r.Segment.File)
			at := r.Segment.Offset
			buf := []byte{0}
			switch what {
			case "body":
				at += rawSegmentFrameBytes + int64(len(bodies[2])-1)
				buf[0] = bodies[2][len(bodies[2])-1] ^ 1
			case "frame":
				buf[0] = 'X'
			case "header":
				path = a.headersPath
				at = 160
				buf[0] = bodies[2][0] ^ 1
			case "count", "withdrawn":
				path = rawBodyCatalogHeightPath(a.dataDir, 2)
				at = 2 * rawSegmentMapBytes
				if what == "count" {
					hash := hash256(bodies[2][:80])
					var err error
					buf, err = encodeRawBodyCatalog(2, reverseHex(hash[:]), r, r.transactionCount+1)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			f, err := os.OpenFile(path, os.O_RDWR, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.WriteAt(buf, at)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			readyReply(t, p, bodies[1])
			err = readyDone(t, done)
			if err == nil || !strings.Contains(err.Error(), "block 2") || len(saved) != 1 || <-saved != 1 {
				t.Fatalf("%s changed yet checkpoint crossed gap: %v", what, err)
			}
		})
	}
}
func TestRawReadyRejectBadLaterBody(t *testing.T) {
	a, p, bodies := readyFixture(t, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	saved, done := readyRun(ctx, a, 2)
	if readyRequest(t, p, bodies)+readyRequest(t, p, bodies) != 3 {
		t.Fatal("expected two heights")
	}
	bad := bytes.Clone(bodies[2])
	bad[len(bad)-1] ^= 1
	readyReply(t, p, bad)
	err := readyDone(t, done)
	if err == nil || len(saved) > 0 || !strings.Contains(err.Error(), "block 2") {
		t.Fatalf("invalid response: %v", err)
	}
	rawWindowReceipt(t, a, 1, nil)
	rawWindowReceipt(t, a, 2, nil)
}
func TestRawReadyMerkleEquivalent(t *testing.T) {
	// Independent copy of the pre-optimization rule. Check equal real pairs
	// at higher levels too, not only duplicate adjacent transaction IDs.
	reference := func(in [][32]byte) ([32]byte, bool) {
		if len(in) == 0 {
			return [32]byte{}, false
		}
		current := slices.Clone(in)
		duplicate := false
		for len(current) > 1 {
			for i := 0; i+1 < len(current); i += 2 {
				if current[i] == current[i+1] {
					duplicate = true
				}
			}
			if len(current)%2 == 1 {
				current = append(current, current[len(current)-1])
			}
			next := make([][32]byte, len(current)/2)
			for i := range next {
				next[i] = hash256(append(append([]byte{}, current[i*2][:]...), current[i*2+1][:]...))
			}
			current = next
		}
		return current[0], duplicate
	}
	for n := 0; n < 136; n++ {
		hashes := make([][32]byte, n)
		for i := range hashes {
			hashes[i] = hash256([]byte{byte(i), byte(n)})
		}
		for stride := 0; stride <= min(n/2, 32); stride = max(1, stride*2) {
			copy(hashes[stride:2*stride], hashes[:stride])
			orig := slices.Clone(hashes)
			want, dup := reference(orig)
			got, mutated := merkleTree(hashes)
			if !slices.Equal(orig, hashes) || got != want || mutated != dup {
				t.Fatalf("mismatch size %d stride %d", n, stride)
			}
		}
	}
}

func TestRawReadyReviewRangePauseRestart(t *testing.T) {
	a, peer, bodies, _ := tablePeerFixture(t)
	defer a.closeRawRange()
	q := rawRunRequest(t, a, 1, 4)
	run := rawRangePost(t, a, "run", q, 200)
	seen := map[int]bool{}
	for len(seen) < 4 {
		h := readyRequest(t, peer, bodies)
		if h < 1 || h > 4 || seen[h] {
			t.Fatal("unexpected request", h)
		}
		seen[h] = true
	}
	for h := 2; h <= 4; h++ {
		readyReply(t, peer, bodies[h])
	}
	eventually051(t, func() bool {
		r := a.rawRange.snapshot()
		return r.State == "running" && r.ID == run.ID && r.Through == 0 && strings.Contains(r.Message, "Block 1 pending") && strings.Contains(r.Message, "3 later blocks")
	})
	v := waitRawCoverage(t, a)
	if *v.Total != 3 || len(v.Ranges) != 1 || v.Ranges[0] != (heightInterval{2, 4}) {
		t.Fatal("inaccurate inventory", v)
	}
	cmd := func(s string) { rawRangePost(t, a, "control", map[string]any{"id": run.ID, "action": s}, 200) }
	cmd("pause")
	rawRangeRestart(t, a)
	paused := rawRangeWait(t, a, "paused")
	if paused.ID != run.ID || paused.Through != 0 || paused.Follow || paused.From != 1 || paused.To != 4 {
		t.Fatal(paused)
	}
	eventually051(t, func() bool { return a.network.blockDownloader().snapshot()["reserved_bytes"].(int64) == 0 })
	replies := tablePeerReplies(peer, bodies[1])
	cmd("resume")
	complete := rawRangeWait(t, a, "complete")
	if err := <-replies; err != nil {
		t.Fatal(err)
	}
	if complete.Through != 4 || complete.ID != run.ID {
		t.Fatal(complete)
	}
	if requests := a.network.blockDownloader().snapshot()["requests"].(uint64); requests != 5 {
		t.Fatalf("replayed %d requests", requests)
	}
	for h := int64(1); h <= 4; h++ {
		rawWindowReceipt(t, a, h, bodies[h])
	}
}
func TestRawReadySwitchSourceWhileWaiting(t *testing.T) {
	a, peer, bodies, _ := tablePeerFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	saved, done := readyRun(ctx, a, 3)
	for i := 0; i < 3; i++ {
		readyRequest(t, peer, bodies)
	}
	a.settingsMu.Lock()
	a.settings.NetworkDisabledByCore = true
	a.settingsMu.Unlock()
	d := a.network.blockDownloader()
	d.signal()
	if err := readyDone(t, done); !errors.Is(err, errRawWaitingPeers) || len(saved) != 0 {
		t.Fatalf("source switch: %v saved %d", err, len(saved))
	}
	eventually051(t, func() bool { return d.snapshot()["reserved_bytes"].(int64) == 0 })
	if d.snapshot()["requests"].(uint64) != 3 {
		t.Fatal("requested again after source changed")
	}
	for h := int64(1); h <= 3; h++ {
		rawWindowReceipt(t, a, h, nil)
	}
}
func TestRawReadyReassignOnlyStalledPrefix(t *testing.T) {
	a, p, bodies, _ := tablePeerFixture(t)
	q := rawWindowPeer(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d := a.network.blockDownloader()
	d.mu.Lock()
	d.stallTimeout = 350 * time.Millisecond
	d.mu.Unlock()
	saved, done := readyRun(ctx, a, 2)
	one, two := readyRequest(t, p, bodies), readyRequest(t, q, bodies)
	if one+two != 3 {
		t.Fatal(one, two)
	}
	other := p
	if one == 1 {
		other = q
	}
	readyReply(t, other, bodies[2])
	readyReceipt(t, a, 2)
	if len(saved) != 0 {
		t.Fatal("early prefix advance")
	}
	if h := readyRequest(t, other, bodies); h != 1 {
		t.Fatal("re-requested durable successor", h)
	}
	readyReply(t, other, bodies[1])
	if e := readyDone(t, done); e != nil || len(saved) != 2 || <-saved != 1 || <-saved != 2 {
		t.Fatal(e)
	}
	stats := d.snapshot()
	if stats["requests"].(uint64) != 3 || stats["responses"].(uint64) != 2 || stats["window_stalls"].(uint64) != 1 {
		t.Fatal(stats)
	}
}
func TestRawReadyLocalBoundary(t *testing.T) {
	a, p, bodies := readyFixture(t, 20)
	target, err := a.blockHashTarget(17)
	if err != nil {
		t.Fatal(err)
	}
	view, err := parseBlockAtTarget(target, bodies[17], "existing", false)
	if err != nil {
		t.Fatal(err)
	}
	first, err := retainVerifiedRawBlock(context.Background(), a.dataDir, view, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	saved, done := readyRun(ctx, a, 20)
	seen := map[int]bool{}
	for len(seen) < 19 {
		h := readyRequest(t, p, bodies)
		if h == 17 || h < 1 || h > 20 || seen[h] || h > 17 && len(seen) < 16 {
			t.Fatalf("undesired request at %d after %d", h, len(seen))
		}
		seen[h] = true
		readyReply(t, p, bodies[h])
	}
	if e := readyDone(t, done); e != nil || len(saved) != 20 {
		t.Fatal(e, len(saved))
	}
	after := readyReceipt(t, a, 17)
	if *first.RawBody.Segment != *after.Segment {
		t.Fatal("duplicated at local boundary")
	}
	for h := int64(1); h <= 20; h++ {
		if <-saved != h {
			t.Fatal("out of order")
		}
	}
}
func TestRawReadyAdaptiveFlow(t *testing.T) {
	a := independentTestApp(t)
	d := a.network.blockDownloader()
	for i := 0; i < 10; i++ {
		p, q := net.Pipe()
		t.Cleanup(func() { q.Close() })
		s := sessionRepairManaged(t, a, p, fmt.Sprintf("127.0.0.1:%d", 60900+i))
		a.network.mu.Lock()
		s.peer.services = nodeNetworkService
		s.blockWork.active = 1
		a.network.mu.Unlock()
	}
	target := blockTarget{Height: 123}
	now := a.network.now()
	d.mu.Lock()
	for i := range d.rawReplies {
		d.rawReplies[i] = now.Add(-2 * time.Second)
	}
	old := d.rawFlowLocked(now)
	for i := 0; i < 10; i++ {
		d.rawReplies[i] = now.Add(-50 * time.Millisecond)
	}
	recent := d.rawFlowLocked(now)
	d.mu.Unlock()
	if old != 0 || recent != 10 {
		t.Fatal(old, recent)
	}
	if a.network.reserveBlockSlot(nil, target, old) != nil {
		t.Fatal("overqueued while pool was slow")
	}
	if a.network.reserveBlockSlot(nil, target, recent) == nil {
		t.Fatal("failed to expand after a full wave")
	}
	if a.network.reserveBlockTarget(nil, target) == nil {
		t.Fatal("blocked explicit demand")
	}
}
func TestRawReadyPageGuard(t *testing.T) {
	a := independentTestApp(t)
	entries := rawCoverageMetadataFixture(t, a, []heightInterval{{0, 4}})
	var page rawFramePage
	defer page.finish()
	for _, entry := range entries {
		ok, e := page.present(a.dataDir, entry)
		if e != nil || !ok {
			t.Fatal(e)
		}
	}
	if e := os.Truncate(rawSegmentPath(a.dataDir, 0), 100); e != nil {
		t.Fatal(e)
	}
	if err := page.finish(); err == nil {
		t.Fatal("accepted segment truncated during page scan")
	}
	if page.file != nil {
		t.Fatal("held segment beyond page")
	}
}
func TestRawReadyPageAtomicallyRejectsBadCoordinate(t *testing.T) {
	a := independentTestApp(t)
	rawCoverageMetadataFixture(t, a, []heightInterval{{0, 4}})
	f, err := os.OpenFile(rawBodyCatalogHeightPath(a.dataDir, 0), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte{0}, 3*rawSegmentMapBytes)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	m := &rawCoverageState{root: a.dataDir, headers: a.headersPath, d: rawCoverageDocument{AnchorHeight: 4}}
	if e := m.scanRawPageLocked(context.Background()); e == nil || m.d.Cursor != 0 || len(m.d.Ranges) > 0 {
		t.Fatalf("published part of damaged page: %v %+v", e, m.d)
	}
}
