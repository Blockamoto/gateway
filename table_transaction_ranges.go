package main

// A Transactions range contains both block-ordered column chunks and the
// key-ordered Spends sections for those *spending* heights. The original
// receipts and locator codecs remain authoritative. No offset is a coin ID.
// Under gatewayIndexFolderMu a writer appends, syncs, then replaces the book.
// Readers use the committed prefix only. A crash can leave an ignored suffix.

import (
	"./internal/updateapply"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
)

const (
	txRangeStride   int64 = 4096
	txPartBytes     int64 = (4 << 30) - 1
	txRangeMagic          = "GWTXR01\n"
	txFrameMagic          = "TXF1"
	txFileHeader          = 48
	txFrameBytes          = 56
	txPageEntries         = 256
	txSlotBytes           = txFrameBytes + 8
	txPageBytes           = txPageEntries * txSlotBytes
	txFieldSection  byte  = 0x80
	txColumns       byte  = 1
	txShape         byte  = 2
	txTablePage     byte  = 3
	txBoundaries    byte  = 4
	txSearch        byte  = 5
	txDirectoryPage byte  = 6
)

type txRangePage struct {
	Offset int64
	Hash   string
}

// Old imports may have wider ranges to retain complete, already compressed
// search runs. Parts of the same interval are adjacent. Distinct intervals
// cannot overlap. The last height is a reservation, not a
// coverage claim. Individual field heads carry actual verified coverage.
type txRange struct {
	First, Last int64
	Expiring    bool `json:",omitempty"`
	Generation  string
	Size        int64
	Tables      []string      `json:",omitempty"`
	Pages       []txRangePage `json:",omitempty"`
	Tail        []byte        `json:",omitempty"`
}

func (v txRange) filename() string {
	return fmt.Sprintf("%09d-%09d-%s.gwt", v.First, v.Last, v.Generation)
}
func (p tableStorePin) rangesRoot() string {
	return filepath.Join(p.transactionsRoot(), "ranges")
}
func (p tableStorePin) rangePath(v txRange) string {
	return filepath.Join(p.rangesRoot(), v.filename())
}

func (v txRange) header() (a [txFileHeader]byte) {
	copy(a[:], txRangeMagic)
	binary.LittleEndian.PutUint32(a[8:], uint32(v.First))
	binary.LittleEndian.PutUint32(a[12:], uint32(v.Last))
	d := sha256.Sum256([]byte(v.filename()))
	copy(a[16:], d[:])
	return a
}

type txSlot struct {
	kind, fields           byte
	from, to, offset, size int64
	name                   string
}

func (s txSlot) valid(r txRange) bool {
	if s.from < r.First || s.from > s.to || s.to > r.Last || s.offset < txFileHeader || s.size <= 0 ||
		s.size > locatorMaxPiece || s.offset > r.Size-txFrameBytes-s.size || !recipeStoreHashValid(s.name) {
		return false
	}
	switch s.kind {
	case txColumns, txShape:
		return (s.fields == txFieldSection || s.fields != 0 && s.fields & ^(outputScript|outputValue) == 0) && s.size <= bitcoinFieldMaxBytes
	case txTablePage:
		return s.size <= tableSegmentPageSize*256 && s.fields == 0
	case txBoundaries, txSearch:
		return s.fields == outputSpend || s.fields == 0x10 || s.fields == 0x20 || s.fields == 0x40
	case txAttachment:
		return s.from == s.to && s.size <= txResultLimit(s.fields)
	case txDirectoryPage:
		return s.size == txPageBytes && s.fields == 0
	}
	return false
}
func (s txSlot) header() (a [txFrameBytes]byte) {
	copy(a[:], txFrameMagic)
	a[4], a[5] = s.kind, s.fields
	binary.LittleEndian.PutUint32(a[8:], uint32(s.from))
	binary.LittleEndian.PutUint32(a[12:], uint32(s.to))
	binary.LittleEndian.PutUint64(a[16:], uint64(s.size))
	hex.Decode(a[24:], []byte(s.name))
	return a
}
func (s txSlot) appendTo(b []byte) []byte {
	h := s.header()
	return binary.LittleEndian.AppendUint64(append(b, h[:]...), uint64(s.offset))
}
func txDecodeSlot(b []byte) txSlot {
	return txSlot{kind: b[4], fields: b[5], from: int64(binary.LittleEndian.Uint32(b[8:])), to: int64(binary.LittleEndian.Uint32(b[12:])),
		size: int64(binary.LittleEndian.Uint64(b[16:])), name: hex.EncodeToString(b[24:56]), offset: int64(binary.LittleEndian.Uint64(b[56:]))}
}

type txFileDirectory struct {
	volume  txRange
	entries map[string]txSlot
}
type txFileCache struct {
	mu           sync.Mutex
	byName       map[string]*txFileDirectory
	guard, epoch *segmentWatch
}

func (b *transactionsBook) rangeIndex(height int64) int {
	return sort.Search(len(b.Ranges), func(i int) bool { return b.Ranges[i].Last >= height })
}

// Each bounded part has a distinct filename. Reclaiming one part must
// never replace the first (or last) sibling of the same interval by accident.
func (b *transactionsBook) partIndex(v txRange) int {
	for i := b.rangeIndex(v.First); i < len(b.Ranges) && b.Ranges[i].First == v.First; i++ {
		if b.Ranges[i].Generation == v.Generation && b.Ranges[i].Last == v.Last {
			return i
		}
	}
	return -1
}

func (b *transactionsBook) rangeAt(height int64) (int64, int64) {
	i := b.rangeIndex(height)
	if i < len(b.Ranges) && b.Ranges[i].First <= height {
		r := b.Ranges[i]
		return r.First, r.Last
	}
	first := height / txRangeStride * txRangeStride
	last := first + txRangeStride - 1
	if i > 0 {
		first = max(first, b.Ranges[i-1].Last+1)
	}
	if i < len(b.Ranges) {
		last = min(last, b.Ranges[i].First-1)
	}
	return first, last
}
func (b *transactionsBook) validRanges() bool {
	if len(b.Ranges) > 100000 {
		return false
	}
	first, last := int64(-1), int64(-1)
	names := make(map[string]bool)
	for _, v := range b.Ranges {
		if v.First < 0 || v.First <= last && (v.First != first || v.Last != last) || names[v.Generation] || v.First > v.Last || v.Last > 1<<31-1 || len(v.Generation) != 16 || v.Size < txFileHeader+txFrameBytes || v.Size > txPartBytes ||
			len(v.Tail)%txSlotBytes != 0 || len(v.Tail) >= txPageBytes || len(v.Pages) > 65536 || len(v.Pages)+len(v.Tail) == 0 {
			return false
		}
		if id, err := hex.DecodeString(v.Generation); err != nil || hex.EncodeToString(id) != v.Generation {
			return false
		}
		for _, hash := range v.Tables {
			if !recipeStoreHashValid(hash) {
				return false
			}
		}
		prev := int64(txFileHeader)
		for _, page := range v.Pages {
			if !recipeStoreHashValid(page.Hash) || page.Offset < prev || page.Offset > v.Size-txFrameBytes-txPageBytes {
				return false
			}
			prev = page.Offset + txFrameBytes + txPageBytes
		}
		first, last = v.First, v.Last
		names[v.Generation] = true
	}
	return true
}

func (p tableStorePin) openVolume(v txRange) (*os.File, error) {
	path := p.rangePath(v)
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	var head [txFileHeader]byte
	if err != nil || !windowRegularFile(info) || info.Size() < v.Size {
		f.Close()
		return nil, errTableSegmentDamage
	}
	if _, err = f.ReadAt(head[:], 0); err != nil || head != v.header() {
		f.Close()
		return nil, errTableSegmentDamage
	}
	return f, nil
}
func (s txSlot) check(f *os.File) error {
	var hdr [txFrameBytes]byte
	if _, err := f.ReadAt(hdr[:], s.offset); err != nil || hdr != s.header() {
		return errTableSegmentDamage
	}
	return nil
}

func (d *txFileDirectory) load(buf []byte, at *int64) error {
	if len(buf)%txSlotBytes != 0 {
		return errTableSegmentDamage
	}
	for len(buf) > 0 {
		s := txDecodeSlot(buf)
		h := s.header()
		if !s.valid(d.volume) || s.kind == txDirectoryPage || *at != s.offset || !bytes.Equal(buf[:txFrameBytes], h[:]) {
			return errTableSegmentDamage
		}
		if _, exists := d.entries[s.name]; exists {
			return errTableSegmentDamage
		}
		d.entries[s.name] = s
		*at += txFrameBytes + s.size
		buf = buf[txSlotBytes:]
	}
	return nil
}

// Only the authenticated address directory is cached. Data are always read
// from the pinned file, checked against the frame and the existing receipt.
func (p tableStorePin) volumeDirectory(v txRange) (*txFileDirectory, error) {
	cache := &p.app.txFiles
	path := p.rangePath(v)
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if old := cache.byName[path]; old != nil && old.volume.Size == v.Size &&
		bytes.Equal(old.volume.Tail, v.Tail) && slices.Equal(old.volume.Pages, v.Pages) {
		return old, nil
	}
	// Do not size a large map from an unverified page count.
	initial := min(32768, len(v.Pages)*txPageEntries+len(v.Tail)/txSlotBytes)
	d := &txFileDirectory{volume: v, entries: make(map[string]txSlot, initial)}
	at := int64(txFileHeader)
	if len(v.Pages) > 0 {
		f, err := p.openVolume(v)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		var buf [txPageBytes]byte
		for _, page := range v.Pages {
			s := txSlot{kind: txDirectoryPage, from: v.First, to: v.Last, offset: page.Offset, size: txPageBytes, name: page.Hash}
			if s.check(f) != nil {
				return nil, errTableSegmentDamage
			}
			if _, err = f.ReadAt(buf[:], page.Offset+txFrameBytes); err != nil || recipeStoreHash(buf[:]) != page.Hash {
				return nil, errTableSegmentDamage
			}
			if err = d.load(buf[:], &at); err != nil || at != page.Offset {
				return nil, errTableSegmentDamage
			}
			at += txFrameBytes + txPageBytes
		}
	}
	if err := d.load(v.Tail, &at); err != nil || at != v.Size {
		return nil, errTableSegmentDamage
	}
	if len(cache.byName) >= 256 || cache.byName == nil {
		cache.byName = make(map[string]*txFileDirectory)
	}
	cache.byName[path] = d
	return d, nil
}

type txSection struct {
	*io.SectionReader
	file *os.File
	slot txSlot
}

func (s *txSection) Close() error { return s.file.Close() }

func (p tableStorePin) findFrame(name string, at int64, kind byte) (txRange, txSlot, error) {
	if p.book == nil {
		if e := p.pinTransactions(); e != nil {
			return txRange{}, txSlot{}, e
		}
	}
	v, s, ok, e := p.book.findSection(p, at, name, "", nil)
	if e != nil {
		return txRange{}, txSlot{}, e
	}
	if !ok || s.kind != kind || kind != txShape && kind != txTablePage && (at < s.from || at > s.to) {
		return txRange{}, txSlot{}, errTableSegmentDamage
	}
	return v, s, nil
}

func (p tableStorePin) section(name string, at int64, kind byte) (*txSection, error) {
	v, s, e := p.findFrame(name, at, kind)
	if e != nil {
		return nil, e
	}
	f, e := p.openVolume(v)
	if e != nil {
		return nil, e
	}
	if e = s.check(f); e != nil {
		f.Close()
		return nil, e
	}
	return &txSection{io.NewSectionReader(f, s.offset+txFrameBytes, s.size), f, s}, nil
}

func (p tableStorePin) txReadBytes(name string, at int64, kind byte, limit int64) ([]byte, error) {
	s, e := p.section(name, at, kind)
	if e != nil {
		return nil, e
	}
	defer s.Close()
	if s.Size() > limit {
		return nil, errTableSegmentDamage
	}
	raw := make([]byte, s.Size())
	if _, e = s.ReadAt(raw, 0); e != nil || recipeStoreHash(raw) != name {
		return nil, errTableSegmentDamage
	}
	return raw, nil
}

// Look up a frame within one logical range. A writer can skip its open
// (potentially uncommitted) part. A batch check can share the verified
// directories and avoid reopening every file for each saved locator piece.
func (b *transactionsBook) findSection(p tableStorePin, at int64, name, skip string, verified map[int]*txFileDirectory) (txRange, txSlot, bool, error) {
	for i := b.rangeIndex(at); i < len(b.Ranges) && b.Ranges[i].First <= at; i++ {
		v := b.Ranges[i]
		if skip == v.Generation {
			continue
		}
		d := verified[i]
		if d == nil {
			if verified != nil {
				f, err := p.openVolume(v)
				if err != nil {
					return txRange{}, txSlot{}, false, err
				}
				f.Close()
			}
			var err error
			d, err = p.volumeDirectory(v)
			if err != nil {
				return txRange{}, txSlot{}, false, err
			}
			if verified != nil {
				verified[i] = d
			}
		}
		if s, ok := d.entries[name]; ok {
			return v, s, true, nil
		}
	}
	return txRange{}, txSlot{}, false, nil
}
