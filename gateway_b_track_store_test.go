package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

func bStoreTestOpen(t *testing.T, root string) *bTrackStore {
	t.Helper()
	s, err := openBTrackStore(root, "text-outputs", recipeStoreHash([]byte("blocks\ntransactions\noutputs")))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bStoreTestGuard(publish func() error) error { return publish() }

func bStoreTestPublish(t *testing.T, s *bTrackStore, h int64, hash, value string) string {
	t.Helper()
	id, err := s.Publish(context.Background(), h, hash, json.RawMessage(value), bStoreTestGuard)
	if err != nil || id != recipeStoreHash([]byte(value)) {
		t.Fatal(h, id, err)
	}
	return id
}

func bStoreTestRead(t *testing.T, s *bTrackStore, h int64, hash, value string) {
	t.Helper()
	data, id, found, err := s.Read(context.Background(), h, hash)
	if err != nil || !found || string(data) != value || id != recipeStoreHash(data) {
		t.Fatal(h, id, found, err)
	}
}

func TestBTrackStoreFixedGroupsCoverageForkAndReopen(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s := bStoreTestOpen(t, root)
	hash := func(h int64) string { return indexDigest(h) }
	for _, h := range []int64{32, 31, 0, 2, 63, 300001} {
		bStoreTestPublish(t, s, h, hash(h), "[]")
	}
	s = bStoreTestOpen(t, root)
	files, err := os.ReadDir(s.dir)
	if err != nil || len(files) != 6 {
		t.Fatalf("three nonempty aligned groups must produce six files: %v %v", files, err)
	}
	got, err := s.Coverage(ctx, 1, 300010, 3)
	want := []recipeCoverageAnchor{{2, hash(2)}, {31, hash(31)}, {32, hash(32)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	got, err = s.Coverage(ctx, 31, 63, 50)
	want = []recipeCoverageAnchor{{31, hash(31)}, {32, hash(32)}, {63, hash(63)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	for _, h := range []int64{0, 2, 31, 32, 63, 300001} {
		bStoreTestRead(t, s, h, hash(h), "[]")
	}
	if _, _, found, err := s.Read(ctx, 1, hash(1)); err != nil || found {
		t.Fatal(found, err)
	}
	other, err := openBTrackStore(root, "text-outputs", indexDigest("different generation"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := other.Read(ctx, 31, hash(31)); err != nil || found {
		t.Fatal("generation leaked", found, err)
	}
	before, err := os.ReadFile(s.groupPath(0, ".pack"))
	if err != nil {
		t.Fatal(err)
	}
	bStoreTestPublish(t, s, 31, hash(31), "[]")
	if _, err = s.Publish(ctx, 31, hash(31), json.RawMessage("[2]"), bStoreTestGuard); err == nil {
		t.Fatal("overwrote same producer/anchor")
	}
	after, err := os.ReadFile(s.groupPath(0, ".pack"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("retry appended bytes", err)
	}
	stale := errors.New("header changed")
	if _, err = s.Publish(ctx, 31, hash(90), json.RawMessage("[2]"), func(func() error) error { return stale }); !errors.Is(err, stale) {
		t.Fatal(err)
	}
	bStoreTestRead(t, s, 31, hash(31), "[]")
	bStoreTestPublish(t, s, 31, hash(90), "[2]")
	if _, _, found, err := s.Read(ctx, 31, hash(31)); err != nil || found {
		t.Fatal("old fork", found, err)
	}
	bStoreTestRead(t, s, 31, hash(90), "[2]")
	bStoreTestRead(t, s, 2, hash(2), "[]")
}

func TestBTrackStoreRepairOnlyCommittedExtent(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s := bStoreTestOpen(t, root)
	hash := indexDigest("selected")
	left := "[11]"
	right := "[22]"
	id := bStoreTestPublish(t, s, 0, hash, left)
	rightID := bStoreTestPublish(t, s, 1, hash, right)
	path := s.groupPath(0, ".pack")
	f, err := os.OpenFile(path, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("9"), 1); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	data, got, found, err := s.Read(ctx, 0, hash)
	if err == nil || !found || got != id || data != nil {
		t.Fatal("damaged slot", got, found, err)
	}
	bStoreTestRead(t, s, 1, hash, right)
	if _, err = s.Publish(ctx, 0, hash, json.RawMessage(left), bStoreTestGuard); err == nil {
		t.Fatal("ordinary retry repaired corrupt data")
	}
	for _, attempt := range []struct{ hash, unit, value string }{{hash, id, "[12]"}, {hash, rightID, right}, {indexDigest("fork"), id, left}} {
		if err = s.Repair(ctx, 0, attempt.hash, attempt.unit, json.RawMessage(attempt.value), bStoreTestGuard); err == nil {
			t.Fatal("accepted different repair identity")
		}
	}
	if err = s.Repair(ctx, 0, hash, id, json.RawMessage(left), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile(path)
	if err != nil || string(whole) != left+right {
		t.Fatal(string(whole), err)
	}
	// Losing a whole group file leaves authenticated slot metadata. Either
	// member can be regenerated first; other missing slots stay damaged.
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s = bStoreTestOpen(t, root)
	if err = s.Repair(ctx, 1, hash, rightID, json.RawMessage(right), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	bStoreTestRead(t, s, 1, hash, right)
	if _, _, _, err = s.Read(ctx, 0, hash); err == nil {
		t.Fatal("zero-filled gap claimed as a healthy result")
	}
	if err = s.Repair(ctx, 0, hash, id, json.RawMessage(left), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	bStoreTestRead(t, s, 0, hash, left)
	indexPath := s.groupPath(0, ".index")
	old, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(old, []byte(id), []byte(indexDigest("other")), 1)
	if err = os.WriteFile(indexPath, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = s.Read(ctx, 1, hash); err == nil {
		t.Fatal("damaged index accepted")
	}
	if err = os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Coverage(ctx, 0, 4000, 20); err == nil {
		t.Fatal("pack without index reported as empty coverage")
	}
	if _, err = s.Publish(ctx, 0, hash, json.RawMessage(left), bStoreTestGuard); err == nil {
		t.Fatal("overwrote group with lost index")
	}
}

func TestBTrackStoreIncompleteTailAndConcurrentWriters(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s := bStoreTestOpen(t, root)
	hash := indexDigest("block")
	bStoreTestPublish(t, s, 2, hash, "[2]")
	f, err := os.OpenFile(s.groupPath(0, ".pack"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	s = bStoreTestOpen(t, root)
	if _, _, found, err := s.Read(ctx, 3, hash); err != nil || found {
		t.Fatal("unpublished tail visible", found, err)
	}
	bStoreTestPublish(t, s, 3, hash, "[3]")
	p, err := os.ReadFile(s.groupPath(0, ".pack"))
	if err != nil || string(p) != "[2][3]" {
		t.Fatal("unpublished tail not reclaimed", err)
	}
	// A fresh handle per call competes on the same pack. All ten receipts
	// must survive independent publications and later reopening.
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for h := int64(4); h < 14; h++ {
		wg.Add(1)
		go func(h int64) {
			defer wg.Done()
			other, err := openBTrackStore(root, s.trackID, s.revision)
			if err == nil {
				_, err = other.Publish(ctx, h, indexDigest(h), json.RawMessage("[]"), bStoreTestGuard)
			}
			errs <- err
		}(h)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Coverage(ctx, 0, 31, 32)
	if err != nil || len(got) != 12 {
		t.Fatal(got, err)
	}
	for h := int64(4); h < 14; h++ {
		bStoreTestRead(t, s, h, indexDigest(h), "[]")
	}
}

// Signal once the entry check has observed a live context. Holding the pack
// lock prevents the operation from reading the index before cancellation.
type bStoreEntryContext struct {
	context.Context
	checks  atomic.Int32
	checked chan struct{}
}

func (c *bStoreEntryContext) Err() error {
	err := c.Context.Err()
	if c.checks.Add(-1) == 0 {
		close(c.checked)
	}
	return err
}

func TestBTrackStoreCancelBeforeGroupRead(t *testing.T) {
	for _, op := range []string{"read", "coverage", "repair"} {
		t.Run(op, func(t *testing.T) {
			s := bStoreTestOpen(t, t.TempDir())
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := &bStoreEntryContext{Context: parent, checked: make(chan struct{})}
			ctx.checks.Store(1)
			if op == "coverage" {
				ctx.checks.Store(2) // Window check, then the first group visit.
			}
			lock := s.groupLock(0)
			lock.Lock()
			done := make(chan error, 1)
			go func() {
				var err error
				switch op {
				case "read":
					_, _, _, err = s.Read(ctx, 0, indexDigest(0))
				case "coverage":
					_, err = s.Coverage(ctx, 0, 31, 32)
				case "repair":
					data := json.RawMessage("[]")
					err = s.Repair(ctx, 0, indexDigest(0), recipeStoreHash(data), data, bStoreTestGuard)
				}
				done <- err
			}()
			<-ctx.checked
			cancel()
			lock.Unlock()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("%s reported %v after cancellation", op, err)
			}
		})
	}
}
