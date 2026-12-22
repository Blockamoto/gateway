package main

import (
	"bytes"
	"crypto/sha256"
	"sort"
)

// Each piece ends with two directories: block ends and sorted key pages. For
// large pieces, extra levels let a point read check only the rows it needs.
// Each root entry commits to up to 128 leaf entries. For search pages it also
// stores the lowest and highest key prefix so the directory can be searched
// without loading every transaction or every page boundary into memory.
const locatorDirectoryFanout = 128

func locatorLeaves(entries int) int {
	return (entries + locatorDirectoryFanout - 1) / locatorDirectoryFanout
}

func (r locatorPiece) leafBytes(id string) int {
	return r.count()*locatorGroupEntry + r.pages(id)*locatorPageEntry
}
func (r locatorPiece) rootBytes(id string) int {
	if r.count() <= locatorDirectoryFanout && r.pages(id) <= locatorDirectoryFanout {
		return 0
	}
	return locatorLeaves(r.count())*sha256.Size + locatorLeaves(r.pages(id))*locatorPageEntry
}

// Keep the first read small even on a multi-gigabyte permanent run.
// The largest key directory uses three levels. A page lookup reads at
// most one descriptor group per level before following duplicate keys.
func (r locatorPiece) topBytes(id string) int {
	if r.Search && locatorLeaves(r.pages(id)) > locatorDirectoryFanout {
		return locatorLeaves(locatorLeaves(r.pages(id))) * locatorPageEntry
	}
	return 0
}
func (r locatorPiece) directorySize(id string) int {
	return r.leafBytes(id) + r.rootBytes(id) + r.topBytes(id)
}
func (r locatorPiece) initialBytes(id string) int {
	if n := r.topBytes(id); n != 0 {
		return n
	}
	if n := r.rootBytes(id); n != 0 {
		return n
	}
	return r.leafBytes(id)
}
func (r locatorPiece) searchBytes(id string) int64 {
	n := r.Rows*int64(r.width(id)) + int64(r.pages(id)*locatorPageEntry)
	if r.rootBytes(id) != 0 {
		n += int64(locatorLeaves(r.pages(id))*locatorPageEntry + r.topBytes(id))
	}
	return n
}

func (r locatorPiece) finishDirectory(id string, buf []byte) ([]byte, []byte) {
	if r.rootBytes(id) == 0 {
		return buf, buf
	}
	split := r.count() * locatorGroupEntry
	first := len(buf)
	for i := 0; i < split; i += locatorDirectoryFanout * locatorGroupEntry {
		sum := sha256.Sum256(buf[i:min(i+locatorDirectoryFanout*locatorGroupEntry, split)])
		buf = append(buf, sum[:]...)
	}
	buf = appendLocatorSummaries(buf, split, first)
	if r.topBytes(id) > 0 {
		prior := first
		first = len(buf)
		buf = appendLocatorSummaries(buf, prior, first)
	}
	return buf, buf[first:]
}
func appendLocatorSummaries(buf []byte, from, end int) []byte {
	for i := from; i < end; i += locatorDirectoryFanout * locatorPageEntry {
		leaf := buf[i:min(i+locatorDirectoryFanout*locatorPageEntry, end)]
		sum := sha256.Sum256(leaf)
		buf = append(buf, leaf[:4]...)
		buf = append(buf, leaf[len(leaf)-locatorPageEntry+4:][:4]...)
		buf = append(buf, sum[:]...)
	}
	return buf
}

// A reader belongs to one operation. Cache only the current leaf of each
// kind while streaming a merge. No state survives a close or a reorg.
type locatorLeaf struct {
	number int
	data   []byte
}

func (r *locatorPart) keyParents(number int) ([]byte, error) {
	if r.topBytes(r.id) == 0 {
		return r.dir[locatorLeaves(r.count())*sha256.Size:], nil
	}
	n := locatorLeaves(r.pages(r.id))
	first := number * locatorDirectoryFanout
	if number < 0 || first >= n {
		return nil, errLocatorDamage
	}
	if r.middle.data != nil && r.middle.number == number {
		return r.middle.data, nil
	}
	expected := r.dir[number*locatorPageEntry+8:][:sha256.Size]
	data := make([]byte, min(n-first, locatorDirectoryFanout)*locatorPageEntry)
	offset := r.bytes(r.id) - int64(r.topBytes(r.id)+r.rootBytes(r.id)) + int64(first*locatorPageEntry)
	if _, e := r.file.ReadAt(data, offset); e != nil || sha256.Sum256(data) != [32]byte(expected) {
		return nil, errLocatorDamage
	}
	r.middle = locatorLeaf{number, data}
	return data, nil
}
func (r *locatorPart) directoryLeaf(key bool, number int) ([]byte, error) {
	count, width, base := r.count(), locatorGroupEntry, 0
	slot := &r.groups
	if key {
		count, width, base = r.pages(r.id), locatorPageEntry, r.count()*locatorGroupEntry
		slot = &r.keys
	}
	first := number * locatorDirectoryFanout
	if number < 0 || first >= count {
		return nil, errLocatorDamage
	}
	offset := base + first*width
	n := min(count-first, locatorDirectoryFanout) * width
	if r.rootBytes(r.id) == 0 {
		return r.dir[offset:][:n], nil
	}
	if slot.data != nil && slot.number == number {
		return slot.data, nil
	}
	var expected []byte
	if key {
		parents, err := r.keyParents(number / locatorDirectoryFanout)
		if err != nil {
			return nil, err
		}
		idx := number
		if r.topBytes(r.id) != 0 {
			idx %= locatorDirectoryFanout
		}
		expected = parents[idx*locatorPageEntry+8:][:sha256.Size]
	} else {
		expected = r.dir[number*sha256.Size:][:sha256.Size]
	}
	buf := make([]byte, n)
	start := int64(len(locatorMagic)) + r.Data + r.Rows*int64(r.width(r.id))
	if _, err := r.file.ReadAt(buf, start+int64(offset)); err != nil || sha256.Sum256(buf) != [32]byte(expected) {
		return nil, errLocatorDamage
	}
	*slot = locatorLeaf{number, buf}
	return buf, nil
}
func (r *locatorPart) groupEntry(i int) ([]byte, error) {
	if i < 0 || i >= r.count() {
		return nil, errLocatorOrdinal
	}
	leaf, err := r.directoryLeaf(false, i/locatorDirectoryFanout)
	if err != nil {
		return nil, err
	}
	return leaf[(i%locatorDirectoryFanout)*locatorGroupEntry:][:locatorGroupEntry], nil
}
func (r *locatorPart) pageEntry(i int) ([]byte, error) {
	if i < 0 || i >= r.pages(r.id) {
		return nil, errLocatorOrdinal
	}
	leaf, err := r.directoryLeaf(true, i/locatorDirectoryFanout)
	if err != nil {
		return nil, err
	}
	return leaf[(i%locatorDirectoryFanout)*locatorPageEntry:][:locatorPageEntry], nil
}
func locatorBound(entries, prefix []byte) int {
	return sort.Search(len(entries)/locatorPageEntry, func(i int) bool {
		return bytes.Compare(entries[i*locatorPageEntry+4:][:4], prefix) >= 0
	})
}
func (r *locatorPart) firstPage(prefix []byte) (int, error) {
	pages := r.pages(r.id)
	if pages == 0 {
		return 0, nil
	}
	number := 0
	if r.rootBytes(r.id) != 0 {
		branch := 0
		if r.topBytes(r.id) != 0 {
			branch = locatorBound(r.dir, prefix)
			if branch == len(r.dir)/locatorPageEntry {
				return pages, nil
			}
		}
		parents, e := r.keyParents(branch)
		if e != nil {
			return 0, e
		}
		i := locatorBound(parents, prefix)
		// For partition cuts in a gap, return the next page. A point
		// lookup separately tests its lower bound before reading the page.
		if i == len(parents)/locatorPageEntry {
			return pages, nil
		}
		number = branch*locatorDirectoryFanout + i
	}
	leaf, err := r.directoryLeaf(true, number)
	if err != nil {
		return 0, err
	}
	index := locatorBound(leaf, prefix)
	return number*locatorDirectoryFanout + index, nil
}
