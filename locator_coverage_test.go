package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestLocatorCoverageDirectory(t *testing.T) {
	// Exercise the loose-file compatibility reader directly.
	p := tableStorePin{path: t.TempDir(), legacyTransactions: true}
	h := locatorHead{ID: locatorTransactions}
	ctx := t.Context()
	if e := h.checkFiles(ctx, p); e != nil {
		t.Fatal(e)
	}
	if err := os.MkdirAll(locatorPath(p, h.ID, ""), 0700); err != nil {
		t.Fatal(err)
	}
	var last string
	// Exercise both position pieces and search runs across a read boundary.
	for i := range 270 {
		part := locatorPiece{Name: fmt.Sprintf("%064x", i), From: int64(i), To: int64(i), Rows: 1}
		if i%2 == 0 {
			part.Data = 128
			h.Pieces = append(h.Pieces, part)
		} else {
			part.Search = true
			h.Runs = append(h.Runs, part)
		}
		last = locatorPath(p, h.ID, part.Name+".loc")
		if err := os.WriteFile(last, make([]byte, part.bytes(h.ID)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(locatorPath(p, h.ID, "pending.json"), []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.checkFiles(ctx, p); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := h.checkFiles(stopped, p); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	expectDamage := func() {
		t.Helper()
		if err := h.checkFiles(ctx, p); !errors.Is(err, errLocatorDamage) {
			t.Fatalf("invalid inventory accepted: %v", err)
		}
	}
	if err := os.Truncate(last, 1); err != nil {
		t.Fatal(err)
	}
	expectDamage()
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}
	expectDamage()
	if err := os.Mkdir(last, 0700); err != nil {
		t.Fatal(err)
	}
	expectDamage()
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}
	original := locatorPath(p, h.ID, h.Runs[0].Name+".loc")
	if err := os.Symlink(original, last); err == nil {
		expectDamage()
	}
}
