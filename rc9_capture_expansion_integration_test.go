package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Start Blocks and both count extractions on a partly retained range.
// The final block arrives through the offline test peer while the job is
// active. Publish the columns without changing raw wire order.
func TestRC10CaptureDuringCountExtraction(t *testing.T) {
	a, peer, bodies := readyFixture(t, 170)
	m := fieldTest(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	wait := func(done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatalf("capture %+v, fields %+v", a.rawRange.snapshot(), a.fieldRun.snapshot())
		}
	}
	first := sharedReplies(peer, bodies[168:170]...)
	rawRangePost(t, a, "run", rawRunRequest(t, a, 168, 169), 200)
	wait(a.rawRange.done)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if r := a.rawRange.snapshot(); r.State != "complete" || r.Through != 169 {
		t.Fatalf("initial capture %+v", r)
	}
	raw := rawRunRequest(t, a, 168, 170)
	var tracks []fieldRunTrack
	for _, name := range []string{"transactions.input_count", "transactions.output_count"} {
		tr := fieldSelect(t, a, name, 168, 170, false)

		tr.AllowPeers = true
		tracks = append(tracks, tr)
	}
	fieldPost(t, m, fieldRunRequest{Action: "start", Raw: &raw, Tracks: tracks}, 200)

	if err := <-tablePeerReplies(peer, bodies[170]); err != nil {
		t.Fatal(err)
	}
	wait(a.rawRange.done)
	wait(a.fieldRun.done)
	if r := a.rawRange.snapshot(); r.State != "complete" || r.Through != 170 {
		t.Fatalf("capture %+v", r)
	}
	v := a.fieldRun.snapshot()
	if v.State != "complete" || len(v.Tracks) != 2 {
		t.Fatalf("count extraction %+v", v)
	}
	for _, tr := range v.Tracks {
		if tr.State != "complete" || tr.Through != 170 {
			t.Fatalf("incomplete count track %+v", tr)
		}
	}

	// Reopen the shared receipts independently of the running jobs. The
	// second transaction in block 170 spends one input into two outputs.
	pin := windowPin(t, a)
	pin.live = false
	ids, err := pin.listHeads()
	if err != nil || len(ids) != 1 {
		t.Fatalf("shared sources %s: %v", ids, err)
	}
	head, err := pin.readHead(ids[0])
	if err != nil || head.Plan.From != 168 || head.Through != 170 || head.Plan.Fields.has("expanded") {
		t.Fatalf("saved range %+v: %v", head, err)
	}
	var counts [][2]uint32
	for i := 0; i < head.segments(); i++ {
		chunk, ref, err := head.openChunk(ctx, pin, i)
		if err != nil || ref.Bytes == 0 {
			t.Fatalf("receipt %d: %+v, %v", i, ref, err)
		}
		for _, tx := range chunk.transactions {
			counts = append(counts, [2]uint32{tx.InputCount, tx.OutputCount})
		}
	}
	if !slices.Equal(counts, [][2]uint32{{1, 1}, {1, 1}, {1, 1}, {1, 2}}) {
		t.Fatalf("saved counts %v", counts)
	}

	var expected int64
	for h := int64(168); h <= 170; h++ {
		rawWindowReceipt(t, a, h, bodies[h])
		expected += int64(rawSegmentFrameBytes + len(bodies[h]))
		r, err := rawBodyCatalogReceipt(ctx, a.dataDir, columnTarget(h, bodies[h][:80]))
		if err != nil || r == nil {
			t.Fatalf("block %d receipt: %v", h, err)
		}
		data, err := os.ReadFile(rawSegmentPath(a.dataDir, r.Segment.File))
		if err != nil {
			t.Fatal(err)
		}
		if mask, ok := rawFrameMask(data[r.Segment.Offset:]); !ok || mask != 0 {
			t.Fatalf("block %d has unexpected expansion mask %x", h, mask)
		}
	}
	files, err := filepath.Glob(filepath.Join(rawSegmentDir(a.dataDir), "blk*.dat"))
	if err != nil {
		t.Fatal(err)
	}
	var actual int64
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		actual += info.Size()
	}
	if actual != expected {
		t.Fatalf("saved %d bytes, want exactly %d for three records", actual, expected)
	}
}
