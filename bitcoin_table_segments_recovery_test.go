package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func resumeBatch(row tableSegmentStatus, n int) string {
	return strings.TrimSuffix(row.step("resume"), "}") + fmt.Sprintf(",\"max_chunks\":%d}", n)
}

// Inject cancellation exactly between chunks while the request owns the
// service slot. No timer, notification ordering or disk speed is assumed.
type cancelSegmentBatch struct {
	context.Context
	stop    context.CancelFunc
	reached func() bool
}

func (c cancelSegmentBatch) Err() error {
	if c.reached() {
		c.stop()
	}
	return c.Context.Err()
}

func TestTableSegmentsBatchedRecheckCancellation(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	_, h := tablePeerRoutes(a)
	row := createSegment(t, h, 0, 2, []string{"header"})
	for range 3 {
		row = segmentCall(t, h, segmentLimit(row, 1), 200)
	}
	svc, h := tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := cancelSegmentBatch{base, cancel, func() bool { return svc.checks[row.ID].checked == 1 }}
	count := 32
	_, code, err := svc.read(ctx, "", &tableSegmentRequest{Action: "resume", ID: row.ID, Previous: row.Revision, MaxChunks: &count})
	if code != 503 || !errors.Is(err, context.Canceled) {
		t.Fatal(code, err)
	}
	part := segmentCall(t, h, "?id="+row.ID, 200)
	if part.State != "resume" || part.Checked != 1 || part.VerifiedThrough != 0 || part.Revision != row.Revision {
		t.Fatal(part)
	}
	final := segmentCall(t, h, resumeBatch(part, 32), 200)
	if final.State != "ready" || final.Checked != 3 || final.VerifiedThrough != 2 || final.Revision != row.Revision {
		t.Fatal(final)
	}
}

func TestTablePeersInvalidBodyDoesNotRetry(t *testing.T) {
	a, peer, blocks, _ := tablePeerFixture(t)
	_, h := tablePeerRoutes(a)
	row := createSegment(t, h, 1, 3, []string{"header", "transactions"})
	bad := bytes.Clone(blocks[2])
	bad[len(bad)-1] ^= 0x80
	done := tablePeerReplies(peer, blocks[1], bad)
	paused := segmentCall(t, h, tableAllowPeers(row.step("advance")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if paused.State != "blocked" || paused.BlockedReason != "missing" || paused.Segments != 1 || paused.VerifiedThrough != 1 || paused.Next != 2 {
		t.Fatal("invalid peer block was accepted or scheduled for a blind retry", paused)
	}
	tablePeerNoRaw(t, a, 2)
}

func TestTableSegmentsResumeBatches(t *testing.T) {
	a := segmentFindFixture(t)
	_, h := tablePeerRoutes(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	row := createSegment(t, h, 0, 170, fields)
	for row.State == "active" {
		row = segmentCall(t, h, segmentLimit(row, 5), 200)
	}
	if row.State != "ready" || row.Segments != 35 {
		t.Fatal(row)
	}
	// Neither the original blocks nor the initial confirmation are
	// available at restart. A step still checks only one saved chunk.
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "withheld")); err != nil {
		t.Fatal(err)
	}
	_, h = tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for _, bad := range []string{"0", "-1", "33", "3.5", "\"3\"", "null"} {
		segmentCall(t, h, strings.Replace(resumeBatch(row, 23), "23}", bad+"}", 1), 400)
	}
	segmentCall(t, h, strings.Replace(resumeBatch(row, 3), "resume", "advance", 1), 400)
	segmentCall(t, h, `{"action":"create","from":0,"to":1,"fields":["header"],"max_chunks":2}`, 400)
	segmentCall(t, h, tableAllowPeers(resumeBatch(row, 32)), 400)
	next := segmentCall(t, h, row.step("resume"), 200)
	if next.State != "resume" || next.Checked != 1 || next.VerifiedThrough != 4 {
		t.Fatal(next)
	}
	next = segmentCall(t, h, resumeBatch(next, 2), 200)
	if next.State != "resume" || next.Checked != 3 || next.VerifiedThrough != 14 {
		t.Fatal(next)
	}
	// The time budget may stop a batch early on slow media.
	for next.State == "resume" {
		before := next
		next = segmentCall(t, h, resumeBatch(next, 32), 200)
		if next.Checked <= before.Checked || next.Checked > before.Checked+32 || next.VerifiedThrough <= before.VerifiedThrough {
			t.Fatal("bad resume progress", before, next)
		}
	}
	if next.State != "ready" || next.Revision != row.Revision || next.VerifiedThrough != 170 || next.Bytes != row.Bytes || next.Checked != 35 {
		t.Fatal("lost saved coverage", next)
	}
	if p := scanRequest(t, h, next, "&scope=scan&height=170&parts=outputs", 200); len(p.Parts["outputs"]) != 3 {
		t.Fatal("missing block 170 outputs", p)
	}
}

func TestTableSegmentsLiveResumeBatches(t *testing.T) {
	a, headers := tableBodyFixture(t, 0)
	_, h := tablePeerRoutes(a)
	fields := []string{"header"}
	var row tableSegmentStatus
	for i := 0; i < 3; i++ {
		row = liveCall(t, h, liveAppendBody(headers, 0, i, fields, row.Revision), 200)
	}
	_, h = tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	liveCall(t, h, strings.TrimSuffix(liveAppendBody(headers, 0, 0, fields, ""), "}")+`,"max_chunks":2}`, 400)
	part := liveCall(t, h, resumeBatch(row, 2), 200)
	if part.State != "resume" || part.Checked != 2 || part.VerifiedThrough != 1 || part.Revision != row.Revision {
		t.Fatal(part)
	}
	restored := liveCall(t, h, resumeBatch(part, 32), 200)
	if restored.State != "ready" || restored.Checked != 3 || restored.VerifiedThrough != 2 || restored.Revision != row.Revision {
		t.Fatal(restored)
	}
}

func TestTableSegmentsBatchedRecheckDamage(t *testing.T) {
	a, _ := tableBodyFixture(t, 0)
	_, h := tablePeerRoutes(a)
	row := createSegment(t, h, 0, 2, []string{"header"})
	for range 3 {
		row = segmentCall(t, h, segmentLimit(row, 1), 200)
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	chunk := fixtureBlob(t, pin, head.Tail[1].Hash)
	path := chunk.path
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	chunk.change(t, 10)
	_, h = tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	broken := segmentCall(t, h, resumeBatch(row, 32), 200)
	if broken.State != "damaged" || broken.Checked != 1 || broken.VerifiedThrough != 0 || broken.Revision != row.Revision {
		t.Fatal("crossed a damaged chunk", broken)
	}
	scanRequest(t, h, row, "&scope=scan&height=2", 409)
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	_, h = tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	restored := segmentCall(t, h, resumeBatch(row, 32), 200)
	if restored.State != "ready" || restored.Checked != 3 || restored.VerifiedThrough != 2 || restored.Revision != row.Revision {
		t.Fatal(restored)
	}
}

// Inject a full drive at each durable write boundary without filling real
// storage. In particular a complete data file does not advance the run
// unless publication of its head succeeds.
func TestTableSegmentsDiskPause(t *testing.T) {
	for _, stage := range []string{"preflight", "data", "head", "write-error"} {
		t.Run(stage, func(t *testing.T) {
			a, _ := tableBodyFixture(t, 2)
			svc, h := tablePeerRoutes(a)
			fields := []string{"header", "transactions", "outputs", "value_sats"}
			svc.space = func(string) (uint64, error) { return 0, nil }
			segmentCall(t, h, `{"action":"create","from":0,"to":1,"fields":["header"]}`, http.StatusInsufficientStorage)
			svc.space = nil
			start := createSegment(t, h, 0, 1, fields)
			first := segmentCall(t, h, segmentLimit(start, 1), 200)
			pin, err := a.pinTableStoreLocked()
			if err != nil {
				t.Fatal(err)
			}
			svc.space = func(dir string) (uint64, error) {
				switch {
				case stage == "preflight" && dir == pin.path, stage == "data" && filepath.Base(filepath.Dir(dir)) == "data", stage == "head" && dir == pin.segmentsDir():
					return tableStoreHeadroom, nil
				case stage == "write-error" && dir == pin.segmentsDir():
					return 0, &os.PathError{Op: "write", Path: dir, Err: syscall.ENOSPC}
				}
				return tableAvailableSpace(dir)
			}
			paused := segmentCall(t, h, first.step("advance"), 200)
			if paused.State != "blocked" || paused.BlockedReason != "space" || paused.Next != 1 || paused.Segments != 1 || paused.Revision != first.Revision || paused.VerifiedThrough != 0 || paused.Bytes != first.Bytes {
				t.Fatal("bad pause", paused)
			}
			saved, err := pin.readHead(first.ID)
			if err != nil || saved.Through != 0 || saved.Checksum != first.Revision {
				t.Fatal("uncommitted progress became visible", err, saved)
			}
			if err := os.Remove(filepath.Join(a.dataDir, "indexes", "sources", genesisHashDisplay+".block")); err != nil {
				t.Fatal(err)
			}
			_, h = tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			cold := createSegment(t, h, 0, 1, fields)
			if cold.State != "resume" || cold.Revision != first.Revision {
				t.Fatal(cold)
			}
			checked := segmentCall(t, h, resumeBatch(cold, 32), 200)
			if checked.State != "active" || checked.Next != 1 || checked.BlockedReason != "" {
				t.Fatal(checked)
			}
			final := segmentCall(t, h, checked.step("advance"), 200)
			if final.State != "ready" || final.Checked != 2 || final.VerifiedThrough != 1 || final.BlockedReason != "" {
				t.Fatal(final)
			}
			scanRequest(t, h, final, "&scope=scan&height=0&parts=outputs", 200)
		})
	}
}

func TestTablePeersFiniteDisconnectAndContinue(t *testing.T) {
	a, _, blocks, _ := tablePeerFixture(t)
	svc, h := tablePeerRoutes(a)
	row := createSegment(t, h, 1, 3, []string{"header", "transactions", "outputs", "value_sats"})
	svc.space = func(string) (uint64, error) { return 0, nil }
	stopped := segmentCall(t, h, tableAllowPeers(row.step("advance")), 200)
	if stopped.BlockedReason != "space" || stopped.Revision != row.Revision || svc.peerBodies != nil {
		t.Fatal("peer fetch allowed with no space", stopped)
	}
	svc.space = nil
	installTableBody(t, a, blocks[1])
	for _, session := range a.network.listSessions() {
		session.close("test disconnect")
	}
	paused := segmentCall(t, h, tableAllowPeers(row.step("advance")), 200)
	if paused.State != "blocked" || paused.BlockedReason != "peer" || paused.VerifiedThrough != 1 || paused.Next != 2 || paused.Segments != 1 || paused.Revision == row.Revision {
		t.Fatal("wrong peer pause", paused)
	}
	// Start a fresh service with no in-memory state, then reconnect a
	// peer which can only answer the two missing heights.
	_, h = tablePeerRoutes(a)
	checked := segmentCall(t, h, resumeBatch(paused, 32), 200)
	if checked.State != "active" || checked.VerifiedThrough != 1 || checked.Revision != paused.Revision {
		t.Fatal(checked)
	}
	local, remote := net.Pipe()
	defer remote.Close()
	if err := remote.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
		t.Fatal(err)
	}
	session := sessionRepairManaged(t, a, local, "127.0.0.1:60577")
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	denied := segmentCall(t, h, checked.step("advance"), 200)
	if denied.State != "blocked" || denied.BlockedReason != "missing" || denied.Revision != checked.Revision {
		t.Fatal("peer consent persisted", denied)
	}
	done := tablePeerReplies(remote, blocks[2], blocks[3])
	final := segmentCall(t, h, tableAllowPeers(denied.step("advance")), 200)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if final.State != "ready" || final.BlockedReason != "" || final.Segments != 2 || final.Checked != 2 || final.VerifiedThrough != 3 {
		t.Fatal("did not resume", final)
	}
	if a.bSourceStatus()["download_requests"] != uint64(2) {
		t.Fatal("earlier block was fetched again")
	}
	tablePeerNoRaw(t, a, 2)
	tablePeerNoRaw(t, a, 3)
}

// Opt-in. Point GATEWAY_TABLE_TEST_HEADERS at a continuous raw 80-byte
// header snapshot from Genesis. Use -benchtime=1x for one complete pass.
// Only the benchmark's temporary profile receives writes.
func BenchmarkTableSegmentsFullHeaderRecovery(b *testing.B) {
	path := os.Getenv("GATEWAY_TABLE_TEST_HEADERS")
	if path == "" {
		b.Skip("provide GATEWAY_TABLE_TEST_HEADERS for a full header restart")
	}
	headers, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	n := len(headers) / 80
	if n < 900000 || len(headers)%80 != 0 || !tableSegmentRange(0, int64(n-1)) {
		b.Fatal("expected a full chain of complete headers")
	}
	a, _, _ := tableHashFixture(b)
	if err = os.WriteFile(a.headersPath, headers, 0600); err != nil {
		b.Fatal(err)
	}
	newHandler := func() http.Handler {
		s, h := tablePeerRoutes(&app{dataDir: a.dataDir, headersPath: a.headersPath})
		// Run through the same bounded transition as a large body index.
		s.verifyBudget = 16 << 20
		return h
	}
	h := newHandler()
	src := createSegment(b, h, 0, n-1, []string{"header"})
	resume := func() int {
		calls := 0
		for src.State == "resume" {
			prev := src
			// Cross directory page boundaries on purpose.
			src = segmentCall(b, h, resumeBatch(src, 31), 200)
			if src.Revision != prev.Revision || src.Checked <= prev.Checked || src.Checked > prev.Checked+31 ||
				src.VerifiedThrough <= prev.VerifiedThrough || src.Through != prev.Through {
				b.Fatal("recheck did not advance at the original revision", src)
			}
			calls++
		}
		if src.Checked != src.Segments || src.VerifiedThrough != src.Through {
			b.Fatal("unverified prefix", src)
		}
		return calls
	}
	start := time.Now()
	for src.State == "active" {
		prev := src
		src = segmentCall(b, h, src.step("advance"), 200)
		if src.Segments != prev.Segments+1 || src.Through != min(prev.Through+bitcoinFieldMaxBlocks, int64(n-1)) {
			b.Fatal("bad frontier", src)
		}
		if src.Segments == 513 {
			h = newHandler()
			src = segmentCall(b, h, "?id="+src.ID, 200)
			if src.State != "resume" {
				b.Fatal(src)
			}
			calls := resume()
			if src.State != "active" {
				b.Fatal(src)
			}
			b.Logf("Interrupted at block %d and rechecked %d saved chunks in %d calls.", src.Through, src.Segments, calls)
		}
	}
	if src.State != "resume" || src.Through != int64(n-1) {
		b.Fatal(src)
	}
	revision := src.Revision
	calls := resume()
	if src.State != "ready" {
		b.Fatal(src)
	}
	b.Logf("%d headers, %d chunks, %d bytes, %d final rechecks, built in %s", n, src.Segments, src.Bytes, calls, time.Since(start))
	b.ResetTimer()
	total := 0
	for range b.N {
		h = newHandler()
		src = segmentCall(b, h, "?id="+src.ID, 200)
		if src.State != "resume" || src.Checked != 0 || src.Revision != revision {
			b.Fatal(src)
		}
		total += resume()
		if src.State != "ready" || src.VerifiedThrough != int64(n-1) || src.Revision != revision {
			b.Fatal(src)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(total)/float64(b.N), "calls/restart")
	b.ReportMetric(float64(n), "headers/restart")
}
