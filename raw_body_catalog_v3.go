package main

// This catalog is sparse block storage membership, independent of a sequential
// indexing run. It contains only body identity, location and durability data.
// Hash shards are block-hash access, never transaction reverse indexes.
import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"

	"./internal/updateapply"
)

var errRawCatalogPruned = errors.New("Raw body membership was logically pruned")

// The file spelling identifies the slot size even when a sparse height
// shard begins with a hole. Never append a different stride to an old file.
// Existing shards stay writable. Newly created shards use compact rows.
const (
	rawLegacyMapBytes  = 128
	rawSegmentMapBytes = 100
	rawCompactSuffix   = ".c4.dat"
)

func rawCatalogPath(dir, stem string) string {
	legacy := filepath.Join(dir, stem+".dat")
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		return legacy
	}
	return filepath.Join(dir, stem+rawCompactSuffix)
}
func rawMapWidth(path string) int {
	if strings.HasSuffix(path, rawCompactSuffix) {
		return rawSegmentMapBytes
	}
	return rawLegacyMapBytes
}
func rawCatalogBase(name string) string {
	if stem, ok := strings.CutSuffix(name, rawCompactSuffix); ok {
		return stem + ".dat"
	}
	return name
}
func rawHeightShard(name string) (uint32, bool) {
	var shard uint32
	base := rawCatalogBase(name)
	_, err := fmt.Sscanf(base, "catalog%08d.dat", &shard)
	return shard, err == nil && base == fmt.Sprintf("catalog%08d.dat", shard)
}
func rawHashShard(name string) bool {
	base := rawCatalogBase(name)
	if len(base) != 10 || !strings.HasPrefix(base, "hash") || !strings.HasSuffix(base, ".dat") {
		return false
	}
	_, err := hex.DecodeString(base[4:6])
	return err == nil
}
func rawBodyCatalogHeightPath(root string, h int64) string {
	return rawCatalogPath(rawSegmentDir(root), fmt.Sprintf("catalog%08d", h/rawSegmentMapRows))
}
func rawBodyCatalogHashPath(root, hash string) string {
	return rawCatalogPath(rawSegmentDir(root), "hash"+hash[len(hash)-2:])
}
func encodeRawBodyCatalog(height int64, hash string, r *indexedRawBody, count uint64) ([]byte, error) {
	return encodeRawCatalogWidth(rawSegmentMapBytes, height, hash, r, count)
}
func encodeRawCatalogWidth(width int, height int64, hash string, r *indexedRawBody, count uint64) ([]byte, error) {
	if (width != rawSegmentMapBytes && width != rawLegacyMapBytes) || height < -1 || !validHash(hash) || r == nil || r.Segment == nil || count == 0 || count > 100000 {
		return nil, fmt.Errorf("invalid sparse Raw catalog row")
	}
	b := make([]byte, width)
	copy(b, "GWC4")
	if width == rawLegacyMapBytes {
		copy(b, "GWC3")
	}
	binary.LittleEndian.PutUint64(b[4:], uint64(height))
	h, _ := displayHashRaw(hash)
	copy(b[12:], h[:])
	binary.LittleEndian.PutUint32(b[44:], uint32(count))
	// The last 52 bytes are identical in both formats. V3 reserved 28
	// bytes after the transaction count. The checksum covers the entire row.
	tail := b[width-52:]
	binary.LittleEndian.PutUint32(tail, uint32(r.Segment.File))
	binary.LittleEndian.PutUint64(tail[4:], uint64(r.Segment.Offset))
	binary.LittleEndian.PutUint32(tail[12:], uint32(r.Bytes))
	sum, e := hex.DecodeString(r.SHA256)
	if e != nil || len(sum) != 32 {
		return nil, fmt.Errorf("invalid raw digest")
	}
	copy(tail[16:], sum)
	binary.LittleEndian.PutUint32(tail[48:], crc32.ChecksumIEEE(b[:width-4]))
	return b, nil
}

func decodeRawBodyCatalog(b []byte) (rawSegmentInventoryRow, bool) {
	var r rawSegmentInventoryRow
	if !(len(b) == rawSegmentMapBytes && string(b[:4]) == "GWC4" || len(b) == rawLegacyMapBytes && string(b[:4]) == "GWC3") {
		return r, false
	}
	tail := b[len(b)-52:]
	if binary.LittleEndian.Uint32(tail[48:]) != crc32.ChecksumIEEE(b[:len(b)-4]) {
		return r, false
	}
	r.Height = int64(binary.LittleEndian.Uint64(b[4:]))
	r.Hash = reverseHex(b[12:44])
	r.Count = uint64(binary.LittleEndian.Uint32(b[44:]))
	r.Location = rawSegmentLocation{File: binary.LittleEndian.Uint32(tail), Offset: int64(binary.LittleEndian.Uint64(tail[4:]))}
	r.Bytes = int64(binary.LittleEndian.Uint32(tail[12:]))
	r.SHA256 = hex.EncodeToString(tail[16:48])
	return r, r.Height >= -1 && r.Count > 0 && r.Count <= 100000 && r.Bytes >= 81 && r.Bytes <= rawSegmentBlockBytes && r.Location.Offset >= 0 && r.Location.Offset <= rawSegmentBytes-r.Bytes-rawSegmentFrameBytes
}

type rawCatalogHit uint8

const (
	rawCatalogMiss rawCatalogHit = iota
	rawCatalogByHeight
	rawCatalogByHash
)

func rawBodyCatalogRow(ctx context.Context, root string, target blockTarget) (rawSegmentInventoryRow, bool, error) {
	row, hit, err := lookupRawCatalog(ctx, root, target)
	return row, hit != rawCatalogMiss, err
}

// A hash hit identifies the bytes. Only the height directory publishes
// coverage. Report which one matched without looking up the same row twice.
func lookupRawCatalog(ctx context.Context, root string, target blockTarget) (rawSegmentInventoryRow, rawCatalogHit, error) {
	var zero rawSegmentInventoryRow
	if !validHash(target.HashDisplay) || target.Height < -1 {
		return zero, rawCatalogMiss, fmt.Errorf("invalid Raw body target")
	}
	check := func(r rawSegmentInventoryRow, ok bool) (rawSegmentInventoryRow, bool, error) {
		if !ok || r.Hash != target.HashDisplay || target.Height >= 0 && r.Height >= 0 && r.Height != target.Height {
			return zero, false, nil
		}
		pruned, e := rawSegmentPruned(ctx, root, r.Location)
		if e != nil || pruned {
			if e == nil {
				e = errRawCatalogPruned
			}
			return zero, false, e
		}
		return r, true, nil
	}
	if target.Height >= 0 {
		p := rawBodyCatalogHeightPath(root, target.Height)
		if e := updateapply.CheckPath(p); e != nil {
			return zero, rawCatalogMiss, e
		}
		f, e := os.Open(p)
		if e == nil {
			b := make([]byte, rawMapWidth(p))
			_, er := f.ReadAt(b, (target.Height%rawSegmentMapRows)*int64(len(b)))
			f.Close()
			if er == nil {
				r, ok := decodeRawBodyCatalog(b)
				ok = ok && r.Height == target.Height
				if row, found, er := check(r, ok); found {
					return row, rawCatalogByHeight, nil
				} else if er != nil && !errors.Is(er, errRawCatalogPruned) {
					return zero, rawCatalogMiss, er
				}
			}
		} else if !os.IsNotExist(e) {
			return zero, rawCatalogMiss, e
		}
	}
	p := rawBodyCatalogHashPath(root, target.HashDisplay)
	if e := updateapply.CheckPath(p); e != nil {
		return zero, rawCatalogMiss, e
	}
	f, e := os.Open(p)
	if os.IsNotExist(e) {
		return zero, rawCatalogMiss, nil
	}
	if e != nil {
		return zero, rawCatalogMiss, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return zero, rawCatalogMiss, e
	}
	if !st.Mode().IsRegular() || st.Size() > 32<<20 {
		return zero, rawCatalogMiss, fmt.Errorf("Raw hash-catalog shard exceeds its bounded read budget")
	}
	// A fresh height usually misses the entire shard. Read whole rows in
	// reverse batches and skip unrelated hashes before decoding. Only the
	// normal checksum, identity and pruning checks can accept a candidate.
	want, e := displayHashRaw(target.HashDisplay)
	if e != nil {
		return zero, rawCatalogMiss, e
	}
	width := rawMapWidth(p)
	step := int64(width)
	end := st.Size() / step * step // ignore a torn tail
	var buf [64 << 10]byte
	for end > 0 {
		if e = ctx.Err(); e != nil {
			return zero, rawCatalogMiss, e
		}
		start := max(int64(0), end-(int64(len(buf))/step)*step)
		chunk := buf[:end-start]
		if _, e = f.ReadAt(chunk, start); e != nil {
			return zero, rawCatalogMiss, e
		}
		for off := len(chunk) - width; off >= 0; off -= width {
			if e = ctx.Err(); e != nil {
				return zero, rawCatalogMiss, e
			}
			b := chunk[off : off+width]
			if !bytes.Equal(b[12:44], want[:]) {
				continue
			}
			if row, found, er := check(decodeRawBodyCatalog(b)); found {
				return row, rawCatalogByHash, nil
			} else if er != nil {
				return zero, rawCatalogMiss, er
			}
		}
		end = start
	}
	return zero, rawCatalogMiss, nil
}
func rawBodyCatalogReceipt(ctx context.Context, root string, target blockTarget) (*indexedRawBody, error) {
	row, found, e := rawBodyCatalogRow(ctx, root, target)
	if errors.Is(e, errRawCatalogPruned) {
		return nil, nil
	}
	if e != nil || !found {
		return nil, e
	}
	p := rawSegmentPath(root, row.Location.File)
	if e = updateapply.CheckPath(p); e != nil {
		return nil, e
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	header := make([]byte, 80)
	if _, e = io.ReadFull(io.NewSectionReader(f, row.Location.Offset+rawSegmentFrameBytes, 80), header); e != nil {
		return nil, e
	}
	hash := hash256(header)
	if reverseHex(hash[:]) != target.HashDisplay {
		return nil, fmt.Errorf("Raw catalog header identity differs")
	}
	return row.receipt(header), nil
}

func (row rawSegmentInventoryRow) receipt(header []byte) *indexedRawBody {
	loc := row.Location
	return &indexedRawBody{transactionCount: row.Count, Segment: &loc, Format: "gateway-segment-v3", SHA256: row.SHA256, Bytes: int(row.Bytes), Header: hex.EncodeToString(header)}
}
func rawBodyPublicationGuard(ctx context.Context, guard func() error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if guard != nil {
		return guard()
	}
	return nil
}
func writeRawBodyCatalogLocked(ctx context.Context, root string, v blockView, record *bitcoinIndexBlock, guard func() error) error {
	hashPath := rawBodyCatalogHashPath(root, v.Hash)
	width := int64(rawMapWidth(hashPath))
	row, e := encodeRawCatalogWidth(int(width), v.Height, v.Hash, record.RawBody, record.TransactionCount)
	if e != nil {
		return e
	}
	if e = updateapply.CheckPath(hashPath); e != nil {
		return e
	}
	f, e := os.OpenFile(hashPath, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || (st.Size()+width-1)/width*width+width > 32<<20 {
		f.Close()
		return fmt.Errorf("Raw hash-catalog writer budget reached")
	}
	off := (st.Size() + width - 1) / width * width
	if e = rawBodyPublicationGuard(ctx, guard); e != nil {
		f.Close()
		return e
	}
	if _, e = f.WriteAt(row, off); e == nil {
		e = f.Sync()
	}
	f.Close()
	if e != nil {
		return e
	}
	if v.Height < 0 {
		return nil
	}
	if e = writeRawBodyHeightLocked(ctx, root, v.Height, row, guard); e != nil {
		return e
	}
	rawCoveragePublished(root, v.Height, v.Hash, record.RawBody.Segment.File)
	return nil
}
func writeRawBodyHeightLocked(ctx context.Context, root string, height int64, row []byte, guard func() error) error {
	path := rawBodyCatalogHeightPath(root, height)
	width := int64(rawMapWidth(path))
	if len(row) != int(width) {
		// Hash and height shards rotate independently.
		r, ok := decodeRawBodyCatalog(row)
		if !ok || r.Height != height {
			return fmt.Errorf("invalid Raw directory conversion")
		}
		var err error
		row, err = encodeRawCatalogWidth(int(width), height, r.Hash, &indexedRawBody{Bytes: int(r.Bytes), Segment: &r.Location, SHA256: r.SHA256}, r.Count)
		if err != nil {
			return err
		}
	}
	if e := updateapply.CheckPath(path); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentMapRows*width {
		return fmt.Errorf("invalid Raw height-catalog file")
	}
	offset := (height % rawSegmentMapRows) * width
	old := make([]byte, width)
	if _, er := f.ReadAt(old, offset); er == nil && bytes.Equal(old, row) {
		return nil
	}
	if e = rawBodyPublicationGuard(ctx, guard); e != nil {
		return e
	}
	if _, e = f.WriteAt(row, offset); e != nil {
		return e
	}
	return f.Sync()
}

// guard is rechecked at catalog publication, after the segment is durable.
// A cancelled or disabled writer can leave an unadvertised tail, never Raw
// coverage. Callers must not infer that a generic run checkpoint advanced.
func retainVerifiedRawBlock(ctx context.Context, root string, v blockView, guard func() error, budgets ...*app) (*bitcoinIndexBlock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Own the bytes before checking the private receipt. Only this snapshot
	// may be retained. A decoded view without a receipt is independently
	// serialized and verified by exactVerifiedBlockPayload.
	if v.verifiedRawProof != nil {
		proof := *v.verifiedRawProof
		if proof.verifiedBlockIdentity != proof.original || proof.strippedBytes < 81 ||
			proof.strippedBytes > proof.Bytes || proof.Bytes > rawSegmentBlockBytes || proof.Bytes != len(v.verifiedRaw) {
			return nil, fmt.Errorf("verified raw block receipt changed")
		}
		v.verifiedRawProof = &proof
		v.verifiedRaw = bytes.Clone(v.verifiedRaw)
	}
	raw, proof, e := exactVerifiedBlockPayload(v)
	if e != nil {
		return nil, e
	}
	rawSegmentMu.Lock()
	defer rawSegmentMu.Unlock()
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	if guard != nil {
		if e = guard(); e != nil {
			return nil, e
		}
	}
	target := blockTarget{Height: v.Height, HashDisplay: v.Hash, ExpectedHeader: proof.Header[:]}
	if receipt, er := rawBodyCatalogReceipt(ctx, root, target); er == nil && receipt != nil && receipt.SHA256 == hex.EncodeToString(proof.SHA[:]) && receipt.Bytes == len(raw) && receipt.transactionCount == proof.Transactions {
		// Digest verification protects reuse without a second transaction parse.
		p := rawSegmentPath(root, receipt.Segment.File)
		if er = updateapply.CheckPath(p); er == nil {
			if f, er := os.Open(p); er == nil {
				got := make([]byte, rawSegmentFrameBytes+len(raw))
				_, er = f.ReadAt(got, receipt.Segment.Offset)
				f.Close()
				if er == nil && rawSegmentFrameMatches(got[:rawSegmentFrameBytes], target, receipt) && sameLogicalRaw(got, raw) {
					record := &bitcoinIndexBlock{BodySchema: 3, VerifierVersion: blockVerifierVersion, TransactionCount: proof.Transactions, RawBody: receipt}
					if v.Height >= 0 {
						if guard != nil {
							if e = guard(); e != nil {
								return nil, e
							}
						}
						row, er := encodeRawBodyCatalog(v.Height, v.Hash, receipt, proof.Transactions)
						if er != nil {
							return nil, er
						}
						var finish func(bool)
						if len(budgets) > 0 && budgets[0] != nil {
							finish, er = budgets[0].reserveRaw(ctx, v, 0, false)
							if er != nil {
								return nil, er
							}
						}
						er = writeRawBodyHeightLocked(ctx, root, v.Height, row, guard)
						if finish != nil {
							finish(er == nil)
						}
						if er != nil {
							return nil, er
						}
						rawCoveragePublished(root, v.Height, v.Hash, receipt.Segment.File)
					}
					return record, nil
				}
			}
		}
	}
	record, e := rawRetries.recover(ctx, root, target, raw, proof)
	if e != nil {
		return nil, e
	}
	committed := false
	if len(budgets) > 0 && budgets[0] != nil {
		bodyCost := int64(len(raw) + rawSegmentFrameBytes)
		if record != nil {
			bodyCost = 0
		}
		finish, err := budgets[0].reserveRaw(ctx, v, bodyCost, true)
		if err != nil {
			return nil, err
		}
		defer func() { finish(committed) }()
	}
	if record == nil {
		record, e = appendRawLayoutLocked(ctx, root, v, rawSegmentBytes, 0)
		if e != nil {
			// A failed readback or sync can still have left a complete frame.
			rawRetries = rawRetryWindow{}
			return nil, e
		}
	}
	defer func() {
		if !committed {
			rawRetries.remember(v.Hash, *record.RawBody.Segment)
		}
	}()
	if e = rawBodyPublicationGuard(ctx, guard); e != nil {
		return nil, e
	}
	if e = writeRawBodyCatalogLocked(ctx, root, v, record, guard); e != nil {
		return nil, e
	}
	committed = true
	notifyParcelEvidence079(root, "retained-raw")
	return record, nil
}

// rawCatalogCount reads just the verified archive's frame and count prefix.
// The catalogue binds height, hash and count at ingestion. This checks
// that binding and the body's extent, without claiming a fresh body audit.
func rawCatalogCount(ctx context.Context, root string, target blockTarget) (uint32, uint32, error) {
	rawSegmentSnapshotMu.RLock()
	defer rawSegmentSnapshotMu.RUnlock()
	row, ok, err := rawBodyCatalogRow(ctx, root, target)
	if errors.Is(err, errRawCatalogPruned) {
		return 0, 0, nil
	}
	if err != nil || !ok {
		return 0, 0, err
	}
	path := rawSegmentPath(root, row.Location.File)
	if err = updateapply.CheckPath(path); err != nil {
		return 0, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	var b [rawSegmentFrameBytes + 89]byte
	n := rawSegmentFrameBytes + min(89, int(row.Bytes))
	if _, err = f.ReadAt(b[:n], row.Location.Offset); err != nil {
		return 0, 0, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < row.Location.Offset+rawSegmentFrameBytes+row.Bytes ||
		!rawSegmentFrameMatches(b[:rawSegmentFrameBytes], target, &indexedRawBody{Bytes: int(row.Bytes)}) ||
		!bytes.Equal(b[rawSegmentFrameBytes:rawSegmentFrameBytes+80], target.ExpectedHeader) {
		return 0, 0, fmt.Errorf("block %d no longer matches its retained frame", target.Height)
	}
	reader := byteParser{b: b[rawSegmentFrameBytes+80 : n]}
	count, _, err := reader.varIntRaw()
	if err != nil || count != row.Count {
		return 0, 0, fmt.Errorf("block %d transaction count differs from the verified receipt", target.Height)
	}
	return uint32(count), uint32(row.Bytes), ctx.Err()
}
