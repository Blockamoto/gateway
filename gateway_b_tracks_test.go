package main

import (
	"context"
	"path/filepath"
	"testing"
)

func BenchmarkBTrackHeads(b *testing.B) {
	a := tableSavedFixture(b, 12)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := a.bTrackHeads(ctx)
		if err != nil || len(entries) != 12 || entries[0].ID != "saved-0" || entries[11].ID != "saved-9" {
			b.Fatal("catalogue contents or order changed", err)
		}
	}
}

func TestBTrackHeadsAuthenticateBothFiles(t *testing.T) {
	a := tableSavedFixture(t, 2)
	ctx := context.Background()
	entries, err := a.bTrackHeads(ctx)
	if err != nil || len(entries) != 2 {
		t.Fatal(err, len(entries))
	}
	first := entries[0]
	dir := bTrackDefinitionDir(a.dataDir, first.ID)
	head := filepath.Join(dir, "head.json")
	write := func(path string, e bTrackEntry) {
		t.Helper()
		if err := atomicWriteJSON(path, e); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(reason string) {
		t.Helper()
		if _, err := a.bTrackHeads(ctx); err == nil {
			t.Error("accepted", reason)
		}
	}
	write(head, entries[1])
	reject("head in another recipe directory")
	damaged := first
	damaged.SemanticHash = indexDigest("changed")
	write(head, damaged)
	reject("changed head with intact revision")
	write(head, first)
	write(filepath.Join(dir, first.Revision+".json"), damaged)
	reject("changed revision with intact head")
}
