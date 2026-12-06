package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"./internal/updateapply"
)

// Each disposable sidecar covers at most one existing 32-height pack. Sorted
// hashes are split into independently checked pages, so a negative lookup
// doesn't decode any saved rows. Hits are materialised from the original
// authenticated result, which also preserves row order and duplicate values.
const bLookupPageSize = 512
const bLookupMaxDirectory = 4 << 20

type bLookupPage struct {
	First, Last, Sum string
	Start            int64
	Count            int
}
type bLookupDirectory struct {
	Identity string
	Included [bTrackPackHeights]bool
	Pages    [bTrackPackHeights][]bLookupPage
}

var bLookupLocks [64]sync.Mutex
var errLookupMiss = errors.New("lookup needs indexing")

func lookupIndexPath(s *bTrackStore, q bLookupQuery, base int64) string {
	return filepath.Join(s.dir, "lookup-v1", indexDigest([]any{q.Bottle, q.indexField(), q.TXIO}), recipeStoreHeightKey(base)+".keys")
}

// Request-local scratch. Never cache a decoded result across packs or requests.
// Both cold sidecar builds and matching pages advance in height order.
type bLookupReader struct {
	store  *bTrackStore
	entry  bTrackEntry
	pack   bTrackPackIndex
	slot   *bTrackPackSlot
	result bTrackResult
}

func (reader *bLookupReader) read(ctx context.Context, i int) (bTrackResult, error) {
	slot := reader.pack.Slots[i]
	if slot != reader.slot {
		reader.slot = nil
		reader.result = bTrackResult{}
		r, err := readBLookupResult(ctx, reader.entry, reader.pack.First+int64(i), slot, reader.store)
		if err != nil {
			return bTrackResult{}, err
		}
		reader.slot, reader.result = slot, r
	}
	return reader.result, ctx.Err()
}

type bLookupBuild struct {
	query          bLookupQuery
	path           string
	directory      bLookupDirectory
	reuse          *bLookupDirectory
	file, previous *os.File
	offset         int64
}

// Stage at most twelve atomic sidecars under the existing pack lock. Opening
// them together lets every writer consume the same verified slot before the
// next one is decoded. An interrupted publication can leave independent valid
// sidecars but cannot change the track or return partial search results.
func (reader *bLookupReader) build(ctx context.Context, builds []*bLookupBuild, first, last int64) error {
	var open func(int) error
	open = func(n int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if n == len(builds) {
			for i := range reader.pack.Slots {
				for _, b := range builds {
					if err := b.writeSlot(ctx, reader, i, first, last); err != nil {
						return err
					}
				}
			}
			return ctx.Err()
		}
		b := builds[n]
		if err := updateapply.CheckPath(b.path); err != nil {
			return err
		}
		return atomicWriteFile(b.path, func(f *os.File) error {
			b.file = f
			if b.reuse != nil {
				old, err := os.Open(b.path)
				if err != nil {
					return errLookupMiss
				}
				defer old.Close()
				b.previous = old
			}
			if err := open(n + 1); err != nil {
				return err
			}
			return b.finish(ctx)
		})
	}
	return open(0)
}

func (b *bLookupBuild) writeSlot(ctx context.Context, reader *bLookupReader, i int, first, last int64) error {
	reuse, d, previous, f, q := b.reuse, &b.directory, b.previous, b.file, b.query
	p := &reader.pack
	slot := p.Slots[i]
	if reuse != nil && reuse.Included[i] {
		d.Included[i] = true
		for _, page := range reuse.Pages[i] {
			if err := ctx.Err(); err != nil {
				return err
			}
			data := make([]byte, page.Count*32)
			if _, err := previous.ReadAt(data, page.Start); err != nil || recipeStoreHash(data) != page.Sum {
				return errLookupMiss
			}
			if _, err := f.Write(data); err != nil {
				return err
			}
			page.Start = b.offset
			b.offset += int64(len(data))
			d.Pages[i] = append(d.Pages[i], page)
		}
		return nil
	}
	h := p.First + int64(i)
	if slot == nil || h < first || h > last {
		return nil
	}
	r, err := reader.read(ctx, i)
	if err != nil {
		return err
	}
	d.Included[i] = true
	hashes := make([][32]byte, 0, min(len(r.Rows), 100000))
	visit := func(m bLookupMatch) error {
		if len(hashes) >= 200000 {
			return fmt.Errorf("lookup row budget exceeded")
		}
		hashes = append(hashes, sha256.Sum256([]byte(m.Value)))
		return nil
	}
	if q.TXIO {
		err = visitBTXIOKeys(ctx, reader.entry, r, visit)
	} else {
		err = visitLookupValues(ctx, q, r, visit)
	}
	if err != nil {
		return err
	}
	sort.Slice(hashes, func(i, j int) bool { return bytes.Compare(hashes[i][:], hashes[j][:]) < 0 })
	for len(hashes) > 0 {
		if err = ctx.Err(); err != nil {
			return err
		}
		n := min(len(hashes), bLookupPageSize)
		buf := make([]byte, n*32)
		for j := 0; j < n; j++ {
			copy(buf[j*32:], hashes[j][:])
		}
		if _, err = f.Write(buf); err != nil {
			return err
		}
		d.Pages[i] = append(d.Pages[i], bLookupPage{First: fmt.Sprintf("%x", hashes[0]), Last: fmt.Sprintf("%x", hashes[n-1]), Sum: recipeStoreHash(buf), Start: b.offset, Count: n})
		b.offset += int64(len(buf))
		hashes = hashes[n:]
	}

	return nil
}

func (b *bLookupBuild) finish(ctx context.Context) error {
	d, f := &b.directory, b.file
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(raw) > bLookupMaxDirectory {
		return fmt.Errorf("lookup directory too large")
	}
	if _, err = f.Write(raw); err != nil {
		return err
	}
	var footer [36]byte
	binary.LittleEndian.PutUint32(footer[:4], uint32(len(raw)))
	sum := sha256.Sum256(raw)
	copy(footer[4:], sum[:])
	if _, err = f.Write(footer[:]); err != nil {
		return err
	}
	return ctx.Err()
}

type bLookupCounts struct {
	built       bool
	digestPages int
	Rows        [bTrackPackHeights]int
	Present     bool
	reuse       *bLookupDirectory // only set after validating an incomplete directory
}

func lookupIndexCounts(ctx context.Context, path, identity string, p bTrackPackIndex, q bLookupQuery, first, last int64) (bLookupCounts, error) {
	var out bLookupCounts
	if err := updateapply.CheckPath(path); err != nil {
		return out, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, errLookupMiss
	}
	if err != nil {
		return out, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return out, err
	}
	var footer [36]byte
	if !stat.Mode().IsRegular() || stat.Size() < 36 {
		return out, errLookupMiss
	}
	if _, err = f.ReadAt(footer[:], stat.Size()-36); err != nil {
		return out, err
	}
	size := int64(binary.LittleEndian.Uint32(footer[:4]))
	end := stat.Size() - 36 - size
	if size <= 0 || size > bLookupMaxDirectory || end < 0 {
		return out, errLookupMiss
	}
	raw := make([]byte, size)
	if _, err = f.ReadAt(raw, end); err != nil {
		return out, err
	}
	sum := sha256.Sum256(raw)
	if !bytes.Equal(footer[4:], sum[:]) {
		return out, errLookupMiss
	}
	digest := sha256.Sum256([]byte(q.Value))
	var key [32]byte
	if !q.List && !q.TXIO {
		key = bLookupMemoKey(path, identity, sum, digest, first, last, stat.ModTime().UnixNano(), stat.Size())
		// Only exact page requests can reuse counts. Fresh queries verify
		// candidate pages. Every path still checks the source inventory,
		// selected headers, snapshot identity and materialized results.
		if q.Snapshot != "" {
			if hit, ok := bLookupPages.get(key); ok {
				return hit, ctx.Err()
			}
		}
	}
	var d bLookupDirectory
	if json.Unmarshal(raw, &d) != nil || d.Identity != identity {
		return out, errLookupMiss
	}
	target := fmt.Sprintf("%x", digest)
	var offset int64
	partial := false
	for i, pages := range d.Pages {
		h := p.First + int64(i)
		requested := h >= first && h <= last && p.Slots[i] != nil
		if d.Included[i] && p.Slots[i] == nil || !d.Included[i] && len(pages) != 0 {
			return out, errLookupMiss
		}
		if requested && !d.Included[i] {
			partial = true
		}
		for _, page := range pages {
			if err = ctx.Err(); err != nil {
				return out, err
			}
			if page.Count < 1 || page.Count > bLookupPageSize || page.Start != offset {
				return out, errLookupMiss
			}
			offset += int64(page.Count) * 32
			if offset > end {
				return out, errLookupMiss
			}
			if !requested {
				continue
			}
			out.Present = true
			if q.List {
				out.Rows[i] += page.Count
				continue
			}
			if target < page.First || target > page.Last {
				continue
			}
			out.digestPages++
			buf := make([]byte, page.Count*32)
			if _, err = f.ReadAt(buf, page.Start); err != nil {
				return out, err
			}
			if recipeStoreHash(buf) != page.Sum {
				return out, errLookupMiss
			}
			lo := sort.Search(page.Count, func(j int) bool { return bytes.Compare(buf[j*32:(j+1)*32], digest[:]) >= 0 })
			for j := lo; j < page.Count && bytes.Equal(buf[j*32:(j+1)*32], digest[:]); j++ {
				out.Rows[i]++
			}
		}
	}
	if offset != end {
		return out, errLookupMiss
	}
	if partial {
		out.reuse = &d
		return out, errLookupMiss
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if !q.List && !q.TXIO {
		bLookupPages.put(key, out)
	}
	return out, nil
}

func lookupPackCounts(ctx context.Context, s *bTrackStore, e bTrackEntry, p bTrackPackIndex, q bLookupQuery, first, last int64) (bLookupCounts, bool, error) {
	reader := bLookupReader{store: s, entry: e, pack: p}
	counts, err := reader.counts(ctx, []bLookupQuery{q}, first, last)
	if err != nil {
		return bLookupCounts{}, false, err
	}
	return counts[0], counts[0].built, nil
}

func (reader *bLookupReader) counts(ctx context.Context, queries []bLookupQuery, first, last int64) ([]bLookupCounts, error) {
	s, p := reader.store, reader.pack
	lock := &bLookupLocks[(s.stripe+p.First/bTrackPackHeights)%int64(len(bLookupLocks))]
	lock.Lock()
	defer lock.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stamp := bLookupDexStamp(s, p)
	out := make([]bLookupCounts, len(queries))
	var builds []*bLookupBuild
	var pending []int
	for i, q := range queries {
		path := lookupIndexPath(s, q, p.First)
		identity := indexDigest([]any{"lookup-v1", p.Checksum, q.Bottle, q.indexField(), q.TXIO, stamp})
		counts, err := lookupIndexCounts(ctx, path, identity, p, q, first, last)
		out[i] = counts
		if errors.Is(err, errLookupMiss) {
			builds = append(builds, &bLookupBuild{query: q, path: path, directory: bLookupDirectory{Identity: identity}, reuse: counts.reuse})
			pending = append(pending, i)
		} else if err != nil {
			return nil, err
		}
	}
	if len(builds) == 0 {
		return out, nil
	}
	err := reader.build(ctx, builds, first, last)
	if errors.Is(err, errLookupMiss) {
		// A damaged old sidecar cannot supply copied pages. Rebuild only
		// the requested window and discard all partial writer state.
		for _, b := range builds {
			*b = bLookupBuild{query: b.query, path: b.path, directory: bLookupDirectory{Identity: b.directory.Identity}}
		}
		err = reader.build(ctx, builds, first, last)
	}
	if err != nil {
		return nil, err
	}
	for n, i := range pending {
		b := builds[n]
		counts, err := lookupIndexCounts(ctx, b.path, b.directory.Identity, p, b.query, first, last)
		if err != nil {
			return nil, err
		}
		counts.built = true
		counts.digestPages += out[i].digestPages
		out[i] = counts
	}
	return out, nil
}
