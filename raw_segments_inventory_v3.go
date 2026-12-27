package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"./internal/updateapply"
)

type rawSegmentInventoryRow struct {
	Height   int64
	Hash     string
	SHA256   string
	Count    uint64
	Location rawSegmentLocation
	Bytes    int64
}

// Bounded read-only physical inventory. No transaction locators, body parsing,
// repair or source acquisition occurs while rendering the timeline.
func rawSegmentInventory(ctx context.Context, root string) ([]rawSegmentInventoryRow, bool, error) {
	return rawSegmentInventoryWithLock(ctx, root, false)
}
func rawSegmentInventoryWithLock(ctx context.Context, root string, locatorLocked bool) ([]rawSegmentInventoryRow, bool, error) {
	return rawSegmentInventoryFiltered(ctx, root, nil)
}
func rawSegmentInventoryFiltered(ctx context.Context, root string, filter *indexDeleteRange) ([]rawSegmentInventoryRow, bool, error) {
	entries, complete, e := timelineDirectory(rawSegmentDir(root), 4096)
	if e != nil {
		return nil, false, e
	}
	prunes, e := readRawSegmentPrunes(ctx, root)
	if e != nil {
		return nil, false, e
	}
	out := []rawSegmentInventoryRow{}
	remaining := int64(64 << 20)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "catalog") || !strings.HasSuffix(entry.Name(), ".dat") {
			continue
		}
		shard, ok := rawHeightShard(entry.Name())
		if !ok {
			continue
		}
		width := int64(rawMapWidth(entry.Name()))
		base := int64(shard) * rawSegmentMapRows
		if filter != nil && (filter.From != nil && base+rawSegmentMapRows-1 < *filter.From || filter.To != nil && base > *filter.To) {
			continue
		}
		p := filepath.Join(rawSegmentDir(root), entry.Name())
		if e = updateapply.CheckPath(p); e != nil {
			return nil, false, e
		}
		f, e := os.Open(p)
		if e != nil {
			return nil, false, e
		}
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentMapRows*width || st.Size()%width != 0 {
			f.Close()
			return nil, false, fmt.Errorf("invalid Raw inventory map")
		}
		start, stop := int64(0), st.Size()
		if filter != nil {
			if filter.From != nil && *filter.From > base {
				start = (*filter.From - base) * width
			}
			if filter.To != nil && *filter.To-base+1 < stop/width {
				stop = (*filter.To - base + 1) * width
			}
		}
		for offset := start; offset < stop; offset += width {
			if e = ctx.Err(); e != nil {
				f.Close()
				return nil, false, e
			}
			if remaining < width || len(out) >= timelineSourceLimit {
				f.Close()
				return out, false, nil
			}
			remaining -= width
			raw := make([]byte, width)
			if _, e = f.ReadAt(raw, offset); e != nil {
				f.Close()
				return nil, false, e
			}
			r, valid := decodeRawBodyCatalog(raw)
			if !valid {
				if !bytes.Equal(raw, make([]byte, width)) {
					complete = false
				}
				continue
			}
			if r.Height < 0 {
				continue
			}
			if r.Height != base+offset/width {
				complete = false
				continue
			}
			pruned := false
			for _, gap := range prunes.Locations {
				pruned = pruned || r.Location == gap
			}
			if !pruned {
				out = append(out, r)
			}
		}
		f.Close()
	}
	return out, complete, nil
}

func rawSegmentFramePresent(root string, r rawSegmentInventoryRow) bool {
	p := rawSegmentPath(root, r.Location.File)
	if updateapply.CheckPath(p) != nil {
		return false
	}
	f, e := os.Open(p)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	return e == nil && st.Mode().IsRegular() && rawFrameInFile(f, st.Size(), r)
}

func rawFrameInFile(f *os.File, size int64, r rawSegmentInventoryRow) bool {
	if r.Location.Offset < 0 || r.Bytes < 81 || r.Bytes > rawSegmentBlockBytes || r.Location.Offset > size-rawSegmentFrameBytes-r.Bytes {
		return false
	}
	var frame [rawSegmentFrameBytes]byte
	_, e := f.ReadAt(frame[:], r.Location.Offset)
	storedHeight := int64(binary.LittleEndian.Uint64(frame[12:]))
	return e == nil && validRawFrame(frame[:]) && (storedHeight == r.Height || storedHeight == -1) && reverseHex(frame[20:]) == r.Hash && int64(binary.LittleEndian.Uint32(frame[8:])) == r.Bytes
}

// One page, one open segment at a time. The caller holds rawSegmentMu for
// this bounded scan. Verify the path and open identity at both ends of the
// read, then discard the handle before releasing the lock. Never retain a
// cross-page cache of file handles or positive results.
type rawFramePage struct {
	path string
	file *os.File
	info os.FileInfo
}

func (p *rawFramePage) finish() error {
	if p.file == nil {
		return nil
	}
	f := p.file
	p.file = nil
	defer f.Close()
	if err := updateapply.CheckPath(p.path); err != nil {
		return err
	}
	now, err := os.Lstat(p.path)
	if err != nil {
		return err
	}
	if !now.Mode().IsRegular() || !os.SameFile(p.info, now) || p.info.Size() != now.Size() || !p.info.ModTime().Equal(now.ModTime()) {
		return fmt.Errorf("Raw segment changed during inventory")
	}
	return nil
}
func (p *rawFramePage) present(root string, r rawSegmentInventoryRow) (bool, error) {
	path := rawSegmentPath(root, r.Location.File)
	if p.file == nil || path != p.path {
		if err := p.finish(); err != nil {
			return false, err
		}
		if err := updateapply.CheckPath(path); err != nil {
			return false, err
		}
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			f.Close()
			if err != nil {
				return false, err
			}
			return false, fmt.Errorf("invalid Raw segment file")
		}
		p.file, p.info, p.path = f, st, path
	}
	return rawFrameInFile(p.file, p.info.Size(), r), nil
}

// Scheduling hint only. A positive result defers to the real local verifier;
// no receipt or provider configuration is evidence of body integrity here.
func (a *app) hasLocalBlockSource(target blockTarget) bool {
	if !validHash(target.HashDisplay) {
		return false
	}
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	if settings.GatewaySourceDir != "" {
		// Only prefetch peers for genuine gaps. Let the foreground read
		// diagnose a disconnected archive or a damaged row.
		if r, e := gatewaySourceReceipt(context.Background(), settings.GatewaySourceDir, target); r != nil || e != nil {
			return true
		}
	}
	if !settings.CoreMountDisabled {
		if _, e := a.mountedCoreLocationByHash(target.HashDisplay); e == nil {
			return true
		}
	}
	present := func(p string) bool { st, e := os.Stat(p); return e == nil && st.Mode().IsRegular() && st.Size() >= 81 }
	if present(filepath.Join(a.dataDir, "indexes", "sources", target.HashDisplay+".block")) {
		return true
	}
	if p, e := indexedRawBodyPath(a.dataDir, target.HashDisplay); e == nil && present(p) {
		return true
	}
	a.cacheMu.RLock()
	entry, known := a.cacheIndex.Blocks[target.HashDisplay]
	a.cacheMu.RUnlock()
	if known && entry.Prefix == filepath.Base(entry.Prefix) && present(filepath.Join(a.dataDir, "blocks", "raw", entry.Prefix+".block")) {
		return true
	}
	archive := strings.TrimSpace(settings.ArchiveDir)
	if archive == "" {
		archive = filepath.Join(a.dataDir, "archive")
	}
	if present(filepath.Join(archive, "blocks", target.HashDisplay[:2], target.HashDisplay+".blk")) {
		return true
	}
	if r, e := rawSegmentReceiptAt(context.Background(), a.dataDir, target); e == nil && r != nil && r.Segment != nil {
		if pruned, e := rawSegmentPruned(context.Background(), a.dataDir, *r.Segment); e == nil && !pruned {
			return rawSegmentFramePresent(a.dataDir, rawSegmentInventoryRow{Height: target.Height, Hash: target.HashDisplay, Location: *r.Segment, Bytes: int64(r.Bytes)})
		}
	}
	return false
}
