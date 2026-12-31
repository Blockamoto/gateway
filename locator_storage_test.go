package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func locatorBatchForTest(t *testing.T, bodies [][]byte, id string, from, to int64) *locatorBatch {
	t.Helper()
	batch := &locatorBatch{ID: id, From: from}
	for h := from; h <= to; h++ {
		x, err := parseBlockAtTarget(columnTarget(h, bodies[h][:80]), bodies[h], "locator test", false)
		if err != nil {
			t.Fatal(err)
		}
		if err = appendLocatorBlock(&x, batch); err != nil {
			t.Fatal(err)
		}
	}
	return batch
}

func TestLocatorCompactAndRecover(t *testing.T) {
	ctx := context.Background()
	a, _, bodies := readyFixture(t, 170)
	p := windowPin(t, a)
	p.live = false
	id := locatorTransactions
	track := fieldRunTrack{ID: id, From: 0, To: 170}
	for first := int64(0); first < 171; {
		last := first
		if first >= 8 {
			last = min(170, first+25)
		}
		h, e := readLocatorHead(p, id)
		if e != nil {
			t.Fatal(e)
		}
		batch := locatorBatchForTest(t, bodies, id, first, last)
		if e = h.append(ctx, p, track, batch); e != nil {
			t.Fatal(first, e)
		}
		first = last + 1
		if first == 8 {
			h, e = readLocatorHead(p, id)
			if e != nil || len(h.Pieces) != 1 || h.Pieces[0].count() != 8 {
				t.Fatal("missing merge", h, e)
			}
		}
	}
	h, e := readLocatorHead(p, id)
	if e != nil || len(h.Pieces) != 1 || h.Pieces[0].count() != 171 {
		t.Fatal("second merge", h, e)
	}
	var key string
	for n := int64(0); n <= 170; n++ {
		t0 := columnTarget(n, bodies[n][:80])
		loc, err := h.position(ctx, p, t0)
		if err != nil || loc.matches(t0, bodies[n]) != nil {
			t.Fatal(n, err)
		}
		if n == 170 {
			b, err := parseBlockAtTarget(t0, bodies[n], "qa", false)
			if err != nil {
				t.Fatal(err)
			}
			key = b.Transactions[1].TxID
		}
	}
	matches, _, err := a.locatorSearch(ctx, id, key, nil)
	if err != nil || len(matches) != 1 || matches[0].Height != 170 || matches[0].Tx != 1 {
		t.Fatal(err, matches)
	}
	path, off, size := testLocatorSpan(t, p, id, h.Pieces[0])
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A flipped leaf affects only reads that depend on that leaf.
	damaged := bytes.Clone(raw)
	damaged[off+size-int64(h.Pieces[0].directorySize(id))] ^= 1
	if err = os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := h.position(ctx, p, columnTarget(0, bodies[0][:80])); !errors.Is(e, errLocatorDamage) {
		t.Fatal(e)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	w, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.startVolume(ctx, txRangeStride, 2*txRangeStride-1, false)
	if err != nil {
		w.close()
		t.Fatal(err)
	}
	abandonedPart := out.f.Name()
	w.close()
	retry, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	retry.close()
	if _, err := os.Stat(abandonedPart); !os.IsNotExist(err) {
		t.Fatal("abandoned range not reclaimed", err)
	}
	if check, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, check) {
		t.Fatal("recovery altered live range", err)
	}
	requirePackedLocator(t, p, h)
}

func TestLocatorLegacyPending(t *testing.T) {
	a, _, blocks := readyFixture(t, 1)
	p := windowPin(t, a)
	if err := os.MkdirAll(filepath.Join(p.programRoot(), locatorDirectory, "spenders"), 0700); err != nil {
		t.Fatal(err)
	}
	p = windowPin(t, a)
	if !p.legacyTransactions {
		t.Fatal("expected a legacy folder")
	}
	p.live = false
	id := locatorTransactions
	h, err := readLocatorHead(p, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.append(t.Context(), p, fieldRunTrack{ID: id, From: 0, To: 1}, locatorBatchForTest(t, blocks, id, 0, 1)); err != nil {
		t.Fatal(err)
	}
	h, err = readLocatorHead(p, id)
	if err != nil {
		t.Fatal(err)
	}
	path, _, _ := testLocatorSpan(t, p, id, h.Pieces[0])
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	unused := indexDigest("abandoned write")
	abandoned := locatorPath(p, id, unused+".loc")
	if err = os.WriteFile(abandoned, []byte("aborted"), 0600); err != nil {
		t.Fatal(err)
	}
	intent := locatorIntent{ID: id, Names: []string{unused, h.Pieces[0].Name}}
	intent.Digest = indexDigest([]any{id, intent.Names})
	j, _ := json.Marshal(intent)
	if err = os.WriteFile(locatorPath(p, id, "pending.json"), j, 0600); err != nil {
		t.Fatal(err)
	}
	if err = h.cleanup(p); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(abandoned); !os.IsNotExist(err) {
		t.Fatal("temporary piece not recovered")
	}
	if check, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, check) {
		t.Fatal("recovery altered the live data", err)
	}
	files, _ := filepath.Glob(locatorPath(p, id, "*.loc"))
	if len(files) != 1+len(h.Runs) {
		t.Fatal("retired files still present", files)
	}
}

func TestLocatorSlidingTrimPreservesOtherOwners(t *testing.T) {
	ctx := context.Background()
	a, _, bodies := readyFixture(t, 170)
	p := windowPin(t, a)
	p.live = false
	for _, id := range locatorIDs {
		add := func(lo, hi int64, rolling bool) {
			t.Helper()
			h, e := readLocatorHead(p, id)
			if e != nil {
				t.Fatal(e)
			}
			track := fieldRunTrack{ID: id, From: lo, To: hi}
			if rolling {
				track.Owner = indexDigest(id)
				track.Keep = 4
				track.From = max(0, hi-3)
			}
			if e = h.append(ctx, p, track, locatorBatchForTest(t, bodies, id, lo, hi)); e != nil {
				t.Fatal(id, lo, e)
			}
		}
		add(165, 168, true)
		add(165, 166, false)
		add(169, 170, true)
		h, e := readLocatorHead(p, id)
		if e != nil {
			t.Fatal(e)
		}
		permanent, rolling := h.spans(""), h.spans(indexDigest(id))
		if len(permanent) != 1 || permanent[0] != (bitcoinSpan{165, 166}) || len(rolling) != 1 || rolling[0] != (bitcoinSpan{167, 170}) {
			t.Fatal(id, h)
		}
		for n := int64(165); n <= 170; n++ {
			target := columnTarget(n, bodies[n][:80])
			block, err := h.position(ctx, p, target)
			if err != nil || block.matches(target, bodies[n]) != nil {
				t.Fatal(n, err)
			}
		}
	}
}

func TestLocatorLiveRestart(t *testing.T) {
	a, _, b, h := tablePeerFixture(t)
	m := fieldTest(t, a)
	fieldHeaders(t, a, h, 3)
	fieldTestBlocks(t, a, b, 1, 2, 3)
	x := fieldSelect(t, a, locatorInputs, 1, 3, true)
	x.Keep = 3
	x.Owner = indexDigest("rolling inputs")
	y := fieldSelect(t, a, locatorTransactions, 1, 3, true)
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x, y}}, 200)
	live := func(height int64) func(*fieldRunView) bool {
		return func(v *fieldRunView) bool {
			return v.State == "following" && len(v.Tracks) == 2 && v.Tracks[0].Through == height && v.Tracks[1].Through == height
		}
	}
	initial := fieldWait(t, a, live(3))
	fieldRestart(t, a)
	fieldHeaders(t, a, h, 5)
	fieldTestBlocks(t, a, b, 4, 5)
	next := fieldWait(t, a, live(5))
	if next.ID != initial.ID || next.Tracks[0].First != 3 {
		t.Fatal(next)
	}
	items, e := a.locatorInventory(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(items[0].Permanent) != 1 || items[0].Permanent[0] != (bitcoinSpan{1, 5}) || len(items[1].Coverage) != 1 || items[1].Coverage[0] != (bitcoinSpan{3, 5}) {
		t.Fatal(items)
	}
	fieldPost(t, m, fieldRunRequest{Action: "remove", Track: locatorInputs, Previous: next.ID}, 200)
	final := a.fieldRun.snapshot()
	if final.State == "stopped" {
		t.Fatal("unrelated transaction track also stopped")
	}
}

// Use a synthetic ordered index to span directory and page boundaries,
// including repeated keys at both sides of a split. No dummy chain is accepted.
func TestLocatorLargeDirectory(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	n := locatorPageRows*locatorDirectoryFanout + 15
	batch := &locatorBatch{ID: locatorTransactions, From: 0}
	for i := 0; i < 3; i++ {
		group := make([]byte, locatorBlockHeader)
		rows := n / 3
		if i == 2 {
			rows += n % 3
		}
		binary.LittleEndian.PutUint32(group[72:], uint32(rows))
		batch.Blocks = append(batch.Blocks, group)
	}
	for i := 0; i < n; i++ {
		var k locatorKey
		value := i
		if i == n-15 {
			value--
		}
		binary.BigEndian.PutUint32(k[:], uint32(value))
		binary.BigEndian.PutUint32(k[32:], uint32(i%3))
		batch.Keys = append(batch.Keys, k)
	}
	raw := batch.part(fieldRunTrack{ID: batch.ID})
	item := locatorPiece{Search: true, Rows: raw.Rows, From: raw.From, To: raw.To}
	item.Name = indexDigest("QA large lookup")
	ctx := context.Background()
	if err := publishTestPiece(ctx, &item, p, batch.ID, []*locatorPart{raw}); err != nil {
		t.Fatal(err)
	}
	reader, err := item.open(p, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	if len(reader.dir) >= item.leafBytes(batch.ID) {
		t.Fatal("read entire directory")
	}
	for i, want := range map[int]int{0: 1, 1: 1, n / 2: 1, n - 16: 2, n - 15: 0, n - 14: 1, n - 1: 1, n: 0} {
		key := make([]byte, 32)
		binary.BigEndian.PutUint32(key, uint32(i))
		found := 0
		err = reader.eachMatch(ctx, key, func(row []byte) error {
			if !bytes.Equal(row[:32], key) {
				return fmt.Errorf("key mismatch")
			}
			found++
			return nil
		})
		if err != nil || found != want {
			t.Fatalf("key %d expected %d, got %d: %v", i, want, found, err)
		}
	}
}
