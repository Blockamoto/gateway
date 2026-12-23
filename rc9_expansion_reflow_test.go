package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRC9ExpansionBatchesOnlyPublishedRows(t *testing.T) {
	a, _, blocks, _ := tablePeerFixture(t)
	ctx := context.Background()
	pin := windowPin(t, a)
	path := rawSegmentPath(a.dataDir, 0)
	positions := make(map[int64]int64)
	var orphans [][2]int64
	for _, h := range []int64{2, 1, 4, 3, 5} {
		v, err := parseBlockAtTarget(columnTarget(h, blocks[h][:80]), blocks[h], "test", false)
		if err != nil {
			t.Fatal(err)
		}
		if h == 1 || h == 3 {
			// Stop after syncing the record but before publishing any lookup.
			// An older writer could then append a second copy before publication.
			st, e := os.Stat(path)
			if e != nil {
				t.Fatal(e)
			}
			orphans = append(orphans, [2]int64{st.Size(), st.Size() + rawSegmentFrameBytes + int64(len(blocks[h]))})
			attempt, cancel := context.WithCancel(ctx)
			calls := 0
			_, err = retainVerifiedRawBlock(attempt, a.dataDir, v, func() error {
				calls++
				if calls == 2 {
					cancel()
				}
				return attempt.Err()
			})
			cancel()
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation before publication, got %v", err)
			}
			// Reproduce that historical layout explicitly. A normal retry now
			// recovers the pending frame and would leave no orphan to test.
			if _, e = appendRawSegment(ctx, a.dataDir, v, rawSegmentBytes); e != nil {
				t.Fatal(e)
			}
			rawRetryReset(t)
		}
		rec, err := retainVerifiedRawBlock(ctx, a.dataDir, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		positions[h] = rec.RawBody.Segment.Offset
		if (h == 1 || h == 3) && positions[h] != orphans[len(orphans)-1][1] {
			t.Fatal("expected the second copy to be published on restart")
		}
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mask := columnMask("transactions.input_count") | columnMask("transactions.output_count")
	step := context.WithValue(ctx, fieldWorkKey{}, fieldWorkBoundary{pin: pin, layoutThrough: 4})
	if err := pin.reflowBlocks(step, 1, 1, mask, false); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || len(after) != len(before) {
		t.Fatal("file size changed", err)
	}
	for _, span := range orphans {
		if !bytes.Equal(before[span[0]:span[1]], after[span[0]:span[1]]) {
			t.Fatal("rewrote an unpublished record")
		}
	}
	for h, offset := range positions {
		want := mask
		if h == 5 {
			want = 0
		}
		if got, ok := rawFrameMask(after[offset:]); !ok || got != want {
			t.Fatalf("height %d mask %x, want %x", h, got, want)
		}
		rawWindowReceipt(t, a, h, blocks[h])
	}
	if ids, e := pin.listHeads(); e != nil || len(ids) != 0 {
		t.Fatalf("layout hints published field coverage %v %v", ids, e)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = pin.reflowBlocks(step, 2, 4, mask, false); err != nil {
		t.Fatal(err)
	}
	if later, e := os.Stat(path); e != nil || !os.SameFile(st, later) || !st.ModTime().Equal(later.ModTime()) {
		t.Fatal("later scheduler slice rewrote the same file", e)
	}
	if _, err := os.Stat(rawSegmentPath(a.dataDir, 1)); !os.IsNotExist(err) {
		t.Fatal("idle expansion rolled the writer without a new block")
	}
	if err = pin.reflowBlocks(ctx, 1, 4, mask, true); err != nil {
		t.Fatal(err)
	}
	if restored, e := os.ReadFile(path); e != nil || !bytes.Equal(before, restored) {
		t.Fatal("collapse did not restore exact file including orphans", e)
	}
}

func TestRC9ExpansionReservationReleasesOnFailure(t *testing.T) {
	for _, mode := range []string{"cancel", "low space", "unexpected growth", "torn frame", "changed payload"} {
		t.Run(mode, func(t *testing.T) {
			a, _, blocks, _ := tablePeerFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			pin := windowPin(t, a)
			path := rawSegmentPath(a.dataDir, 0)
			v, err := parseBlockAtTarget(columnTarget(1, blocks[1][:80]), blocks[1], "test", false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = retainVerifiedRawBlock(ctx, a.dataDir, v, nil); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			addTail := func() {
				before = append(before, 42)
				if e := os.WriteFile(path, before, 0600); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "torn frame" {
				addTail()
			}
			if mode == "changed payload" {
				// Alter locktime while leaving record framing and the header intact.
				before[len(before)-1] ^= 1
				if e := os.WriteFile(path, before, 0600); e != nil {
					t.Fatal(e)
				}
			}
			pin.space = func(dir string) (uint64, error) {
				switch mode {
				case "cancel":
					cancel()
				case "low space":
					return 0, nil
				case "unexpected growth":
					addTail()
				}
				return 1 << 30, nil
			}
			if err = pin.reflowBlocks(ctx, 1, 1, columnMask("transactions.input_count"), false); err == nil {
				t.Fatal("expected expansion to stop")
			}
			if disk, e := os.ReadFile(path); e != nil || !bytes.Equal(before, disk) {
				t.Fatal("failed expansion changed the archive", e)
			}
			if tmp, e := filepath.Glob(filepath.Join(rawSegmentDir(a.dataDir), ".expand-*")); e != nil || len(tmp) != 0 {
				t.Fatal("stranded staged replacement", tmp, e)
			}
			release, err := reserveRawReflow(path)
			if err != nil {
				t.Fatal("left a permanent writer reservation", err)
			}
			release()
		})
	}
}
