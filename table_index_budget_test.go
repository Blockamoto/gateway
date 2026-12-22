package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRC9IndexBudget(t *testing.T) {
	a, _, blocks, _ := tablePeerFixture(t)
	ctx := context.Background()
	a.settings.IndexLimitMB = 1
	pin := windowPin(t, a)
	dir := filepath.Join(pin.path, pin.namespace, tableFieldDirectory)
	path := filepath.Join(dir, "budget.bin")
	committed := func() {
		t.Helper()
		got := &a.indexSpace
		actual, err := managedBytes(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := managedBytes(ctx, rawSegmentDir(a.dataDir))
		if err != nil {
			t.Fatal(err)
		}
		if got.reserved != 0 || got.active != 0 || got.used != actual+raw {
			t.Fatal("bytes", actual, raw, got.used, got.reserved)
		}
	}
	buf := make([]byte, 512<<10)
	if e := pin.save(ctx, path, buf); e != nil {
		t.Fatal(e)
	}
	committed()
	if e := pin.save(ctx, path, append(buf, 0)); !tableStorageFull(e) {
		t.Fatal("replacement ignored temporary peak", e)
	}
	if existingSize(path) != int64(len(buf)) {
		t.Fatal("original changed")
	}
	req, err := a.reserveIndex(ctx, pin.path, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e := pin.save(ctx, path, buf); !errors.Is(e, errTableStoreFull) {
		t.Fatal("concurrent reserve", e)
	}
	req.finish(0)
	if e := pin.save(ctx, path, buf[:100]); e != nil {
		t.Fatal(e)
	}
	committed()
	if e := pin.releaseChecked(ctx, path, recipeStoreHash(buf[:100]), 1024); e != nil {
		t.Fatal(e)
	}
	committed()
	for _, i := range []int{1, 3, 2, 2} {
		v, e := parseBlockAtTarget(columnTarget(int64(i), blocks[i][:80]), blocks[i], "public", false)
		if e != nil {
			t.Fatal(e)
		}
		if _, err = retainVerifiedRawBlock(ctx, a.dataDir, v, nil, a); err != nil {
			t.Fatal(err)
		}
		committed()
	}
	if err = os.WriteFile(filepath.Join(dir, "outside-changes.bin"), make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	a.refreshIndexUsage()
	if e := pin.save(ctx, path, buf[:16]); !tableStorageFull(e) {
		t.Fatal("new overrun", e)
	}
	a.settings.IndexLimitMB = 0
	if e := pin.save(ctx, path, buf[:16]); e != nil {
		t.Fatal(e)
	}
	committed()
}
func TestRC9PendingConsumers(t *testing.T) {
	b := indexBudget{}
	v := &fieldRunView{State: "indexing", Tracks: []fieldRunProgress{
		{fieldRunTrack: fieldRunTrack{ID: "outputs.value_sats", Fields: []string{"header", "outputs.value_sats", "expanded"}, From: 2, To: 400}, Through: 3},
		{fieldRunTrack: fieldRunTrack{ID: "outputs.script_pubkey", Fields: []string{"header", "outputs.script_pubkey", "expanded"}, From: 4, To: 200}, Through: 2},
	}}
	b.recordLead(3, 5<<20)
	b.recordLead(4, 1<<20)
	lead, reserve, track, expanded := b.waitingFields(v, 5)
	if lead != 1<<20 || reserve < rawSegmentBytes || !track || !expanded {
		t.Fatal(lead, reserve, track, expanded)
	}
	v.Tracks[0].Through = 4
	if n, _, _, _ := b.waitingFields(v, 5); n == 0 {
		t.Fatal("released unfinished block")
	}
	v.Tracks[1].Through = 4
	if n, _, track, _ := b.waitingFields(v, 401); n != 0 || track {
		t.Fatal(n, track)
	}
}

func TestRC9RollingProtectsLag(t *testing.T) {
	owner := indexDigest("rolling")
	f := fieldRunner{view: fieldRunView{Tracks: []fieldRunProgress{
		{fieldRunTrack: fieldRunTrack{ID: "source.block", Owner: owner, Keep: 3}, Through: 30},
		{fieldRunTrack: fieldRunTrack{ID: "outputs.value_sats", Owner: owner, Keep: 3}},
		{fieldRunTrack: fieldRunTrack{ID: "transactions.offset", From: 15, To: 30}, Through: 26, State: "indexing"},
	}}}
	c := fieldCandidate{source: &tableSegmentStatus{From: 28, Through: 30, Keep: 3, Owner: owner}, need: 3}
	if got := f.needsRollingSource(c); got != "transactions.offset" {
		t.Fatal(got)
	}
	f.view.Tracks[2].Through = 28
	if got := f.needsRollingSource(c); got != "" {
		t.Fatal(got)
	}
}
