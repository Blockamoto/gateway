package main

// A keyed, independently owned result. Never open Bitcoin Core's databases
// or the old recipe store. A review can only open an existing result read-only.
import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"./internal/leveldb"
	"./internal/leveldb/filter"
	"./internal/leveldb/opt"
	"./internal/leveldb/storage"
	"./internal/updateapply"
)

const stateOwnerFile = "gateway-state-v1"
const stateRemoving = "removing-state-v1"
const stateOwnerText = "Gateway Table current outputs\nmainnet\n1\n"

var stateFileName = regexp.MustCompile("^(gateway-state-v1|removing-state-v1|LOCK|LOG(\\.old)?|CURRENT(\\.bak|\\.[0-9]+)?|MANIFEST-[0-9]{6,}|[0-9]{6,}\\.(log|ldb|tmp))$")

func statePath(p tableStorePin) string {
	if !p.legacyTransactions {
		return filepath.Join(p.transactionsRoot(), "state-v2")
	}
	if p.programs[keyedTrack] != nil {
		return filepath.Join(p.indexDataRoot(keyedTrack), "current-v1")
	}
	return filepath.Join(p.indexDataRoot(coinTrack), "utxo-v1")
}

func (p tableStorePin) stateMarker() string {
	if p.legacyTransactions {
		return stateOwnerText
	}
	return "Gateway shared index state\nmainnet\n2\n"
}

type stateInventory struct {
	scope    *partitionReceipt
	Removing bool
	root     os.FileInfo
	files    []os.FileInfo
	Names    []string
	Sizes    []int64
	Times    []int64
	Size     int64
}

func (d stateInventory) revision() string {
	if d.scope != nil {
		return d.scope.Checksum
	}
	return indexDigest(d)
}

// Hold the folder lock throughout review/removal. Do not treat an arbitrary
// directory or a foreign LevelDB as an empty or disposable index.
func inspectState(ctx context.Context, p tableStorePin) (stateInventory, error) {
	var d stateInventory
	path := statePath(p)
	if e := updateapply.CheckPath(path); e != nil {
		return d, e
	}
	files, e := os.ReadDir(path)
	if os.IsNotExist(e) {
		return d, nil
	}
	if e != nil {
		return d, e
	}
	if len(files) == 0 {
		return d, nil
	}
	d.root, e = os.Lstat(path)
	if e != nil || !d.root.IsDir() {
		return d, errStateChanged
	}
	owner, e := recipeStoreReadBounded(filepath.Join(path, stateOwnerFile), 128)
	if os.IsNotExist(e) {
		owner, e = recipeStoreReadBounded(filepath.Join(path, stateRemoving), 128)
		d.Removing = true
	}
	if e != nil || string(owner) != p.stateMarker() {
		return d, fmt.Errorf("unrecognised UTXO Set folder. Keep its contents and check the index location")
	}
	for _, f := range files {
		if e = ctx.Err(); e != nil {
			return d, e
		}
		if f.Name() == stateRemoving && !d.Removing || !stateFileName.MatchString(f.Name()) || !f.Type().IsRegular() {
			return d, fmt.Errorf("unexpected entry in the UTXO Set folder. No files were removed")
		}
		st, err := f.Info()
		if err != nil || !windowRegularFile(st) || st.Size() < 0 || st.Size() > 1<<60-d.Size {
			return d, errStateData
		}
		d.files = append(d.files, st)
		d.Names = append(d.Names, f.Name())
		d.Sizes = append(d.Sizes, st.Size())
		d.Times = append(d.Times, st.ModTime().UnixNano())
		d.Size += st.Size()
	}
	return d, nil
}

// Physical journal and table writes (including background compaction) are
// charged at the same index boundary as other Gateway data. The writer sees
// a quota failure before extending a file. Names are library-generated.
type stateStorage struct {
	storage.Storage
	pin  tableStorePin
	dir  string
	info os.FileInfo
}

func (s *stateStorage) check() error {
	if e := updateapply.CheckPath(s.dir); e != nil {
		return e
	}
	info, e := os.Lstat(s.dir)
	if e != nil || !os.SameFile(s.info, info) {
		return errStateChanged
	}
	return nil
}
func (s *stateStorage) Log(string) {}
func (s *stateStorage) SetMeta(fd storage.FileDesc) error {
	if e := s.check(); e != nil {
		return e
	}
	return s.Storage.SetMeta(fd)
}
func (s *stateStorage) Open(fd storage.FileDesc) (storage.Reader, error) {
	if e := updateapply.CheckPath(filepath.Join(s.dir, fd.String())); e != nil {
		return nil, e
	}
	return s.Storage.Open(fd)
}
func (s *stateStorage) Create(fd storage.FileDesc) (storage.Writer, error) {
	if e := s.check(); e != nil {
		return nil, e
	}
	path := filepath.Join(s.dir, fd.String())
	if e := updateapply.CheckPath(path); e != nil {
		return nil, e
	}
	size := existingSize(path)
	w, e := s.Storage.Create(fd)
	if e != nil {
		return nil, e
	}
	s.pin.app.accountReleased(size)
	return &stateWriter{w, s}, nil
}
func (s *stateStorage) Remove(fd storage.FileDesc) error {
	if e := s.check(); e != nil {
		return e
	}
	n := existingSize(filepath.Join(s.dir, fd.String()))
	if e := s.Storage.Remove(fd); e != nil {
		return e
	}
	s.pin.app.accountReleased(n)
	return nil
}

type stateWriter struct {
	storage.Writer
	store *stateStorage
}

func (w *stateWriter) Write(b []byte) (int, error) {
	p := w.store.pin
	// Chunk accounting is needed only under an explicit storage cap. Enabling
	// the cap or changing the root remeasures the managed tree.
	t, e := p.app.reserveIndex(context.Background(), p.path, int64(len(b)), 0)
	if e != nil {
		return 0, e
	}
	n, e := w.Writer.Write(b)
	t.finish(int64(n))
	return n, e
}

type tableStateDB struct {
	db    *statePartition
	files *stateStorage
	// A settings write may borrow the active runner’s handle. Force that
	// runner to reopen it before trusting an ambiguous sync result.
	syncFailed *atomic.Bool
}

func (d *tableStateDB) close() error {
	if d == nil {
		return nil
	}
	e := d.db.raw.Close()
	return errors.Join(e, d.files.Close())
}
func (d *tableStateDB) check(p tableStorePin) error {
	if d.syncFailed.Load() {
		return fmt.Errorf("%w: reopen Chain State to verify the last write", errStateSync)
	}
	if d.db.owner != p.owner() || d.files.dir != statePath(p) || !os.SameFile(d.files.pin.info, p.info) {
		return errStateChanged
	}
	return d.files.check()
}

// These are lazy ceilings for the single active writer. A read-only preview
// keeps the small defaults. BlockCacheCapacity counts cached bytes, not the
// total process heap. Leave headroom for the parser, write buffers and GC.
func stateWriterCache(available uint64, memoryLimit int64, fileLimit uint64) (int, int) {
	if available == 0 {
		available = 2 << 30
	}
	if memoryLimit > 0 {
		available = min(available, uint64(memoryLimit))
	}
	mb := max(uint64(32), min(uint64(1536), available>>23))
	// Leave at least half the OS limit for the archive, locator merges,
	// journals, other concurrent queries and the rest of the client.
	files := max(uint64(1), min(uint64(4096), fileLimit/2))
	return int(mb) << 20, int(files)
}

func openTableState(ctx context.Context, p tableStorePin, write bool) (*tableStateDB, error) {
	inv, e := inspectState(ctx, p)
	if e != nil {
		return nil, e
	}
	path := statePath(p)
	if inv.Removing {
		return nil, fmt.Errorf("UTXO removal was interrupted. Review the remaining files under saved data")
	}
	if write {
		if e = p.writable(); e != nil {
			return nil, e
		}
		if e = p.checkSpace(p.path, 64<<10); e != nil {
			return nil, e
		}
		// Check the managed budget before creating even the marker or
		// opening an existing database for journal recovery.
		ticket, e := p.app.reserveIndex(ctx, p.path, 64<<10, 0)
		if e != nil {
			return nil, e
		}
		ticket.finish(0)
	}
	prefix, e := p.statePrefix(ctx, write)
	if e != nil {
		return nil, e
	}
	if !p.legacyTransactions && len(prefix) == 0 {
		return nil, nil
	}
	if write {
		if len(inv.Names) == 0 {
			if e = p.save(ctx, filepath.Join(path, stateOwnerFile), []byte(p.stateMarker())); e != nil {
				return nil, e
			}
		}
	} else if len(inv.Names) == 0 {
		return nil, nil
	}
	exists, hasJournal := false, false
	for _, name := range inv.Names {
		if name == "CURRENT" {
			exists = true
		}
		if filepath.Ext(name) == ".log" {
			hasJournal = true
		}
	}
	if !exists && len(inv.Names) > 1 {
		return nil, errStateData
	}
	if !write && !exists {
		return nil, nil
	}
	if exists {
		if !hasJournal {
			return nil, errStateData
		}
		// Do not allow a read-only request to create a missing lock or silently
		// fall back to a different, obsolete manifest.
		if info, e := os.Lstat(filepath.Join(path, "LOCK")); e != nil || !info.Mode().IsRegular() {
			return nil, errStateData
		}
		meta, e := recipeStoreReadBounded(filepath.Join(path, "CURRENT"), 128)
		if e != nil || !bytes.HasPrefix(meta, []byte("MANIFEST-")) || !bytes.HasSuffix(meta, []byte("\n")) ||
			!stateFileName.Match(meta[:len(meta)-1]) || existingSize(filepath.Join(path, string(meta[:len(meta)-1]))) == 0 {
			return nil, errStateData
		}
	}
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() {
		return nil, errStateChanged
	}
	file, e := storage.OpenFile(path, !write)
	if e != nil {
		return nil, e
	}
	st := &stateStorage{file, p, path, info}
	opts := &opt.Options{
		ReadOnly: !write, ErrorIfMissing: exists, Strict: opt.StrictAll,
		Filter: filter.NewBloomFilter(10), BlockCacheCapacity: 32 << 20, OpenFilesCacheCapacity: 128,
		// Keep the state journal bounded. Large buffers reduce write traffic
		// but make opening an inactive set for one lookup more expensive.
		WriteBuffer: 32 << 20, CompactionTableSize: 8 << 20, DisableLargeBatchTransaction: true,
		CompactionTotalSize: 48 << 20, CompactionTotalSizeMultiplier: 5,
	}
	if write {
		available, limit := stateSystemResources()
		opts.BlockCacheCapacity, opts.OpenFilesCacheCapacity = stateWriterCache(available, debug.SetMemoryLimit(-1), limit)
		// Compaction replaces tables continually during catch-up. Retire
		// their filters and indexes when the last table reference is gone
		// so the cache budget stays available to the current set.
		opts.BlockCacheEvictRemoved = true
	}
	db, e := leveldb.Open(st, opts)
	if e != nil {
		file.Close()
		return nil, fmt.Errorf("open UTXO Set: %w", e)
	}
	d := &tableStateDB{db: &statePartition{raw: db, prefix: prefix, owner: p.owner()}, files: st, syncFailed: new(atomic.Bool)}
	if write {
		p.app.refreshIndexUsage()
	}
	if e = d.check(p); e != nil {
		d.close()
		return nil, e
	}
	return d, nil
}

// A running Table job owns one writable handle. Reads use that handle or a
// short-lived read-only one. Only an approved run can create or recover it.
// Lock order is header chain, index folder, then slot.
type tableStateSlot struct {
	mu      sync.Mutex
	writer  *tableStateDB
	owners  map[stateOwner]bool
	preview *statePreview
}

// Status polls need no open handle or repeated journal replay. Reuse a
// checked summary briefly while the directory identity and inventory match.
// Each poll still checks the selected chain. Queries, removal reviews and
// writes read the database even when a preview exists.
type statePreview struct {
	dir, revision string
	owner         stateOwner
	root          os.FileInfo
	until         time.Time
	head          stateHead
}

func (p tableStorePin) readCoins(ctx context.Context, read func(*tableStateDB, stateHead) error) error {
	return p.readCoinData(ctx, false, read)
}

func (p tableStorePin) acceptsState(h stateHead) bool {
	if x := p.customState(); x != nil {
		if !x.stateful() || h.Policy.Depth < 0 || h.Policy.Depth > maxStateUndo {
			return false
		}
		if x.keyed != nil {
			return h.Policy == x.keyedPolicy(h.Policy.Depth)
		}
		return h.Policy.ID == coinTrack && h.Policy.KeyBytes == 36 && h.tip().Total <= utxoMaxMoney
	}
	if h.tip().Total > utxoMaxMoney || h.Policy.KeyBytes != 36 {
		return false
	}
	if h.Policy.positionsOnly() {
		return !p.legacyTransactions && p.programs[coinTrack] == nil && h.Policy == transactionsPolicy(h.Policy.Depth)
	}
	return h.Policy.ID == coinTrack && (h.Policy.Depth == utxoRecoveryTransitions || h.Policy.Depth == 0)
}
func (p tableStorePin) readCoinData(ctx context.Context, preview bool, read func(*tableStateDB, stateHead) error) error {
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	d, e := slot.borrow(ctx, p, false)
	if e != nil {
		return e
	}
	if d == nil && slot.writer != nil && slot.writer.files.dir == statePath(p) {
		return read(nil, stateHead{})
	}
	var next *statePreview
	if d == nil {
		if preview {
			inv, e := inspectState(ctx, p)
			if e != nil {
				slot.preview = nil
				return e
			}
			if inv.root == nil {
				slot.preview = nil
				return read(nil, stateHead{})
			}
			path, rev := statePath(p), inv.revision()
			if last := slot.preview; last != nil && last.owner == p.owner() && last.dir == path && time.Now().Before(last.until) &&
				last.revision == rev && os.SameFile(last.root, inv.root) {
				return read(nil, last.head)
			}
			slot.preview = nil
			next = &statePreview{dir: path, owner: p.owner(), revision: rev, root: inv.root}
		}
		var e error
		if d, e = openTableState(ctx, p, false); e != nil {
			return e
		}
		if d == nil {
			return read(nil, stateHead{})
		}
		defer d.close()
	}
	if e := d.check(p); e != nil {
		return e
	}
	h, e := d.head()
	if e != nil {
		return e
	}
	if h.Revision != "" && !p.acceptsState(h) {
		return errStateData
	}
	if next != nil && h.Revision != "" {
		next.head, next.until = h, time.Now().Add(30*time.Second)
		slot.preview = next
	}
	return read(d, h)
}
func (f *fieldRunner) openCoins(ctx context.Context) (*stateBatch, error) {
	p := f.pin
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if e := p.writable(); e != nil {
		return nil, e
	}
	if f.coinStore == nil {
		if slot.owners[p.owner()] {
			return nil, errStateChanged
		}
		slot.preview = nil
		d, e := slot.borrow(ctx, p, true)
		if e != nil {
			return nil, e
		}
		if d == nil {
			if slot.writer != nil {
				return nil, errStateChanged
			}
			if d, e = openTableState(ctx, p, true); e != nil {
				return nil, e
			}
			slot.writer = d
		}
		if slot.owners == nil {
			slot.owners = make(map[stateOwner]bool)
		}
		slot.owners[p.owner()] = true
		f.coinStore = d
	}
	if e := f.coinStore.check(p); e != nil {
		return nil, e
	}
	h, e := f.coinStore.head()
	if e != nil {
		return nil, e
	}
	if h.Revision != f.coinHead.Revision {
		return nil, errStateChanged
	}
	if f.source != nil {
		return f.newSecondaryBatch()
	}
	for _, t := range f.view.Tracks {
		if statefulID(t.ID) {
			policy, e := p.statePolicyFor(h, t.fieldRunTrack)
			if e != nil {
				return nil, e
			}
			batch, err := newStateBatch(f.coinStore.db, h, policy)
			if err == nil {
				batch.program = p.program(t.ID)
			}
			return batch, err
		}
	}
	return nil, errStateChanged
}
func (f *fieldRunner) closeCoins() {
	if f.coinStore == nil {
		return
	}
	slot := f.pin.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	delete(slot.owners, f.coinStore.db.owner)
	f.coinStore = nil
	if len(slot.owners) > 0 {
		return
	}
	if err := slot.writer.close(); err != nil {
		for i := range f.view.Tracks {
			if t := &f.view.Tracks[i]; statefulID(t.ID) {
				t.Message = err.Error()
				t.State = "error"
				f.view.State = "error"
			}
		}
	}
	slot.writer = nil
	f.pin.app.refreshIndexUsage()
}

func (f *fieldRunner) publishCoins(ctx context.Context, b *stateBatch) error {
	e := f.coinStore.writeStateBatch(ctx, f.pin, b)
	if e != nil {
		if errors.Is(e, errStateSync) {
			f.closeCoins()
		}
		return e
	}
	f.coinHead = b.head
	return nil
}

var errStateSync = errors.New("save current state")

func (d *tableStateDB) writeStateBatch(ctx context.Context, p tableStorePin, b *stateBatch) error {
	if d == nil {
		return errStateChanged
	}
	if e := p.writable(); e != nil {
		return e
	}
	if e := checkFieldPin(ctx, p); e != nil {
		return e
	}
	if e := d.check(p); e != nil {
		return e
	}
	old, e := d.head()
	if e != nil {
		return e
	}
	if old.Revision != b.start {
		return errStateChanged
	}
	batch, e := d.db.encode(ctx, p, b, old)
	if e != nil {
		return e
	}
	size := int64(len(batch.Dump()))
	// Journal frame headers plus manifest and flush headroom. Physical writes
	// also reserve their actual sizes, including replacement tables.
	need := 2*size + 64<<10
	if e = p.checkSpace(p.path, need); e != nil {
		return e
	}
	ticket, e := p.app.reserveIndex(ctx, p.path, need, 0)
	if e != nil {
		return e
	}
	ticket.finish(0)
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = d.db.raw.Write(batch, &opt.WriteOptions{Sync: true}); e != nil {
		d.syncFailed.Store(true)
		return fmt.Errorf("%w: %w", errStateSync, e)
	}
	return nil
}

// Invalidate the owner marker before removing any data. A failed or
// interrupted deletion is reviewable again, never mistaken for a valid
// checkpoint. Only files checked at confirmation are eligible for release.
func (d stateInventory) remove(ctx context.Context, p tableStorePin) error {
	if err := p.writable(); err != nil {
		return err
	}
	if !p.legacyTransactions {
		return d.clearOwner(ctx, p)
	}
	slot := p.coinSlot()
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.writer != nil && slot.writer.files.dir == statePath(p) {
		return fmt.Errorf("stop the state index before removing it")
	}
	slot.preview = nil
	now, e := inspectState(ctx, p)
	if e != nil || now.revision() != d.revision() || now.root == nil || !os.SameFile(d.root, now.root) {
		return errStateChanged
	}
	dir := statePath(p)
	r, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer r.Close()
	if f, e := r.Stat("."); e != nil || !os.SameFile(f, d.root) {
		return errStateChanged
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if !d.Removing {
		if e = r.Rename(stateOwnerFile, stateRemoving); e != nil {
			return e
		}
		if e = syncDirectory(dir); e != nil {
			return e
		}
	}
	defer p.app.refreshIndexUsage()
	for i, name := range d.Names {
		if name == stateOwnerFile || name == stateRemoving {
			continue
		}
		st, e := r.Lstat(name)
		if e != nil || !windowRegularFile(st) || !os.SameFile(st, d.files[i]) || st.Size() != d.Sizes[i] || st.ModTime().UnixNano() != d.Times[i] {
			return errStateChanged
		}
		if e = r.Remove(name); e != nil {
			return e
		}
	}
	if e = r.Remove(stateRemoving); e != nil {
		return e
	}
	return syncDirectory(dir)
}
