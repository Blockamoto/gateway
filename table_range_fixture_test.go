package main

import (
	"os"
	"testing"
)

// Resolve the physical payload, not a loose RC11 filename. A mutation of
// an earlier chunk must leave later bytes, directory and timestamps intact.
type fixtureSection struct {
	path         string
	offset, size int
}

func fixtureBlob(t *testing.T, p tableStorePin, key string) fixtureSection {
	t.Helper()
	if file := p.segmentBlobPath(key); existingSize(file) > 0 {
		return fixtureSection{file, 0, int(existingSize(file))}
	}
	b, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	for _, part := range b.Ranges {
		d, e := p.volumeDirectory(part)
		if e != nil {
			t.Fatal(e)
		}
		if slot, ok := d.entries[key]; ok {
			path := p.rangePath(part)
			if _, e = os.Stat(path); e != nil {
				t.Fatal(e)
			}
			return fixtureSection{path, int(slot.offset) + txFrameBytes, int(slot.size)}
		}
	}
	t.Fatalf("fixture content %s was not published", key)
	return fixtureSection{}
}

func (f fixtureSection) change(t *testing.T, at int) {
	t.Helper()
	if at < 0 || at >= f.size {
		t.Fatal("outside saved section", at, f.size)
	}
	rewriteSegmentSameTime(t, f.path, f.offset+at)
}
