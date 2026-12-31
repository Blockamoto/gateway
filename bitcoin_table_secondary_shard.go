package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type secondaryEntry struct {
	Key string
	Row uint32
}

type secondaryShard struct {
	Digest string `json:"digest"`
	Count  uint32 `json:"count"`
	Bytes  int64  `json:"bytes"`
}

type secondarySeek struct {
	Lower, Upper                  string
	LowerOpen, UpperOpen, Reverse bool
	After                         *secondaryEntry
}

// The catalogue digest authenticates the entire directory: magic/version,
// field + source binding, entry count, key byte count and the ordered SHA-256
// of each data page. Data starts with one (row, key end) pair per entry,
// followed by concatenated key bytes. All integers are little-endian uint32.
// Offsets are relative to the key area. No original row values are stored.
const (
	secondaryShardMagic   = "GTIDX001"
	secondaryShardHeader  = 8 + sha256.Size + 8
	secondaryPageBytes    = 32 << 10
	secondaryMaxKeyBytes  = 1 << 20
	secondaryMaxKeysBytes = 128 << 20
)

var errSecondaryShard = errors.New("invalid or damaged index shard")

func secondaryShardHash(s string) bool {
	if len(s) != 2*sha256.Size || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func secondaryShardPath(dir, digest string) string {
	if !secondaryShardHash(digest) {
		return ""
	}
	return filepath.Join(dir, digest+".idx")
}

func secondaryDirectorySize(dataBytes int) int {
	return secondaryShardHeader + (dataBytes+secondaryPageBytes-1)/secondaryPageBytes*sha256.Size
}

func secondaryEntryOrder(a, b secondaryEntry) int {
	if c := strings.Compare(a.Key, b.Key); c != 0 {
		return c
	}
	return cmp.Compare(a.Row, b.Row)
}

// Sort a permutation, leaving the caller's primary order intact. A cheap
// first pass in row order also detects repeated ordinals for different keys.
func secondaryShardOrder(ctx context.Context, entries []secondaryEntry) ([]uint32, int, error) {
	if len(entries) > secondaryMaxKeysBytes {
		return nil, 0, fmt.Errorf("too many index entries")
	}
	order := make([]uint32, len(entries))
	total := 0
	for i, entry := range entries {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if len(entry.Key) == 0 || len(entry.Key) > secondaryMaxKeyBytes {
			return nil, 0, fmt.Errorf("index keys must contain 1 to %d bytes", secondaryMaxKeyBytes)
		}
		total += len(entry.Key)
		if total > secondaryMaxKeysBytes {
			return nil, 0, fmt.Errorf("index keys exceed 128 MiB in one chunk")
		}
		order[i] = uint32(i)
	}
	slices.SortFunc(order, func(a, b uint32) int { return cmp.Compare(entries[a].Row, entries[b].Row) })
	for i, j := range order {
		if i > 0 && entries[j].Row == entries[order[i-1]].Row {
			return nil, 0, fmt.Errorf("duplicate index row %d", entries[j].Row)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	slices.SortFunc(order, func(a, b uint32) int { return secondaryEntryOrder(entries[a], entries[b]) })
	return order, total, ctx.Err()
}

func writeSecondaryShard(ctx context.Context, dir, binding string, entries []secondaryEntry, pins ...tableStorePin) (secondaryShard, error) {
	var zero secondaryShard
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !secondaryShardHash(binding) {
		return zero, fmt.Errorf("invalid index binding")
	}
	order, keyBytes, err := secondaryShardOrder(ctx, entries)
	if err != nil {
		return zero, err
	}
	var ticket indexTicket
	var delta int64
	if len(pins) > 0 {
		size := len(order)*8 + keyBytes
		ticket, err = pins[0].app.reserveIndex(ctx, pins[0].path, int64(size+secondaryDirectorySize(size)), 0)
		if err != nil {
			return zero, err
		}
		defer func() { ticket.finish(delta) }()
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(dir, 0700); err != nil {
			return zero, err
		}
		if err = syncDirectory(filepath.Dir(dir)); err != nil {
			return zero, err
		}
		info, err = os.Lstat(dir)
	}
	if err != nil {
		return zero, err
	}
	if !info.IsDir() {
		return zero, fmt.Errorf("unsafe index directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	name := ".gateway-" + rand.Text() + ".tmp"
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return zero, err
	}
	defer root.Remove(name)
	shard, err := encodeSecondaryShard(ctx, file, binding, entries, order, keyBytes)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return zero, err
	}
	if current, err := os.Lstat(dir); err != nil || !os.SameFile(current, info) {
		return zero, fmt.Errorf("index directory changed while saving")
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	// Even a file under the expected digest can have a damaged data page.
	// Publish the complete deterministic replacement on an explicit rebuild.
	before := existingSize(secondaryShardPath(dir, shard.Digest))
	if err = root.Rename(name, filepath.Base(secondaryShardPath(dir, shard.Digest))); err != nil {
		return zero, err
	}
	// The file now exists even if the directory sync fails. Its caller needs
	// the digest to clean up an unpublished batch safely.
	delta = shard.Bytes - before
	return shard, syncDirectory(dir)
}

func encodeSecondaryShard(ctx context.Context, file *os.File, binding string, entries []secondaryEntry, order []uint32, keyBytes int) (secondaryShard, error) {
	if _, err := file.Seek(int64(secondaryDirectorySize(8*len(order)+keyBytes)), io.SeekStart); err != nil {
		return secondaryShard{}, err
	}
	meta, err := encodeSecondaryPages(ctx, file, binding, entries, order, keyBytes)
	if err != nil {
		return secondaryShard{}, err
	}
	if _, err = file.WriteAt(meta, 0); err != nil {
		return secondaryShard{}, err
	}
	sum := sha256.Sum256(meta)
	return secondaryShard{Digest: hex.EncodeToString(sum[:]), Count: uint32(len(order)), Bytes: int64(len(meta) + 8*len(order) + keyBytes)}, ctx.Err()
}
func encodeSecondaryPages(ctx context.Context, file io.Writer, binding string, entries []secondaryEntry, order []uint32, keyBytes int) ([]byte, error) {
	size := len(order)*8 + keyBytes
	metaSize := secondaryDirectorySize(size)
	meta := make([]byte, secondaryShardHeader, metaSize)
	copy(meta, secondaryShardMagic)
	raw, _ := hex.DecodeString(binding)
	copy(meta[len(secondaryShardMagic):], raw)
	binary.LittleEndian.PutUint32(meta[secondaryShardHeader-8:], uint32(len(order)))
	binary.LittleEndian.PutUint32(meta[secondaryShardHeader-4:], uint32(keyBytes))
	page := make([]byte, 0, secondaryPageBytes)
	flush := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		hash := sha256.Sum256(page)
		meta = append(meta, hash[:]...)
		_, err := file.Write(page)
		page = page[:0]
		return err
	}
	var end uint32
	for _, i := range order {
		end += uint32(len(entries[i].Key))
		page = binary.LittleEndian.AppendUint32(page, entries[i].Row)
		page = binary.LittleEndian.AppendUint32(page, end)
		if len(page) == secondaryPageBytes {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}
	for _, i := range order {
		for key := entries[i].Key; len(key) > 0; {
			n := min(len(key), secondaryPageBytes-len(page))
			page = append(page, key[:n]...)
			key = key[n:]
			if len(page) == secondaryPageBytes {
				if err := flush(); err != nil {
					return nil, err
				}
			}
		}
	}
	if len(page) > 0 {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return meta, ctx.Err()
}

type secondaryShardPage struct {
	index int
	buf   []byte
}

type secondaryShardReader struct {
	file        io.ReaderAt
	meta        []byte
	count, size int
	rows, keys  secondaryShardPage
}

func openSecondaryShard(file io.ReaderAt, binding string, shard secondaryShard) (*secondaryShardReader, error) {
	var header [secondaryShardHeader]byte
	if _, err := file.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	count := binary.LittleEndian.Uint32(header[secondaryShardHeader-8:])
	keyBytes := binary.LittleEndian.Uint32(header[secondaryShardHeader-4:])
	if string(header[:len(secondaryShardMagic)]) != secondaryShardMagic ||
		hex.EncodeToString(header[len(secondaryShardMagic):secondaryShardHeader-8]) != binding ||
		count != shard.Count || keyBytes < count || keyBytes > secondaryMaxKeysBytes ||
		uint64(keyBytes) > uint64(count)*secondaryMaxKeyBytes {
		return nil, errSecondaryShard
	}
	// Even on 32-bit hosts, a nonempty key per entry bounds the table
	// and key area together to at most 9 * 128 MiB.
	size := 8*int(count) + int(keyBytes)
	n := secondaryDirectorySize(size)
	if int64(n+size) != shard.Bytes {
		return nil, errSecondaryShard
	}
	meta := make([]byte, n)
	copy(meta, header[:])
	if n > len(header) {
		if _, err := file.ReadAt(meta[len(header):], int64(len(header))); err != nil {
			return nil, err
		}
	}
	hash := sha256.Sum256(meta)
	if hex.EncodeToString(hash[:]) != shard.Digest {
		return nil, errSecondaryShard
	}
	return &secondaryShardReader{file: file, meta: meta, count: int(count), size: size}, nil
}

// Keep one page for ordinals and one for keys. A cursor need not read the
// intervening pages or keep earlier pages in memory on a broad scan.
func (r *secondaryShardReader) page(ctx context.Context, cache *secondaryShardPage, offset int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	idx := offset / secondaryPageBytes
	if cache == &r.keys && r.rows.buf != nil && r.rows.index == idx {
		// Small shards and the boundary between the two areas share a page.
		return r.rows.buf[offset%secondaryPageBytes:], nil
	}
	if cache.buf == nil || cache.index != idx {
		cache.index = -1
		start := idx * secondaryPageBytes
		n := min(secondaryPageBytes, r.size-start)
		if cap(cache.buf) < n {
			cache.buf = make([]byte, n)
		}
		cache.buf = cache.buf[:n]
		if _, err := r.file.ReadAt(cache.buf, int64(len(r.meta)+start)); err != nil {
			return nil, err
		}
		pos := secondaryShardHeader + idx*sha256.Size
		if sha256.Sum256(cache.buf) != [sha256.Size]byte(r.meta[pos:pos+sha256.Size]) {
			return nil, errSecondaryShard
		}
		cache.index = idx
	}
	return cache.buf[offset%secondaryPageBytes:], nil
}

func (r *secondaryShardReader) entry(ctx context.Context, i int) (secondaryEntry, error) {
	var result secondaryEntry
	var start uint32
	if i > 0 {
		prev, err := r.page(ctx, &r.rows, i*8-4)
		if err != nil {
			return result, err
		}
		start = binary.LittleEndian.Uint32(prev)
	}
	pair, err := r.page(ctx, &r.rows, i*8)
	if err != nil {
		return result, err
	}
	end := binary.LittleEndian.Uint32(pair[4:])
	keyBytes := uint32(r.size - 8*r.count)
	if end <= start || end-start > secondaryMaxKeyBytes || end > keyBytes || i == r.count-1 && end != keyBytes {
		return result, errSecondaryShard
	}
	result.Row = binary.LittleEndian.Uint32(pair)
	var key strings.Builder
	key.Grow(int(end - start))
	for start < end {
		part, err := r.page(ctx, &r.keys, 8*r.count+int(start))
		if err != nil {
			return secondaryEntry{}, err
		}
		n := min(len(part), int(end-start))
		key.Write(part[:n])
		start += uint32(n)
	}
	result.Key = key.String()
	return result, nil
}

func (s secondarySeek) below(key string) bool {
	return s.Lower != "" && (key < s.Lower || s.LowerOpen && key == s.Lower)
}

func (s secondarySeek) above(key string) bool {
	return s.Upper != "" && (key > s.Upper || s.UpperOpen && key == s.Upper)
}

func (s secondarySeek) skip(e secondaryEntry) bool {
	if s.After != nil {
		c := secondaryEntryOrder(e, *s.After)
		if s.Reverse && c >= 0 || !s.Reverse && c <= 0 {
			return true
		}
	}
	if s.Reverse {
		return s.above(e.Key)
	}
	return s.below(e.Key)
}

func (r *secondaryShardReader) seek(ctx context.Context, seek secondarySeek, limit int) ([]secondaryEntry, error) {
	if limit == 0 {
		return []secondaryEntry{}, ctx.Err()
	}
	// Search in the requested order so that both key and row reverse.
	at := func(i int) (secondaryEntry, error) {
		if seek.Reverse {
			i = r.count - 1 - i
		}
		return r.entry(ctx, i)
	}
	lo, hi := 0, r.count
	if seek.After != nil || seek.Reverse && seek.Upper != "" || !seek.Reverse && seek.Lower != "" {
		for lo < hi {
			mid := (lo + hi) / 2
			e, err := at(mid)
			if err != nil {
				return nil, err
			}
			if seek.skip(e) {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
	}
	out := make([]secondaryEntry, 0, min(limit, r.count-lo, 1024))
	for i := lo; i < r.count && len(out) < limit; i++ {
		e, err := at(i)
		if err != nil {
			return nil, err
		}
		if seek.below(e.Key) || seek.above(e.Key) {
			break
		}
		out = append(out, e)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Count the whole selection independently of the page cursor, without
// walking every matching row. A duplicate key can span many pages.
func (r *secondaryShardReader) rangeCount(ctx context.Context, bounds secondarySeek) (int, error) {
	edge := func(lo int, upper bool) (int, error) {
		hi := r.count
		for lo < hi {
			mid := lo + (hi-lo)/2
			item, err := r.entry(ctx, mid)
			if err != nil {
				return 0, err
			}
			skip := bounds.below(item.Key)
			if upper {
				skip = !bounds.above(item.Key)
			}
			if skip {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo, nil
	}
	first, last := 0, r.count
	var err error
	if bounds.Lower != "" {
		if first, err = edge(0, false); err != nil {
			return 0, err
		}
	}
	if bounds.Upper != "" {
		if last, err = edge(first, true); err != nil {
			return 0, err
		}
	}
	return last - first, ctx.Err()
}

func readSecondaryShard(ctx context.Context, dir, binding string, shard secondaryShard, seek secondarySeek, limit int, stores ...keyStore) ([]secondaryEntry, error) {
	return readSecondaryPage(ctx, dir, binding, shard, seek, limit, secondarySeek{}, nil, stores...)
}

func readSecondaryPage(ctx context.Context, dir, binding string, shard secondaryShard, seek secondarySeek, limit int, bounds secondarySeek, total *int64, stores ...keyStore) ([]secondaryEntry, error) {
	if limit < 0 {
		return nil, errSecondaryShard
	}
	var result []secondaryEntry
	err := withSecondaryShard(ctx, dir, binding, shard, func(reader *secondaryShardReader) error {
		if total != nil {
			n, err := reader.rangeCount(ctx, bounds)
			if err != nil {
				return err
			}
			*total += int64(n)
		}
		var err error
		result, err = reader.seek(ctx, seek, limit)
		return err
	}, stores...)
	return result, err
}

// Keep the validated file handle and page cache through a bounded traversal.
func withSecondaryShard(ctx context.Context, dir, binding string, shard secondaryShard, visit func(*secondaryShardReader) error, stores ...keyStore) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(stores) > 0 && stores[0].p.packedKeys(stores[0].m.Source) {
		return stores[0].read(ctx, binding, shard, visit)
	}
	path := secondaryShardPath(dir, shard.Digest)
	if path == "" || !secondaryShardHash(binding) {
		return errSecondaryShard
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != shard.Bytes {
		return errSecondaryShard
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(opened, info) || opened.Size() != shard.Bytes {
		return errSecondaryShard
	}
	reader, err := openSecondaryShard(file, binding, shard)
	if err != nil {
		return err
	}
	return visit(reader)
}
