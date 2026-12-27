package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"./internal/updateapply"
)

var sheetBlockColumns = map[string]tableColumn{
	"difficulty_period": {numeric: true}, "halving_era": {numeric: true}, "subsidy_sats": {numeric: true},
	"height": {numeric: true}, "block_hash": {}, "previous_hash": {}, "merkle_root": {},
	"version": {numeric: true}, "timestamp": {numeric: true}, "bits": {numeric: true}, "nonce": {numeric: true},
	"offset": {numeric: true}, "length": {numeric: true}, "transaction_count": {numeric: true},
	"header_offset": {numeric: true}, "header_length": {numeric: true}, "count_offset": {numeric: true}, "count_length": {numeric: true},
}

type SheetHeader struct {
	Version   int32  `json:"version"`
	Previous  string `json:"previous_hash"`
	Merkle    string `json:"merkle_root"`
	Timestamp uint32 `json:"timestamp"`
	Bits      uint32 `json:"bits"`
	Nonce     uint32 `json:"nonce"`
}
type SheetBody struct {
	Count       uint64 `json:"transaction_count"`
	Length      int    `json:"length,omitempty"`
	CountOffset int    `json:"count_offset"`
	CountLength int    `json:"count_length"`
}

func decodeSheetHeader(h []byte) *SheetHeader {
	le := binary.LittleEndian
	return &SheetHeader{int32(le.Uint32(h)), reverseHex(h[4:36]), reverseHex(h[36:68]), le.Uint32(h[68:]), le.Uint32(h[72:]), le.Uint32(h[76:])}
}

func sheetBodySize(count uint64, size int) *SheetBody {
	return &SheetBody{count, size, 80, len(encodeVarInt(count))}
}

// Adjacent visible rows share one small aligned catalog read. An explicit
// metadata sort/filter scans its requested interval in shard-sized batches.

// Each request snapshots the temporary blocks and prune set. Catalog bounds
// are half-open and include missing rows so gaps do not cause repeated reads.
type sheetLocal struct {
	app                     *app
	hasCache                bool
	root                    string
	temporary               map[int64]*verifiedBlockBytes
	sources                 map[int64]string
	pruned                  map[rawSegmentLocation]bool
	catalogFrom, catalogEnd int64
	scanEnd                 int64
	catalog                 []byte
	catalogWidth            int
	segmentSizes            map[uint32]int64
	saved                   *nativeTablePage
	borrowed                *sheetLocal
	borrowedHit             bool
}

func (a *app) sheetLocalMetadata(ctx context.Context) *sheetLocal {
	proofs := make(map[int64]*verifiedBlockBytes, tableBlockCacheSize)
	sources := make(map[int64]string, tableBlockCacheSize)
	a.tableBlockCache.mu.Lock()
	for i := range a.tableBlockCache.bodies {
		if p := a.tableBlockCache.bodies[i].view.verifiedRawProof; p != nil && proofs[p.Height] == nil {
			proofs[p.Height] = p
			sources[p.Height] = "Local"
			if a.tableBlockCache.bodies[i].storage == "" {
				sources[p.Height] = "Temporary"
			}
		}
	}
	a.tableBlockCache.mu.Unlock()
	a.cacheMu.RLock()
	hasCache := len(a.cacheIndex.Heights) > 0
	a.cacheMu.RUnlock()
	m := &sheetLocal{app: a, hasCache: hasCache && a.dataDir != "", temporary: proofs, sources: sources}
	if a.dataDir == "" {
		return m
	}
	m.saved = a.sheetSavedBodies(ctx)
	// Each catalog has its own file numbers, shard stride and prune set.
	// Availability in the grid must never grant removal or retention rights.
	m.attachCatalog(ctx, a.dataDir)
	if prior := a.gatewaySourceRoot(); prior != "" && gatewaySourceLocal(prior) && checkGatewaySourceDir(prior) == nil {
		m.borrowed = &sheetLocal{}
		m.borrowed.attachCatalog(ctx, prior)
	}
	return m
}

func (m *sheetLocal) attachCatalog(ctx context.Context, root string) {
	if _, err := os.Stat(rawSegmentDir(root)); err != nil {
		return
	}
	p, err := readRawSegmentPrunes(ctx, root)
	if err != nil {
		return
	}
	m.root = root
	m.pruned = make(map[rawSegmentLocation]bool, len(p.Locations))
	for _, loc := range p.Locations {
		m.pruned[loc] = true
	}
	m.segmentSizes = make(map[uint32]int64)
}

func (m *sheetLocal) loadShard(h int64) {
	shardStart := h - h%rawSegmentMapRows
	shardEnd := shardStart + rawSegmentMapRows
	m.catalog = m.catalog[:0]
	m.catalogFrom, m.catalogEnd = shardStart, shardEnd
	path := rawBodyCatalogHeightPath(m.root, h)
	if updateapply.CheckPath(path) != nil {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	m.catalogWidth = rawMapWidth(path)
	width := int64(m.catalogWidth)
	sheetCatalogWindowRows := 4096 / width
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentMapRows*width {
		return
	}
	// Never return a trailing partial record. Keep earlier complete records
	// usable even if the writer has only published part of the next row.
	end := shardStart + st.Size()/width
	if h >= end {
		m.catalogFrom = end
		return
	}
	if m.scanEnd > h {
		m.catalogFrom, m.catalogEnd = h, min(m.scanEnd, shardEnd)
	} else {
		m.catalogFrom = h - (h-shardStart)%sheetCatalogWindowRows
		m.catalogEnd = min(m.catalogFrom+sheetCatalogWindowRows, shardEnd)
	}
	n := int(min(m.catalogEnd, end)-m.catalogFrom) * int(width)
	m.catalog = slices.Grow(m.catalog, n)[:n]
	if _, err := f.ReadAt(m.catalog, (m.catalogFrom-shardStart)*width); err != nil {
		m.catalog = m.catalog[:0]
	}
}

func (m *sheetLocal) at(h int64, hash [32]byte, header []byte, needHeader bool) ([]byte, *SheetBody) {
	m.borrowedHit = false
	if p := m.temporary[h]; p != nil && hash256(p.Header[:]) == hash {
		return p.Header[:], sheetBodySize(p.Transactions, p.Bytes)
	}
	if m.hasCache {
		a := m.app
		a.cacheMu.RLock()
		id := a.cacheIndex.Heights[strconv.FormatInt(h, 10)]
		entry, ok := a.cacheIndex.Blocks[id]
		a.cacheMu.RUnlock()
		if ok && entry.Height == h && id == reverseHex(hash[:]) && filepath.Base(entry.Prefix) == entry.Prefix {
			path := filepath.Join(a.dataDir, "blocks", "raw", entry.Prefix+".block")
			if hdr, body := sheetCachedPrefix(path, hash); body != nil {
				return hdr, body
			}
		}
	}
	if m.root != "" {
		if hdr, body := m.rawAt(h, hash, header, needHeader); body != nil {
			return hdr, body
		}
	}
	if prior := m.borrowed; prior != nil && prior.root != "" {
		prior.scanEnd = m.scanEnd
		if hdr, body := prior.rawAt(h, hash, header, needHeader); body != nil {
			m.borrowedHit = true
			return hdr, body
		}
	}
	if m.saved != nil {
		if body := m.saved.at(h, hash); body != nil {
			return header, body
		}
	}
	return header, nil
}
func (m *sheetLocal) rawAt(h int64, hash [32]byte, header []byte, needHeader bool) ([]byte, *SheetBody) {
	if h < 0 {
		return header, nil
	}
	if h < m.catalogFrom || h >= m.catalogEnd {
		m.loadShard(h)
	}
	if m.catalogWidth == 0 {
		return nil, nil
	}
	pos := int(h-m.catalogFrom) * m.catalogWidth
	if pos+m.catalogWidth > len(m.catalog) {
		return header, nil
	}
	raw := m.catalog[pos : pos+m.catalogWidth]
	if !bytes.Equal(raw[12:44], hash[:]) {
		return header, nil
	}
	row, ok := decodeRawBodyCatalog(raw)
	if !ok || row.Height != h || m.pruned[row.Location] {
		return header, nil
	}
	id := row.Location.File
	size, known := m.segmentSizes[id]
	if !known {
		path := rawSegmentPath(m.root, id)
		if updateapply.CheckPath(path) == nil {
			if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
				size = st.Size()
			}
		}
		m.segmentSizes[id] = size
	}
	off := row.Location.Offset + rawSegmentFrameBytes
	if off+row.Bytes > size {
		return header, nil
	}
	if needHeader && len(header) == 0 {
		// A shipped hash alone has no header fields. Read only the header of
		// the corresponding catalogued segment and check its selected identity.
		f, err := os.Open(rawSegmentPath(m.root, id))
		if err != nil {
			return nil, nil
		}
		var b [80]byte
		_, err = f.ReadAt(b[:], off)
		f.Close()
		if err != nil || hash256(b[:]) != hash {
			return nil, nil
		}
		header = b[:]
	}
	return header, sheetBodySize(row.Count, int(row.Bytes))
}

// Only indexed legacy cache hits are opened. The header, CompactSize and
// file size provide every block-level cell without decoding transactions.
func sheetCachedPrefix(path string, hash [32]byte) ([]byte, *SheetBody) {
	if updateapply.CheckPath(path) != nil {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 81 || st.Size() > rawSegmentBlockBytes {
		return nil, nil
	}
	var prefix [89]byte
	n, err := f.ReadAt(prefix[:min(int64(len(prefix)), st.Size())], 0)
	if err != nil || hash256(prefix[:80]) != hash {
		return nil, nil
	}
	count, _, err := decodeCompactSizeMinimal(prefix[80:n])
	if err != nil || count == 0 || count > 100000 {
		return nil, nil
	}
	return prefix[:80], sheetBodySize(count, int(st.Size()))
}

func sheetColumnNeeds(field string) (header, body bool) {
	switch field {
	case "version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce":
		return true, false
	case "length", "transaction_count", "count_offset", "count_length":
		return false, true
	}
	return false, false
}

func sheetValue(field string, h int64, hash [32]byte, header []byte, body *SheetBody) tableSortKey {
	var k tableSortKey
	needsHeader, needsBody := sheetColumnNeeds(field)
	if needsHeader && len(header) == 0 || needsBody && (body == nil || field == "length" && body.Length == 0) {
		return tableSortKey{missing: true}
	}
	le := binary.LittleEndian
	switch field {
	case "height":
		k.number = h
	case "difficulty_period":
		k.number = h / 2016
	case "halving_era":
		k.number = h / 210000
	case "subsidy_sats":
		k.number = int64(subsidyAtHeight(h))
	case "block_hash":
		k.text = reverseHex(hash[:])
	case "offset", "header_offset":
		k.number = 0
	case "header_length":
		k.number = 80
	case "version":
		k.number = int64(int32(le.Uint32(header)))
	case "previous_hash":
		k.text = reverseHex(header[4:36])
	case "merkle_root":
		k.text = reverseHex(header[36:68])
	case "timestamp":
		k.number = int64(le.Uint32(header[68:]))
	case "bits":
		k.number = int64(le.Uint32(header[72:]))
	case "nonce":
		k.number = int64(le.Uint32(header[76:]))
	case "length":
		k.number = int64(body.Length)
	case "transaction_count":
		k.number = int64(body.Count)
	case "count_offset":
		k.number = int64(body.CountOffset)
	case "count_length":
		k.number = int64(body.CountLength)
	}
	return k
}

func (m *sheetLocal) selectHeights(ctx context.Context, v blockHashLookup, q sheetBlocksQuery) ([]int64, error) {
	type match struct {
		height int64
		key    tableSortKey
	}
	// Once the global selection is known, its visible results may be sparse
	// or arbitrarily ordered. Return to bounded reads for page materialization.
	m.scanEnd = q.to + 1
	defer func() { m.scanEnd = 0 }()
	var matches []match
	var missing []int64
	needHeader, needBody := sheetColumnNeeds(q.sort)
	needHash := q.sort == "block_hash"
	for _, f := range q.filters {
		header, body := sheetColumnNeeds(f.field)
		needHeader = needHeader || header
		needBody = needBody || body
		needHash = needHash || f.field == "block_hash"
	}
	needHash = needHash || needBody
	buf := make([]byte, min(int64(2048), q.to-q.from+1)*80)
	for base := q.from; base <= q.to; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(base+2048, q.to+1)
		if base < v.headerCount {
			end = min(end, v.headerCount)
			if needHeader || needHash {
				if _, err := v.headers.ReadAt(buf[:(end-base)*80], base*80); err != nil {
					return nil, err
				}
			}
		}
	heightsLoop:
		for h := base; h < end; h++ {
			var hash [32]byte
			var header []byte
			var body *SheetBody
			if h < v.headerCount {
				off := (h - base) * 80
				header = buf[off : off+80]
				if needHash {
					hash = hash256(header)
				}
			} else {
				copy(hash[:], v.a.shippedHashes[h*32:(h+1)*32])
			}
			if needBody || needHeader && len(header) == 0 {
				header, body = m.at(h, hash, header, needHeader)
			}
			if q.verifiedHeaders != nil && h < v.headerCount && h >= *q.verifiedHeaders {
				header = nil
			}
			for _, f := range q.filters {
				if !f.matches(sheetValue(f.field, h, hash, header, body)) {
					continue heightsLoop
				}
			}
			k := sheetValue(q.sort, h, hash, header, body)
			if k.missing {
				missing = append(missing, h)
			} else {
				matches = append(matches, match{h, k})
			}
		}
		base = end
	}
	slices.SortFunc(matches, func(a, b match) int {
		d := cmp.Compare(a.key.number, b.key.number)
		if d == 0 {
			d = strings.Compare(a.key.text, b.key.text)
		}
		if d == 0 {
			return cmp.Compare(a.height, b.height)
		}
		if q.desc {
			return -d
		}
		return d
	})
	heights := make([]int64, len(matches), len(matches)+len(missing))
	for i, r := range matches {
		heights[i] = r.height
	}
	return append(heights, missing...), ctx.Err()
}
