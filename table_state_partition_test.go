package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"./internal/leveldb"
	"./internal/leveldb/opt"
	"./internal/leveldb/util"
)

func checkScopedSize(t *testing.T, p tableStorePin) string {
	t.Helper()
	var revision string
	if err := p.readCoins(t.Context(), func(d *tableStateDB, h stateHead) error {
		if d == nil || h.Revision == "" {
			t.Fatal("expected saved results")
		}
		revision = h.Revision
		var size int64
		it := d.db.NewIterator(nil, nil)
		defer it.Release()
		for it.Next() {
			size += int64(len(d.db.prefix) + len(it.Key()) + len(it.Value()))
		}
		if it.Error() != nil || size != h.logicalBytes || size == 0 {
			t.Fatal("wrong owner size", it.Error(), size, h.logicalBytes)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestRC12SharedStateClear(t *testing.T) {
	ctx := t.Context()
	a, _, raw := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, raw, -1)
	main := buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	def := publicRecipe(t, "history")
	full := streamSave(t, h, def)
	def.Answers = optionAnswers{"prune_spent": true}
	pruned := streamSave(t, h, def)
	bind := func(c streamCard) tableStorePin {
		p := windowPin(t, a)
		if e := p.bindProgram(c.ID, c.Revision); e != nil {
			t.Fatal(e)
		}
		return p
	}
	left, right := bind(full), bind(pruned)
	for _, c := range []streamCard{full, pruned} {
		recipePlay(t, a, h, c, 170, false)
	}
	v := recipeStatus(t, h, pruned)
	after := recipeResize(t, h, pruned, v.UndoReview, 6, 164, 200)
	if after.Depth != 6 || recipeStatus(t, h, full).Depth != 170 || currentReply(t, h, "").Depth != 170 {
		t.Fatal("crossed ownership")
	}
	if !reflect.DeepEqual(readKeyedRows(t, h, full), readKeyedRows(t, h, pruned)) {
		t.Fatal("live values differ")
	}
	if statePath(main) != statePath(left) || statePath(left) != statePath(right) {
		t.Fatal("separate state stores")
	}
	b, e := main.transactionBook()
	if e != nil || len(b.States) != 3 {
		t.Fatal("catalogue", e, b.States)
	}
	original := checkScopedSize(t, main)
	checkScopedSize(t, left)
	second := checkScopedSize(t, right)
	// Open one engine and count all three independent heads in its raw keyspace.
	db, e := openTableState(ctx, main, false)
	if e != nil {
		t.Fatal(e)
	}
	heads := map[string]bool{}
	for _, p := range []tableStorePin{main, left, right} {
		pre, e := p.statePrefix(ctx, false)
		if e != nil || len(pre) == 0 || heads[string(pre)] {
			t.Fatal(e, pre)
		}
		if _, e = db.db.raw.Get(append(pre, stateHeadKey...), nil); e != nil {
			t.Fatal(e)
		}
		heads[string(pre)] = true
	}
	if e = db.close(); e != nil {
		t.Fatal(e)
	}
	if files, _ := filepath.Glob(filepath.Join(main.programRoot(), copyDirectory, "*", "CURRENT")); len(files) > 0 {
		t.Fatal("loose results", files)
	}
	svc := a.recipeRun.service
	review := retentionRequest{Action: "review", Tracks: []string{full.ID}, Recipe: full.Revision}
	plan, e := svc.retention(ctx, review)
	if e != nil || len(plan.Ranges) != 1 || plan.Bytes != recipeStatus(t, h, full).Bytes || plan.Bytes == 0 {
		t.Fatal("bad review", e, plan)
	}
	q := review
	q.Action = "remove"
	q.Previous = plan.Revision
	other := q
	other.Recipe = pruned.Revision
	if _, err := svc.retention(ctx, other); err == nil {
		t.Fatal("accepted cross-revision clear")
	}
	if r, e := svc.retention(ctx, q); e != nil || !r.Removed {
		t.Fatal(e, r)
	}
	streamReopen(t, a)
	if recipeStatus(t, h, full).State != "empty" || checkScopedSize(t, main) != original || checkScopedSize(t, right) != second {
		t.Fatal("sibling changed after clear")
	}
	recipePlay(t, a, h, full, 170, false)
	if _, e = svc.retention(ctx, q); e == nil {
		t.Fatal("stale clear reached a new generation")
	}
	// Simulate an interrupted sweep. Only the fenced recipe needs review.
	d, e := openTableState(ctx, left, true)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := d.db.receipt()
	if e != nil {
		t.Fatal(e)
	}
	receipt.Clearing = true
	bat := new(leveldb.Batch)
	if e = d.db.record(bat, receipt); e != nil {
		t.Fatal(e)
	}
	if e = d.db.raw.Write(bat, &opt.WriteOptions{Sync: true}); e != nil {
		t.Fatal(e)
	}
	d.close()
	if _, e = left.reviewStateFiles(ctx); e != nil {
		t.Fatal(e)
	}
	if e := left.readCoins(ctx, func(*tableStateDB, stateHead) error { return nil }); e == nil {
		t.Fatal("interrupted clear exposed as current")
	}
	plan, e = svc.retention(ctx, review)
	if e != nil || len(plan.Ranges) != 1 {
		t.Fatal(e, plan)
	}
	q.Previous = plan.Revision
	if r, e := svc.retention(ctx, q); e != nil || !r.Removed {
		t.Fatal(e, r)
	}
	if _, e = os.Stat(statePath(main)); e != nil {
		t.Fatal(e)
	}
	if checkScopedSize(t, main) != original || checkScopedSize(t, right) != second {
		t.Fatal("retry crossed owner")
	}
}

func TestRC12PartitionCursors(t *testing.T) {
	db := stateMemory(t)
	for i := byte(0); i < 5; i++ {
		s := &statePartition{raw: db, prefix: []byte{i}}
		for _, k := range [][]byte{{0}, {2}, {0xff}, {0xff, 0xff}} {
			if e := s.Put(k, []byte{i}, nil); e != nil {
				t.Fatal(e)
			}
		}
	}
	s := &statePartition{raw: db, prefix: []byte{2}}
	it := s.NewIterator(&util.Range{Start: []byte{2}}, nil)
	defer it.Release()
	if !it.Last() || it.Value()[0] != 2 || !bytes.Equal(it.Key(), []byte{0xff, 0xff}) || it.Next() {
		t.Fatal("escaped upper limit")
	}
	if !it.Seek([]byte{0}) || it.Value()[0] != 2 || !bytes.Equal(it.Key(), []byte{2}) || it.Prev() {
		t.Fatal("escaped lower limit")
	}
	if !it.Seek([]byte{0xff}) || it.Value()[0] != 2 || !bytes.Equal(it.Key(), []byte{0xff}) {
		t.Fatal("bad cursor")
	}
	if _, e := s.receipt(); !errors.Is(e, errStateData) {
		t.Fatal("stray rows without a receipt were trusted")
	}
}
