package main

// Block DEX and Range DEX are profile-local pools of immutable field bytes.
// A track receipt owns the *meaning* (coordinates, column, filter, interval,
// producer revision, checkpoint and coverage). Sharing equal encoded values
// never asserts that two recipes, branches or intervals mean the same thing.
// We require the same height and block hash even for physical sharing.
//
// Each 32-height pack has a small discovery index. The track receipts contain
// their own authenticated extents, so reading an existing result never depends
// on another track's files or on the discovery index. Install shared bytes
// before publishing coverage. An interrupted publish can leave unreferenced
// bytes, reusable by later tracks, but cannot manufacture coverage.
import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"./internal/updateapply"
)

type bDexPage struct {
	Height int64          `json:"height"`
	Range  bool           `json:"range,omitempty"`
	Extent bTrackPackSlot `json:"extent"`
}

type bDexDirectory struct {
	Pages    []bDexPage `json:"pages"`
	Checksum string     `json:"checksum"`
}

type bDexReceipt struct {
	Pages  []bDexPage   `json:"pages"`
	Result bTrackResult `json:"result"`
}

// Version one pages use byte offsets. A GWC2 page uses column and row
// coordinates in the same 32-bit slot. The enclosing page hash binds its format.
const bColumnReceiptMagic = "GWR2"

type bDexCell struct {
	page int
	pos  uint32
}
type bDexWriter struct {
	pool     bTrackStore
	index    bDexDirectory
	current  bDexPage
	existing map[[32]byte]bDexCell
	columns  bColumns
	refs     map[int]int
}

// Always acquired inside the track lock. Profiles are single-process owned.
// An independent lock family avoids nesting track locks on matching stripes.
var bDexLocks [64]sync.RWMutex

func bDexLock(first int64) *sync.RWMutex { return &bDexLocks[(first/bTrackPackHeights)%64] }

func (s *bTrackStore) dexPool(isRange bool) bTrackStore {
	kind := "block-dex-v1"
	if isRange {
		kind = "range-dex-v1"
	}
	return bTrackStore{dir: filepath.Join(s.profileRoot, "recipe-workbench", kind), profileRoot: s.profileRoot}
}

const bDexIndexBytes = 8 << 20

func (s *bTrackStore) dexWriter(ctx context.Context, height int64, hash string, isRange bool) (*bDexWriter, error) {
	w := &bDexWriter{pool: s.dexPool(isRange), existing: make(map[[32]byte]bDexCell), refs: make(map[int]int)}
	first := bTrackFirst(height)
	raw, err := recipeStoreReadBounded(w.pool.groupPath(first, ".index"), bDexIndexBytes)
	if err == nil {
		if json.Unmarshal(raw, &w.index) != nil || indexDigest(w.index.Pages) != w.index.Checksum {
			return nil, fmt.Errorf("invalid DEX directory at %d", first)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var end int64
	for i, page := range w.index.Pages {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		ref := page.Extent
		if page.Range != isRange || page.Height < 0 || bTrackFirst(page.Height) != first || ref.Offset < end || ref.Length < 5 || ref.Length > bTrackResultMaxBytes || ref.Offset > math.MaxInt64-ref.Length || !recipeStoreHashValid(ref.Unit) || !recipeStoreHashValid(ref.BlockHash) {
			return nil, fmt.Errorf("invalid DEX extent at %d", first)
		}
		end = ref.Offset + ref.Length
		if page.Height != height || ref.BlockHash != hash {
			continue
		}
		data, err := w.pool.readSlot(ctx, first, &ref)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Do not make healthy tracks depend on damaged pages. A later repair
			// can reconstruct the original page or publish a smaller replacement.
			continue
		}
		if bytes.HasPrefix(data, []byte(bColumnMagic)) {
			if err = w.discoverColumns(ctx, data, i); err != nil {
				return nil, err
			}
			continue
		}
		for pos := 0; pos < len(data); {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			value, err := bDexValue(data, pos)
			if err != nil {
				return nil, err
			}
			w.existing[sha256.Sum256(value)] = bDexCell{i, uint32(pos)}
			pos += 4 + len(value)
		}
	}
	// Never overwrite an existing pack tail if the discovery index was lost.
	path := w.pool.groupPath(first, ".pack")
	if err = updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	if info, err := os.Stat(path); err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid DEX data file")
		}
		end = max(end, info.Size())
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	w.current = bDexPage{Height: height, Range: isRange, Extent: bTrackPackSlot{BlockHash: hash, Offset: end}}
	return w, nil
}

func bDexValue(data []byte, pos int) (json.RawMessage, error) {
	if pos < 0 || pos > len(data)-4 {
		return nil, fmt.Errorf("invalid DEX value offset")
	}
	n := int(binary.LittleEndian.Uint32(data[pos:]))
	if n < 1 || n > len(data)-pos-4 {
		return nil, fmt.Errorf("invalid DEX value length")
	}
	return data[pos+4 : pos+4+n], nil
}

func (w *bDexWriter) put(r *bDexReceipt, field string, raw []byte) (uint64, error) {
	key := sha256.Sum256(raw)
	cell, exists := w.existing[key]
	if !exists {
		pos, err := w.columns.add(field, raw)
		if err != nil {
			return 0, err
		}
		cell = bDexCell{len(w.index.Pages), pos}
		w.existing[key] = cell
	}
	id, ok := w.refs[cell.page]
	if !ok {
		id = len(r.Pages)
		w.refs[cell.page] = id
		page := w.current
		if cell.page < len(w.index.Pages) {
			page = w.index.Pages[cell.page]
		}
		r.Pages = append(r.Pages, page)
	}
	return uint64(id)<<32 | uint64(cell.pos), nil
}

func (w *bDexWriter) commit(ctx context.Context, r *bDexReceipt, repair bool) error {
	if w == nil || len(w.columns.list) == 0 {
		return nil
	}
	pending := w.columns.encode()
	page := w.current
	first := bTrackFirst(page.Height)
	ref := &page.Extent
	ref.Length = int64(len(pending))
	ref.Unit = recipeStoreHash(pending)
	id := w.refs[len(w.index.Pages)]
	if repair {
		for _, old := range w.index.Pages {
			if old.Height == page.Height && old.Extent.BlockHash == ref.BlockHash && old.Extent.Unit == ref.Unit && old.Extent.Length == ref.Length {
				r.Pages[id] = old
				return w.pool.writeSlot(ctx, first, old.Extent.Offset, pending, false)
			}
		}
	}
	if ref.Offset > math.MaxInt64-ref.Length {
		return fmt.Errorf("DEX pack is too large")
	}
	r.Pages[id] = page
	w.index.Pages = append(w.index.Pages, page)
	w.index.Checksum = indexDigest(w.index.Pages)
	data, err := json.Marshal(w.index)
	if err != nil {
		return err
	}
	if len(data) > bDexIndexBytes {
		return fmt.Errorf("DEX directory exceeds byte budget")
	}
	if err = updateapply.CheckPath(w.pool.dir); err != nil {
		return err
	}
	if err = os.MkdirAll(w.pool.dir, 0700); err != nil {
		return err
	}
	if err = syncDirectory(filepath.Dir(w.pool.dir)); err != nil {
		return err
	}
	if err = w.pool.writeSlot(ctx, first, ref.Offset, pending, false); err != nil {
		return err
	}
	path := w.pool.groupPath(first, ".index")
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	return atomicWriteBytes(path, data)
}

// Only canonical Workbench output uses the new encoding. Every older slot,
// generic store payload and checked-empty block still has its original format.
func (s *bTrackStore) prepareResult(ctx context.Context, height int64, hash string, payload json.RawMessage, repair bool) ([]byte, string, error) {
	var rec bDexReceipt
	r := &rec.Result
	if len(payload) == 0 || payload[0] != '{' || json.Unmarshal(payload, r) != nil || r.Height != height || r.Hash != hash || r.Index != s.trackID || r.Revision != s.revision || len(r.Rows) == 0 {
		return payload, "", nil
	}
	if check, err := json.Marshal(r); err != nil || !bytes.Equal(check, payload) {
		return payload, "", nil
	}
	lock := bDexLock(bTrackFirst(height))
	lock.Lock()
	defer lock.Unlock()
	var block, period *bDexWriter
	put := func(field string, raw []byte, isRange bool) (uint64, error) {
		dest := &block
		if isRange {
			dest = &period
		}
		if *dest == nil {
			w, err := s.dexWriter(ctx, height, hash, isRange)
			if err != nil {
				return 0, err
			}
			*dest = w
		}
		return (*dest).put(&rec, field, raw)
	}
	for i, t := range r.Transactions {
		ref, err := put("txid", []byte(strconv.Quote(t.ID)), false)
		if err != nil {
			return nil, "", err
		}
		r.Transactions[i].ID = strconv.FormatUint(ref, 10)
	}
	keys := make([]string, 0, len(r.Schema))
	for _, row := range r.Rows {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		fields := row.Fields
		interval := r.Kind == "alchemy" && (string(fields["group"]) == `"interval"` || string(fields["group"]) == `"running"`)
		keys = keys[:0]
		for k := range fields {
			// Names are local aliases, not shared data. Coordinates keep the
			// original Bitcoin positions even when a recipe selects just one row.
			if string(fields[k]) == "null" || r.Kind == "alchemy" && k != "value" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			name := k
			if r.Kind == "alchemy" {
				name = string(fields["bottle"])
			}
			ref, err := put(name, fields[k], interval)
			if err != nil {
				return nil, "", err
			}
			fields[k] = strconv.AppendUint(nil, ref, 10)
		}
	}
	// The actual checkpoint values remain part of the logical unit. Store
	// their physical bytes once alongside the aggregate that produced them.
	if r.Kind == "alchemy" && r.Checkpoint != nil {
		keys = keys[:0]
		for k := range r.Checkpoint.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ref, err := put(k, strconv.AppendUint(nil, r.Checkpoint.Values[k], 10), true)
			if err != nil {
				return nil, "", err
			}
			r.Checkpoint.Values[k] = ref
		}
	}
	if len(rec.Pages) == 0 {
		return payload, "", nil
	}
	for _, w := range []*bDexWriter{block, period} {
		if err := w.commit(ctx, &rec, repair); err != nil {
			return nil, "", err
		}
	}
	// Compress only receipt metadata. DEX values remain individually
	// addressable, and cooking a new receipt never changes the logical digest.
	var buf bytes.Buffer
	z, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		return nil, "", err
	}
	columns, err := bEncodeColumnReceipt(&rec)
	if err != nil {
		return nil, "", err
	}
	if _, err = z.Write([]byte(bColumnReceiptMagic)); err != nil {
		return nil, "", err
	}
	if _, err = z.Write(columns); err != nil {
		return nil, "", err
	}
	if err = z.Close(); err != nil {
		return nil, "", err
	}
	if buf.Len() > bTrackResultMaxBytes {
		return nil, "", fmt.Errorf("DEX receipt exceeds byte budget")
	}
	return buf.Bytes(), recipeStoreHash(buf.Bytes()), nil
}

// A committed manifest references this recipe's own result pack. Report a
// failure separately from missing shared fields or an unchecked height.
func bResultPackError(height int64, err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	state := "unreadable"
	switch {
	case errors.Is(err, os.ErrNotExist):
		state = "missing"
	case errors.Is(err, errBTrackExtent), errors.Is(err, errBTrackChecksum), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		state = "damaged"
	}
	return fmt.Errorf("saved result pack at height %d is %s (track-results-v1). Check the index drive and the matching recipe backup", height, state)
}

func (s *bTrackStore) readResult(ctx context.Context, height int64, slot *bTrackPackSlot) (json.RawMessage, error) {
	return s.readVerifiedResult(ctx, height, slot, nil)
}

// A caller inspecting rows can reuse the verified projection in this request.
// Never return the decoded rows until the full logical unit has been checked.
func (s *bTrackStore) readVerifiedResult(ctx context.Context, height int64, slot *bTrackPackSlot, decoded *bTrackResult) (json.RawMessage, error) {
	first := bTrackFirst(height)
	if slot.Receipt == "" {
		data, err := s.readSlot(ctx, first, slot)
		if err == nil && decoded != nil {
			err = json.Unmarshal(data, decoded)
		}
		return data, bResultPackError(height, err)
	}
	meta := *slot
	meta.Unit = meta.Receipt
	raw, err := s.readSlot(ctx, first, &meta)
	if err != nil {
		return nil, bResultPackError(height, err)
	}
	z := flate.NewReader(bytes.NewReader(raw))
	defer z.Close()
	var rec bDexReceipt
	metadata, err := io.ReadAll(io.LimitReader(z, 2*bTrackResultMaxBytes+1))
	if err != nil || len(metadata) > 2*bTrackResultMaxBytes {
		return nil, fmt.Errorf("invalid DEX receipt size or compression")
	}
	if bytes.HasPrefix(metadata, []byte(bColumnReceiptMagic)) {
		err = bDecodeColumnReceipt(metadata[len(bColumnReceiptMagic):], &rec)
	} else {
		err = json.Unmarshal(metadata, &rec)
	}
	if err != nil {
		return nil, err
	}
	r := &rec.Result
	if r.Height != height || r.Hash != slot.BlockHash || r.Index != s.trackID || r.Revision != s.revision {
		return nil, fmt.Errorf("wrong DEX projection")
	}
	lock := bDexLock(first)
	lock.RLock()
	defer lock.RUnlock()
	// A narrow track may pick a single field from each of several large
	// producers. Read one verified page at a time and keep only selected
	// values, so those other producers' blocks never accumulate in memory.
	wanted := make([]map[uint32]json.RawMessage, len(rec.Pages))
	if err = rec.visit(ctx, func(ref uint64) (json.RawMessage, error) {
		i := ref >> 32
		if i >= uint64(len(wanted)) {
			return nil, fmt.Errorf("invalid DEX page reference")
		}
		if wanted[i] == nil {
			wanted[i] = make(map[uint32]json.RawMessage)
		}
		wanted[i][uint32(ref)] = nil
		return nil, nil
	}); err != nil {
		return nil, err
	}
	budget := bTrackResultMaxBytes
	for i, page := range rec.Pages {
		ref := page.Extent
		if len(wanted[i]) == 0 || page.Height != height || ref.BlockHash != slot.BlockHash || ref.Length < 5 || ref.Length > bTrackResultMaxBytes || ref.Offset < 0 || ref.Offset > math.MaxInt64-ref.Length {
			return nil, fmt.Errorf("invalid DEX reference")
		}
		pool := s.dexPool(page.Range)
		data, err := pool.readSlot(ctx, first, &ref)
		if err != nil {
			return nil, bDexReadError(page, err)
		}
		var cols []bColumn
		if bytes.HasPrefix(data, []byte(bColumnMagic)) {
			cols, err = bOpenColumns(data)
			if err != nil {
				return nil, page.problem("damaged")
			}
		}
		for pos := range wanted[i] {
			var value json.RawMessage
			if cols != nil {
				n := pos >> bColumnBits
				if int(n) >= len(cols) {
					return nil, page.problem("damaged")
				}
				value, err = cols[n].value(pos&(bColumnRows-1), budget)
			} else {
				value, err = bDexValue(data, int(pos))
			}
			if err != nil {
				return nil, page.problem("damaged")
			}
			budget -= len(value)
			if budget < 0 {
				return nil, fmt.Errorf("DEX values exceed byte budget")
			}
			wanted[i][pos] = bytes.Clone(value)
		}
	}
	budget = bTrackResultMaxBytes
	if err = rec.visit(ctx, func(ref uint64) (json.RawMessage, error) {
		value := wanted[ref>>32][uint32(ref)]
		budget -= len(value)
		if budget < 0 {
			return nil, fmt.Errorf("DEX output exceeds byte budget")
		}
		return value, nil
	}); err != nil {
		return nil, err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if len(data) > bTrackResultMaxBytes || recipeStoreHash(data) != slot.Unit {
		return nil, fmt.Errorf("Workbench DEX result checksum mismatch")
	}
	if decoded != nil && ctx.Err() == nil {
		*decoded = *r
	}
	return data, ctx.Err()
}

// Returning nil from get visits the references without changing them.
func (rec *bDexReceipt) visit(ctx context.Context, get func(uint64) (json.RawMessage, error)) error {
	r := &rec.Result
	for i, t := range r.Transactions {
		ref, err := strconv.ParseUint(t.ID, 10, 64)
		if err != nil {
			return err
		}
		value, err := get(ref)
		if err != nil {
			return err
		}
		if value == nil {
			continue
		}
		if err = json.Unmarshal(value, &r.Transactions[i].ID); err != nil {
			return err
		}
	}
	for _, row := range r.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		for k, x := range row.Fields {
			if string(x) == "null" || r.Kind == "alchemy" && k != "value" {
				continue
			}
			ref, err := strconv.ParseUint(string(x), 10, 64)
			if err != nil {
				return err
			}
			value, err := get(ref)
			if err != nil {
				return err
			}
			if value != nil {
				row.Fields[k] = value
			}
		}
	}
	if r.Kind == "alchemy" && r.Checkpoint != nil {
		for k, ref := range r.Checkpoint.Values {
			value, err := get(ref)
			if err != nil {
				return err
			}
			if value == nil {
				continue
			}
			if r.Checkpoint.Values[k], err = strconv.ParseUint(string(value), 10, 64); err != nil {
				return err
			}
		}
	}
	return nil
}
