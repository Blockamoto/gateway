package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"./internal/updateapply"
)

const bTrackPackHeights = 32
const bTrackResultMaxBytes = 128 << 20

// Workbench track payloads have their own schema. Ordinary saved Workbench
// producers and older typed Go recipe stores retain their original identities.
type bTrackStore struct {
	dir, profileRoot, trackID, revision string
	settingsRoot                        string
	stripe                              int64
}

type bTrackPackSlot struct {
	BlockHash string `json:"block_hash"`
	Unit      string `json:"unit"`
	Offset    int64  `json:"offset"`
	Length    int64  `json:"length"`
	Receipt   string `json:"dex,omitempty"`
}

type bTrackPackIndex struct {
	Schema   int                                `json:"schema"`
	Track    string                             `json:"track"`
	Revision string                             `json:"revision"`
	First    int64                              `json:"first"`
	End      int64                              `json:"end"`
	Slots    [bTrackPackHeights]*bTrackPackSlot `json:"slots"`
	Checksum string                             `json:"checksum"`
}

// Profile ownership excludes other processes. These shared locks protect all
// handles in this process, including independent reopenings of a generation.
var bTrackGroupLocks [64]sync.RWMutex

func openBTrackStore(profileRoot, trackID, revision string) (*bTrackStore, error) {
	if profileRoot == "" || trackID == "" || len(trackID) > 1024 || !recipeStoreHashValid(revision) {
		return nil, fmt.Errorf("invalid Workbench track identity")
	}
	root, err := filepath.Abs(profileRoot)
	if err != nil {
		return nil, err
	}
	settingsRoot := root
	root, err = gatewayIndexRoot(settingsRoot)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "recipe-workbench", "track-results-v1", recipeStoreHash([]byte(trackID)), revision)
	if err = updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(trackID + revision))
	return &bTrackStore{dir: dir, settingsRoot: settingsRoot, profileRoot: root, trackID: trackID, revision: revision, stripe: int64(key[0])}, nil
}

func bTrackFirst(height int64) int64 { return height - height%bTrackPackHeights }
func (s *bTrackStore) groupLock(first int64) *sync.RWMutex {
	return &bTrackGroupLocks[(s.stripe+first/bTrackPackHeights)%int64(len(bTrackGroupLocks))]
}
func (s *bTrackStore) groupPath(first int64, ext string) string {
	return filepath.Join(s.dir, recipeStoreHeightKey(first)+ext)
}

func (p bTrackPackIndex) digest() string { p.Checksum = ""; return indexDigest(p) }

// An empty index is installed before the first payload write. A crash before
// the first result publication leaves an authenticated empty group. A missing
// index alongside an existing pack is damaged metadata, not fresh coverage.
func (s *bTrackStore) readIndex(first int64) (bTrackPackIndex, bool, error) {
	var p bTrackPackIndex
	raw, err := recipeStoreReadBounded(s.groupPath(first, ".index"), 32<<10)
	if errors.Is(err, os.ErrNotExist) {
		path := s.groupPath(first, ".pack")
		if err = updateapply.CheckPath(path); err != nil {
			return p, false, err
		}
		if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			p = bTrackPackIndex{Schema: 1, Track: s.trackID, Revision: s.revision, First: first}
			return p, false, nil
		} else if err != nil {
			return p, false, err
		}
		return p, false, fmt.Errorf("Workbench pack index missing at height %d", first)
	}
	if err != nil {
		return p, false, err
	}
	if err = json.Unmarshal(raw, &p); err != nil {
		return p, false, err
	}
	if p.Schema != 1 || p.Track != s.trackID || p.Revision != s.revision || p.First != first || p.End < 0 || p.Checksum != p.digest() {
		return p, false, fmt.Errorf("invalid Workbench pack index at height %d", first)
	}
	extents := make([]*bTrackPackSlot, 0, len(p.Slots))
	for _, slot := range p.Slots {
		if slot == nil {
			continue
		}
		if (slot.Receipt != "" && !recipeStoreHashValid(slot.Receipt)) || !recipeStoreHashValid(slot.BlockHash) || !recipeStoreHashValid(slot.Unit) || slot.Length < 1 || slot.Length > bTrackResultMaxBytes || slot.Offset < 0 || slot.Offset > p.End-slot.Length {
			return p, false, fmt.Errorf("invalid Workbench result extent at height %d", first)
		}
		extents = append(extents, slot)
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].Offset < extents[j].Offset })
	var end int64
	for _, slot := range extents {
		if slot.Offset < end {
			return p, false, fmt.Errorf("overlapping Workbench result extents")
		}
		end = slot.Offset + slot.Length
	}
	if end != p.End {
		return p, false, fmt.Errorf("invalid Workbench pack boundary")
	}
	return p, true, nil
}

func (s *bTrackStore) commitIndex(p bTrackPackIndex) error {
	p.Checksum = p.digest()
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	path := s.groupPath(p.First, ".index")
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	return atomicWriteBytes(path, data)
}

var errBTrackExtent = errors.New("Workbench result data missing from pack")
var errBTrackChecksum = errors.New("Workbench result checksum mismatch")

func (s *bTrackStore) readSlot(ctx context.Context, first int64, slot *bTrackPackSlot) (json.RawMessage, error) {
	path := s.groupPath(first, ".pack")
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Workbench result pack is not a regular file")
	}
	if slot.Offset+slot.Length > info.Size() {
		return nil, errBTrackExtent
	}
	data := make([]byte, int(slot.Length))
	for pos := 0; pos < len(data); {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		end := min(pos+(1<<20), len(data))
		if _, err = f.ReadAt(data[pos:end], slot.Offset+int64(pos)); err != nil {
			return nil, err
		}
		pos = end
	}
	if recipeStoreHash(data) != slot.Unit {
		return nil, errBTrackChecksum
	}
	return data, ctx.Err()
}

// Write only the requested extent. Publication overwrites any uncommitted
// tail at the old index boundary. Repair can restore a lost extent in place
// without requiring its neighbours or modifying their committed references.
func (s *bTrackStore) writeSlot(ctx context.Context, first, offset int64, data []byte, trimTail bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := s.groupPath(first, ".pack")
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("Workbench result pack is not a regular file")
	}
	if n, err := f.WriteAt(data, offset); err != nil {
		return err
	} else if n != len(data) {
		return io.ErrShortWrite
	}
	if end := offset + int64(len(data)); trimTail && info.Size() > end {
		if err = f.Truncate(end); err != nil {
			return err
		}
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return syncDirectory(s.dir)
}

func bTrackCheckPoint(ctx context.Context, height int64, blockHash string) error {
	if ctx == nil || height < 0 || !recipeStoreHashValid(blockHash) {
		return fmt.Errorf("invalid Workbench result coordinate")
	}
	return ctx.Err()
}

// Recheck after waiting for the group lock and after disk I/O. An
// interrupted lookup must not be reported as a gap or a changed repair target.
func (s *bTrackStore) readLockedIndex(ctx context.Context, first int64) (bTrackPackIndex, bool, error) {
	if err := ctx.Err(); err != nil {
		return bTrackPackIndex{}, false, err
	}
	p, exists, err := s.readIndex(first)
	if err == nil {
		err = ctx.Err()
	}
	return p, exists, err
}

// found=true with an error identifies a damaged committed result. The digest
// remains available to a repair caller. Other slots in the pack are independent.
func (s *bTrackStore) Read(ctx context.Context, height int64, blockHash string) (json.RawMessage, string, bool, error) {
	return s.readTrack(ctx, height, blockHash, nil)
}

func (s *bTrackStore) readTrack(ctx context.Context, height int64, blockHash string, decoded *bTrackResult) (json.RawMessage, string, bool, error) {
	if err := bTrackCheckPoint(ctx, height, blockHash); err != nil {
		return nil, "", false, err
	}
	first := bTrackFirst(height)
	lock := s.groupLock(first)
	lock.RLock()
	defer lock.RUnlock()
	p, _, err := s.readLockedIndex(ctx, first)
	if err != nil {
		return nil, "", false, err
	}
	slot := p.Slots[height-first]
	if slot == nil || slot.BlockHash != blockHash {
		return nil, "", false, nil
	}
	data, err := s.readVerifiedResult(ctx, height, slot, decoded)
	return data, slot.Unit, true, err
}

func (s *bTrackStore) Publish(ctx context.Context, height int64, blockHash string, payload json.RawMessage, guard recipeStoreGuard) (string, error) {
	if err := bTrackCheckPoint(ctx, height, blockHash); err != nil {
		return "", err
	}
	if len(payload) > bTrackResultMaxBytes || !json.Valid(payload) {
		return "", fmt.Errorf("Workbench result must contain valid JSON within the result byte budget")
	}
	digest := recipeStoreHash(payload)
	first := bTrackFirst(height)
	err := recipeStoreGuarded(guard, func() error {
		// Serialize the first publication with an installer changing an empty root.
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
		if current, err := gatewayIndexRoot(s.settingsRoot); err != nil {
			return err
		} else if current != s.profileRoot {
			return fmt.Errorf("Gateway index location changed. Reopen this track")
		}
		lock := s.groupLock(first)
		lock.Lock()
		defer lock.Unlock()
		p, exists, err := s.readLockedIndex(ctx, first)
		if err != nil {
			return err
		}
		old := p.Slots[height-first]
		if old != nil && old.BlockHash == blockHash {
			if old.Unit != digest {
				return fmt.Errorf("Workbench result conflicts with the published unit at height %d", height)
			}
			_, err = s.readResult(ctx, height, old)
			return err
		}
		if !exists {
			if err = s.commitIndex(p); err != nil {
				return err
			}
		}
		// The empty manifest precedes the first data frame. On filesystems
		// with directory fsync, persist its new parent chain through the
		// already-owned profile before publishing any nonempty coverage.
		if p.End == 0 {
			for dir := s.dir; ; dir = filepath.Dir(dir) {
				if err = syncDirectory(dir); err != nil {
					return err
				}
				if dir == s.profileRoot {
					break
				}
			}
		}
		data, receipt, err := s.prepareResult(ctx, height, blockHash, payload, false)
		if err != nil {
			return err
		}
		size := int64(len(data))
		if p.End > math.MaxInt64-size {
			return fmt.Errorf("Workbench result pack is too large")
		}
		if err = s.writeSlot(ctx, first, p.End, data, true); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		p.Slots[height-first] = &bTrackPackSlot{BlockHash: blockHash, Unit: digest, Offset: p.End, Length: size, Receipt: receipt}
		p.End += size
		return s.commitIndex(p)
	})
	if err != nil {
		return "", err
	}
	return digest, nil
}

func (s *bTrackStore) Repair(ctx context.Context, height int64, blockHash, expectedUnit string, payload json.RawMessage, guard recipeStoreGuard) error {
	if err := bTrackCheckPoint(ctx, height, blockHash); err != nil {
		return err
	}
	if !recipeStoreHashValid(expectedUnit) || len(payload) > bTrackResultMaxBytes || recipeStoreHash(payload) != expectedUnit {
		return fmt.Errorf("regenerated Workbench result differs from the expected digest")
	}
	first := bTrackFirst(height)
	return recipeStoreGuarded(guard, func() error {
		lock := s.groupLock(first)
		lock.Lock()
		defer lock.Unlock()
		p, _, err := s.readLockedIndex(ctx, first)
		if err != nil {
			return err
		}
		slot := p.Slots[height-first]
		if slot == nil || slot.BlockHash != blockHash || slot.Unit != expectedUnit || (slot.Receipt == "" && slot.Length != int64(len(payload))) {
			return fmt.Errorf("Workbench result selected for repair has changed")
		}
		if _, err = s.readResult(ctx, height, slot); err == nil {
			return nil
		}
		if slot.Receipt != "" {
			data, receipt, err := s.prepareResult(ctx, height, blockHash, payload, true)
			if err != nil {
				return err
			}
			// A reference may change when replacing a damaged shared page.
			// Publish that receipt by appending, leaving neighbours untouched.
			if receipt != slot.Receipt {
				if p.End > math.MaxInt64-int64(len(data)) {
					return fmt.Errorf("Workbench result pack is too large")
				}
				if err = s.writeSlot(ctx, first, p.End, data, true); err != nil {
					return err
				}
				slot.Offset, slot.Length, slot.Receipt = p.End, int64(len(data)), receipt
				p.End += slot.Length
				if err = s.commitIndex(p); err != nil {
					return err
				}
			} else if err = s.writeSlot(ctx, first, slot.Offset, data, false); err != nil {
				return err
			}
		} else if err = s.writeSlot(ctx, first, slot.Offset, payload, false); err != nil {
			return err
		}
		_, err = s.readResult(ctx, height, slot)
		return err
	})
}

// Coverage returns published receipts in height order, including empty-result
// blocks. The caller checks selected-chain hashes; reading an individual
// result also verifies its bytes. Large sparse windows visit only saved groups.
func (s *bTrackStore) Coverage(ctx context.Context, from, to int64, limit int) ([]recipeCoverageAnchor, error) {
	if ctx == nil || from < 0 || to < from || limit < 1 {
		return nil, fmt.Errorf("invalid Workbench coverage window")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	first, last := bTrackFirst(from), bTrackFirst(to)
	result := []recipeCoverageAnchor{}
	visit := func(base int64) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		lock := s.groupLock(base)
		lock.RLock()
		p, _, err := s.readLockedIndex(ctx, base)
		lock.RUnlock()
		if err != nil {
			return err
		}
		for i, slot := range p.Slots {
			h := base + int64(i)
			if slot != nil && h >= from && h <= to {
				result = append(result, recipeCoverageAnchor{Height: h, BlockHash: slot.BlockHash})
				if len(result) == limit {
					break
				}
			}
		}
		return nil
	}
	if last-first <= 32*bTrackPackHeights {
		for base := first; ; base += bTrackPackHeights {
			if err := visit(base); err != nil {
				return nil, err
			}
			if base == last || len(result) == limit {
				break
			}
		}
		return result, nil
	}
	if err := updateapply.CheckPath(s.dir); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	var prior int64 = -1
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, ext, ok := strings.Cut(f.Name(), ".")
		if !ok || (ext != "index" && ext != "pack") {
			continue
		}
		base, err := strconv.ParseInt(name, 16, 64)
		if err != nil || len(name) != 16 || base < 0 || base%bTrackPackHeights != 0 || recipeStoreHeightKey(base) != name {
			return nil, fmt.Errorf("invalid Workbench pack filename")
		}
		if base < first || base == prior {
			continue
		}
		if base > last {
			break
		}
		if err = visit(base); err != nil {
			return nil, err
		}
		prior = base
		if len(result) == limit {
			break
		}
	}
	return result, nil
}
