package main

// Ordered Table state. A rule selects keys and payloads. This layer owns
// first-touch undo, current membership, retention and checkpoint boundaries.
// Immutable history is a separate projection. A retirement here cannot erase
// a sibling column, locator, or block. Keys are fixed width per result.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"slices"

	"./internal/leveldb"
	"./internal/leveldb/opt"
)

const stateBatchLimit = 128 << 20
const maxStateUndo = 4096
const zeroHashDisplay = "0000000000000000000000000000000000000000000000000000000000000000"

var errStateData = errors.New("current state or its recovery log is damaged. Preserve the index and review a rebuild")
var errStateBranch = errors.New("the selected chain has changed beyond the saved undo window. Preserve the index and review a rebuild from genesis")
var errStateChanged = errors.New("the saved state changed. Review the selection again")
var stateHeadKey = []byte("head")

// Every new key needs an absence check. These effectively random probes
// across overlapping key ranges do not identify reusable read hotspots.
// Reserve the block cache for table indexes and Bloom filters. Filling it
// with one-off data pages displaces the metadata needed by every probe.
// This reader still verifies checksums and uses existing cached pages.
var stateIngestRead = &opt.ReadOptions{NoSeekCompaction: true, DontFillCache: true}

// Frames contains one base plus at most Depth reversible changes. The first
// frame is never itself undone. No funding transaction is needed for a rewind.
type statePolicy struct {
	ID       string
	KeyBytes int
	Depth    int
	Amounts  bool
	Scripts  bool
}
type stateFrame struct {
	Height  int64
	Hash    string
	Rows    uint64
	Total   uint64
	Receipt string
}
type stateHead struct {
	Schema       int
	Network      string
	Policy       statePolicy
	Frames       []stateFrame
	Revision     string
	logicalBytes int64 // Scoped key plus value bytes. Excluded from the chain receipt.
}

func (h stateHead) tip() stateFrame {
	if len(h.Frames) == 0 {
		return stateFrame{Height: -1}
	}
	return h.Frames[len(h.Frames)-1]
}
func (h stateHead) digest() string { h.Revision = ""; return indexDigest(h) }
func (h stateHead) valid() bool {
	if h.Network != "mainnet" || h.Schema != 1 || h.Policy.ID == "" || h.Policy.KeyBytes < 8 || h.Policy.KeyBytes > 256 || h.Policy.Depth < 0 || h.Policy.Depth > maxStateUndo || len(h.Frames) < 1 || len(h.Frames) > h.Policy.Depth+1 || h.Revision != h.digest() {
		return false
	}
	for i, f := range h.Frames {
		if f.Height < 0 || f.Height > 1<<31-1 || !recipeStoreHashValid(f.Hash) || !recipeStoreHashValid(f.Receipt) ||
			f.Height == 0 && f.Hash != genesisHashDisplay || i > 0 && h.Frames[i-1].Height+1 != f.Height || !h.Policy.Amounts && f.Total != 0 {
			return false
		}
	}
	return true
}

type stateReader interface {
	Get([]byte, *opt.ReadOptions) ([]byte, error)
}

func readStateHead(db stateCursorReader) (h stateHead, err error) {
	raw, err := db.Get(stateHeadKey, nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		// A brand new set is empty. Other rows without an anchor must
		// never become the starting state of a fresh genesis scan.
		it := db.NewIterator(nil, nil)
		defer it.Release()
		if it.First() || it.Error() != nil {
			return stateHead{}, errStateData
		}
		return stateHead{}, nil
	}
	if err != nil {
		return h, err
	}
	return loadStateFrames(db, raw)
}

func undoKey(height int64) []byte { return binary.BigEndian.AppendUint32([]byte{'u'}, uint32(height)) }

// Changes from earlier blocks in the same uncommitted batch are visible to
// the next block. Nothing reaches readers until all rows and the new head
// are in a single synchronous write. nil means remove, never the amount zero.
type stateBatch struct {
	history    map[string][]byte
	source     *transactionReader
	amounts    map[string]uint64 // pending outputs only; never journalled
	program    *indexProgram
	base       stateReader
	start      string
	head       stateHead
	prior      []stateFrame
	dirty      map[string]stateEdit
	logs       map[int64][]byte
	charge     int64
	valueDelta int64
	pending    *stateTransition
}

// An outpoint created and spent in different blocks of one pending batch
// still needs two undo records. It never existed in the committed view, so
// avoid issuing a database deletion for it. Keep deletions for replaced
// keys that did exist at the start of the batch.
type stateEdit struct {
	value []byte
	fresh bool
}

func newStateBatch(db stateReader, h stateHead, p statePolicy) (*stateBatch, error) {
	if len(h.Frames) > 0 || h.Revision != "" {
		if !h.valid() && !h.configuredOnly() {
			return nil, errStateData
		}
		if h.configuredOnly() && h.Policy.ID == coinTrack && p.ID == coinTrack && p.Depth == h.Policy.Depth && p.KeyBytes == h.Policy.KeyBytes {
			h.Policy = p
		}
		if h.Policy != p {
			return nil, fmt.Errorf("this set has different saved fields. Keep its original selection or review a separate rebuild")
		}
	} else {
		h = stateHead{Schema: 1, Network: "mainnet", Policy: p}
	}
	prior := h.Frames
	h.Frames = slices.Clone(prior)
	return &stateBatch{base: db, start: h.Revision, head: h, prior: prior, dirty: make(map[string]stateEdit), logs: make(map[int64][]byte)}, nil
}
func (b *stateBatch) read(k string) ([]byte, error) {
	if len(k) != b.head.Policy.KeyBytes {
		return nil, errStateData
	}
	if v, ok := b.dirty[k]; ok {
		return v.value, nil
	}
	v, e := b.base.Get([]byte(k), stateIngestRead)
	if errors.Is(e, leveldb.ErrNotFound) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if len(v) == 0 || len(v) > 1<<20 {
		return nil, errStateData
	}
	return v, nil
}

type stateChange struct {
	key    string
	before []byte
	dirty  bool
}
type stateTransition struct {
	batch    *stateBatch
	frame    stateFrame
	seen     map[string]bool
	changes  []stateChange
	undoHint int
}

func (b *stateBatch) begin(height int64, hash, parent string) (*stateTransition, error) {
	if b.pending != nil {
		return nil, errStateChanged
	}
	tip := b.head.tip()
	if height != tip.Height+1 || !recipeStoreHashValid(hash) || height == 0 && (hash != genesisHashDisplay || parent != zeroHashDisplay) || height != 0 && parent != tip.Hash {
		return nil, fmt.Errorf("state needs consecutive selected blocks. Expected height %d after the committed parent", tip.Height+1)
	}
	b.pending = &stateTransition{batch: b, frame: stateFrame{Height: height, Hash: hash, Rows: tip.Rows, Total: tip.Total}, seen: make(map[string]bool)}
	return b.pending, nil
}

// A projection can estimate the number of mutations from a parsed block.
// Bound the hint independently of the staging budget. Repeated keys and
// skipped rows are allowed, and neither the count nor the hint is persisted.
func (t *stateTransition) reserve(rows int) {
	if rows < 32 || rows > 1<<16 || len(t.changes) != 0 {
		return
	}
	t.changes = make([]stateChange, 0, rows)
	t.seen = make(map[string]bool, rows)
	b := t.batch
	if len(b.dirty) == 0 && len(b.logs) == 0 {
		b.dirty = make(map[string]stateEdit, rows)
	}
}

// Capture the before-image only once. A row created and consumed in the
// same block leaves neither a live entry nor a recovery payload.
func (t *stateTransition) set(k string, before, after []byte) error {
	b := t.batch
	if b.pending != t || len(k) != b.head.Policy.KeyBytes || after != nil && (len(after) == 0 || len(after) > 1<<20) {
		return errStateData
	}
	prior, staged := b.dirty[k]
	if staged && !bytes.Equal(prior.value, before) {
		return errStateData
	}
	if !t.seen[k] {
		t.seen[k] = true
		t.changes = append(t.changes, stateChange{k, before, staged})
		// Most length prefixes are one or two bytes. The encoder handles
		// longer values and omits net-zero changes below.
		t.undoHint += len(k) + len(before) + 2
		b.charge += int64(len(k)*2 + len(before) + 32)
	}
	b.charge += int64(len(after))
	if b.charge > stateBatchLimit {
		return fmt.Errorf("this state change exceeds the bounded staging space. No partial block was saved")
	}
	if before == nil && after != nil {
		t.frame.Rows++
	} else if before != nil && after == nil {
		if t.frame.Rows == 0 {
			return errStateData
		}
		t.frame.Rows--
	}
	b.valueDelta += int64(len(after) - len(before))
	b.dirty[k] = stateEdit{value: after, fresh: prior.fresh || !staged && before == nil}
	return nil
}

// One rolling receipt binds each block, the preceding receipt, the exact
// recovery bytes and the new values in first-touch order. The journal
// stores no duplicate after-images. Rewind verifies those against the
// current values before it may restore anything. This is a local integrity
// check, not a Bitcoin consensus commitment or proof of all rows.
func changeReceipt(parent string, f stateFrame) hash.Hash {
	d := sha256.New()
	d.Write([]byte("Gateway.Table.state/v1"))
	d.Write([]byte(parent))
	d.Write([]byte(f.Hash))
	var b [20]byte
	binary.BigEndian.PutUint32(b[:4], uint32(f.Height))
	binary.BigEndian.PutUint64(b[4:12], f.Rows)
	binary.BigEndian.PutUint64(b[12:], f.Total)
	d.Write(b[:])
	return d
}
func receiptValue(d hash.Hash, v []byte) {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], uint32(len(v)))
	d.Write(buf[:])
	d.Write(v)
}
func (t *stateTransition) finish() error {
	b := t.batch
	if b.pending != t {
		return errStateChanged
	}
	d := changeReceipt(b.head.tip().Receipt, t.frame)
	data := make([]byte, 4, 4+t.undoHint)
	binary.BigEndian.PutUint32(data, uint32(t.frame.Height))
	for _, c := range t.changes {
		edit := b.dirty[c.key]
		if bytes.Equal(edit.value, c.before) {
			if !c.dirty {
				delete(b.dirty, c.key)
			}
			continue
		}
		if err := t.retainPrevious(c.key, c.before, edit.value); err != nil {
			return err
		}
		receiptValue(d, edit.value)
		if edit.value == nil && edit.fresh {
			delete(b.dirty, c.key)
		}
		data = append(data, c.key...)
		data = binary.AppendUvarint(data, uint64(len(c.before)))
		data = append(data, c.before...)
	}
	d.Write(data)
	t.frame.Receipt = hex.EncodeToString(d.Sum(nil))
	if b.head.Policy.Depth > 0 && t.frame.Height > 0 {
		b.logs[t.frame.Height] = data
	}
	h := &b.head
	h.Frames = append(h.Frames, t.frame)
	if len(h.Frames) > h.Policy.Depth+1 {
		h.Frames = h.Frames[1:]
		if h.Policy.Depth > 0 {
			b.logs[h.Frames[0].Height] = nil
		}
	}
	b.pending = nil
	return nil
}
func (b *stateBatch) rewind(ctx context.Context) error {
	if b.pending != nil {
		return errStateChanged
	}
	h := &b.head
	if len(h.Frames) < 2 {
		return errStateBranch
	}
	tip := h.tip()
	data, ok := b.logs[tip.Height]
	if !ok {
		var e error
		data, e = b.base.Get(undoKey(tip.Height), nil)
		if e != nil {
			return fmt.Errorf("%w at block %d: %v", errStateData, tip.Height, e)
		}
	}
	if len(data) < 4 || len(data) > stateBatchLimit || binary.BigEndian.Uint32(data) != uint32(tip.Height) {
		return errStateData
	}
	d := changeReceipt(h.Frames[len(h.Frames)-2].Receipt, tip)
	raw := data
	var changes []stateChange
	data = data[4:]
	for len(data) > 0 {
		if e := ctx.Err(); e != nil {
			return e
		}
		w := h.Policy.KeyBytes
		if len(data) <= w {
			return errStateData
		}
		k := string(data[:w])
		n, r := binary.Uvarint(data[w:])
		if r < 1 || n > 1<<20 || n > uint64(len(data)-w-r) {
			return errStateData
		}
		data = data[w+r:]
		after, e := b.read(k)
		if e != nil {
			return e
		}
		receiptValue(d, after)
		change := stateChange{key: k}
		if n != 0 {
			change.before = data[:int(n)]
		}
		b.valueDelta += int64(len(change.before) - len(after))
		changes = append(changes, change)
		data = data[int(n):]
	}
	d.Write(raw)
	if hex.EncodeToString(d.Sum(nil)) != tip.Receipt {
		return errStateData
	}
	b.charge += int64(len(raw) + len(changes)*48)
	for _, c := range changes {
		if b.hasHistory() && c.before != nil {
			if b.history == nil {
				b.history = make(map[string][]byte)
			}
			b.history[string(priorEntryKey(c.key, tip.Height))] = nil
		}
		b.dirty[c.key] = stateEdit{value: c.before}
	}
	b.logs[tip.Height] = nil
	h.Frames = h.Frames[:len(h.Frames)-1]
	return nil
}

// Keep the base frame but expire its incoming undo record. Increasing
// depth preserves the real boundary and cannot fabricate missing history.
func (b *stateBatch) resizeUndo(depth int) error {
	if depth < 0 || depth > maxStateUndo || b.pending != nil || len(b.dirty) != 0 || len(b.logs) != 0 {
		return errStateChanged
	}
	if drop := len(b.head.Frames) - depth - 1; drop > 0 {
		for _, frame := range b.head.Frames[1 : drop+1] {
			b.logs[frame.Height] = nil
		}
		b.head.Frames = b.head.Frames[drop:]
	}
	b.head.Policy.Depth = depth
	return nil
}

func (b *stateBatch) encode(ctx context.Context) (*leveldb.Batch, error) {
	batch := new(leveldb.Batch)
	if err := b.encodeTo(ctx, batch); err != nil {
		return nil, err
	}
	return batch, nil
}
func (b *stateBatch) encodeTo(ctx context.Context, batch leveldb.BatchReplay) error {
	if b.pending != nil {
		return errStateChanged
	}
	b.head.Revision = b.head.digest()
	if !b.head.valid() && !b.head.configuredOnly() {
		return errStateData
	}

	for k, edit := range b.dirty {
		if err := ctx.Err(); err != nil {
			return err
		}
		if edit.value == nil {
			batch.Delete([]byte(k))
		} else {
			batch.Put([]byte(k), edit.value)
		}
	}
	for k, v := range b.history {
		if e := ctx.Err(); e != nil {
			return e
		}
		if v == nil {
			batch.Delete([]byte(k))
		} else {
			batch.Put([]byte(k), v)
		}
	}
	for h, v := range b.logs {
		if v == nil {
			batch.Delete(undoKey(h))
		} else {
			batch.Put(undoKey(h), v)
		}
	}
	if e := b.saveFrames(batch); e != nil {
		return e
	}
	return nil
}
