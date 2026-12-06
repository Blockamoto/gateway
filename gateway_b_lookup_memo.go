package main

import (
	"crypto/sha256"
	"encoding/binary"
	"sync"
)

// A full two-million-height query touches at most 62,501 packs. Keep
// fixed-size counts for one such scan, never saved payloads, values,
// filenames or file handles. Eviction just restores the normal disk path.
const bLookupMemoLimit = 1 << 16

type bLookupMemoItem struct {
	key     [32]byte
	rows    [bTrackPackHeights]uint32
	present bool
}

type bLookupMemo struct {
	mu    sync.Mutex
	index map[[32]byte]int
	ring  []bLookupMemoItem
	next  int
}

var bLookupPages bLookupMemo

// identity commits to pack checksum, bottle and field. The authenticated
// directory can change independently as other windows extend the sidecar.
// Include its checksum and modification time so ordinary same-size damage
// triggers the original digest-page checks and disposable cache repair.
func bLookupMemoKey(path, identity string, directory, target [32]byte, first, last, modified, size int64) [32]byte {
	h := sha256.New()
	h.Write([]byte(path))
	h.Write([]byte(identity))
	h.Write(directory[:])
	h.Write(target[:])
	var b [32]byte
	binary.LittleEndian.PutUint64(b[:8], uint64(first))
	binary.LittleEndian.PutUint64(b[8:16], uint64(last))
	binary.LittleEndian.PutUint64(b[16:24], uint64(modified))
	binary.LittleEndian.PutUint64(b[24:], uint64(size))
	h.Write(b[:])
	return [32]byte(h.Sum(nil))
}

func (m *bLookupMemo) get(key [32]byte) (bLookupCounts, bool) {
	m.mu.Lock()
	i, ok := m.index[key]
	if !ok {
		m.mu.Unlock()
		return bLookupCounts{}, false
	}
	item := m.ring[i]
	m.mu.Unlock()
	out := bLookupCounts{Present: item.present}
	for i, n := range item.rows {
		out.Rows[i] = int(n)
	}
	return out, true
}

func (m *bLookupMemo) put(key [32]byte, counts bLookupCounts) {
	item := bLookupMemoItem{key: key, present: counts.Present}
	for i, n := range counts.Rows {
		item.rows[i] = uint32(n)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.index == nil {
		m.index = make(map[[32]byte]int)
	}
	if _, ok := m.index[key]; ok {
		return
	}
	if len(m.ring) < bLookupMemoLimit {
		m.index[key] = len(m.ring)
		m.ring = append(m.ring, item)
		return
	}
	delete(m.index, m.ring[m.next].key)
	m.index[key] = m.next
	m.ring[m.next] = item
	m.next = (m.next + 1) % bLookupMemoLimit
}
