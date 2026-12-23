package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"./internal/updateapply"
)

// The budget covers the managed block archive and Table's data directory,
// including lookups. Settings, checked headers and the network cache remain
// independent. There can be two volumes but only one logical budget.
const maxIndexLimitMB int64 = 8589934591 // a whole MiB count that fits JS exact bytes
const captureLeadBytes int64 = 256 << 20

type indexBudget struct {
	mu             sync.Mutex
	root           string
	counted        bool
	used, reserved int64
	active         int
	reconcile      bool
	lastRawCheck   time.Time
	rawFree        uint64
	ahead          []pendingCaptureBatch
}
type pendingCaptureBatch struct{ from, to, bytes int64 }
type indexTicket struct {
	b    *indexBudget
	size int64
}

func (a *app) indexLimit() int64 {
	a.settingsMu.RLock()
	n := a.settings.IndexLimitMB
	a.settingsMu.RUnlock()
	if n < 0 || n > maxIndexLimitMB {
		return 1
	}
	return n << 20
}
func managedBytes(ctx context.Context, dir string) (int64, error) {
	if err := updateapply.CheckPath(dir); err != nil {
		return 0, err
	}
	var total int64
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == dir {
				return nil
			}
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			return updateapply.CheckPath(path)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file in managed index storage")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > 1<<60-total {
			return fmt.Errorf("invalid index size")
		}
		total += info.Size()
		return nil
	})
	return total, err
}
func (a *app) countIndexLocked(ctx context.Context, root string) error {
	b := &a.indexSpace
	if b.counted && root == b.root && !b.reconcile {
		return nil
	}
	if b.active != 0 {
		if b.counted && root == b.root {
			return nil
		}
		return fmt.Errorf("%w to measure usage until the current write finishes", errTableStoreFull)
	}
	ns, err := tableNamespace(root)
	if err != nil {
		return err
	}
	fields, err := managedBytes(ctx, filepath.Join(root, ns, tableFieldDirectory))
	if err != nil {
		return err
	}
	blocks, err := managedBytes(ctx, rawSegmentDir(a.dataDir))
	if err != nil {
		return err
	}
	b.root, b.counted, b.used, b.reconcile = root, true, fields+blocks, false
	return nil
}

// A temporary replacement and its predecessor can exist at the same time.
// Reserve the entire replacement, then charge only the net change on rename.
func (a *app) reserveIndex(ctx context.Context, root string, size, backlog int64) (indexTicket, error) {
	if a == nil {
		return indexTicket{}, nil
	}
	if size < 0 || backlog < 0 || size > 1<<58 || backlog > 1<<58 {
		return indexTicket{}, errTableStoreFull
	}
	limit := a.indexLimit()
	b := &a.indexSpace
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit > 0 {
		if root == "" {
			var err error
			root, err = a.tableIndexRoot()
			if err != nil {
				return indexTicket{}, err
			}
		}
		if err := a.countIndexLocked(ctx, root); err != nil {
			return indexTicket{}, err
		}
		if size+backlog > limit-b.used-b.reserved {
			return indexTicket{}, fmt.Errorf("%w in the index budget (%d MiB). Increase it in Settings or free saved data. The last completed range is safe", errTableStoreFull, limit>>20)
		}
	}
	b.reserved += size
	b.active++
	return indexTicket{b, size}, nil
}
func (t indexTicket) finish(delta int64) {
	if t.b == nil {
		return
	}
	b := t.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active--
	b.reserved -= t.size
	if b.counted {
		b.used = max(0, b.used+delta)
	}
}
func (a *app) accountReleased(n int64) {
	if a == nil || n <= 0 {
		return
	}
	b := &a.indexSpace
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.counted {
		b.used = max(0, b.used-n)
	}
}
func (a *app) refreshIndexUsage() {
	b := &a.indexSpace
	b.mu.Lock()
	b.reconcile = true
	b.lastRawCheck = time.Time{}
	b.mu.Unlock()
}
func existingSize(path string) int64 {
	if st, e := os.Lstat(path); e == nil && st.Mode().IsRegular() {
		return st.Size()
	}
	return 0
}

// Count downloaded bytes in short bands until every consumer of that band
// has committed. Tracking in bands can only delay release. A random tip
// arrival never advances the contiguous processed-through position.
func (b *indexBudget) waitingFields(v *fieldRunView, height int64) (lead, estimate int64, track, expanded bool) {
	if v == nil || !v.active() {
		b.ahead = nil
		return
	}
	for i := range v.Tracks {
		r := &v.Tracks[i]
		if r.ID == "source.block" || r.State == "complete" || r.State == "error" || len(r.Fields) == 1 && r.Fields[0] == "header" {
			continue
		}
		if height >= r.From && (r.Follow || height <= r.To) && height > r.Through {
			track = true
			if slices.Contains(r.Fields, "expanded") {
				expanded = true
			}
		}
	}
	b.ahead = slices.DeleteFunc(b.ahead, func(batch pendingCaptureBatch) bool {
		for i := range v.Tracks {
			r := &v.Tracks[i]
			if r.ID == "source.block" || r.State == "complete" || r.State == "error" || len(r.Fields) == 1 && r.Fields[0] == "header" {
				continue
			}
			end := batch.to
			if !r.Follow {
				end = min(end, r.To)
			}
			if end >= max(batch.from, r.From) && end > r.Through {
				return false
			}
		}
		return true
	})
	for _, pending := range b.ahead {
		lead += pending.bytes
	}
	if lead > 0 || track {
		// Retained wire expansions only move bytes. Leave space to publish a
		// replacement file plus a conservative allowance for non-wire results.
		estimate = lead + tableStoreHeadroom
		if expanded {
			estimate += rawSegmentBytes
		}
	}
	return
}
func (b *indexBudget) recordLead(height, size int64) {
	n := len(b.ahead)
	if n > 0 {
		last := &b.ahead[n-1]
		if last.bytes < 4<<20 && height >= last.from-16 && height <= last.to+16 || n >= 512 {
			last.to = max(last.to, height)
			last.from = min(last.from, height)
			last.bytes += size
			return
		}
	}
	b.ahead = append(b.ahead, pendingCaptureBatch{height, height, size})
}

var errIndexBackpressure = errors.New("Waiting for the selected fields to catch up. Pending blocks stay protected")

// Serialised by rawSegmentMu. Bound network lead by bytes, with periodic
// filesystem checks instead of walking the archive on each block.
func (a *app) reserveRaw(ctx context.Context, v blockView, bodyCost int64, publishHash bool) (func(bool), error) {
	size := bodyCost
	if publishHash {
		hashPath := rawBodyCatalogHashPath(a.dataDir, v.Hash)
		step := int64(rawMapWidth(hashPath))
		// An interrupted reverse row is left in place. The next write
		// rounds up to a whole-row boundary before appending a new row.
		size += step + (step-existingSize(hashPath)%step)%step
	}
	if v.Height >= 0 {
		catalog := rawBodyCatalogHeightPath(a.dataDir, v.Height)
		end := (v.Height%rawSegmentMapRows + 1) * int64(rawMapWidth(catalog))
		size += max(0, end-existingSize(catalog))
	}
	if size == 0 {
		return func(bool) {}, nil
	}
	cursor := filepath.Join(rawSegmentDir(a.dataDir), "writer.json")
	var before, allowance int64
	if bodyCost > 0 {
		before = existingSize(cursor)
		allowance = 64
	}
	view := a.fieldRun.snapshot()
	b := &a.indexSpace
	b.mu.Lock()
	lead, estimate, track, expanded := b.waitingFields(view, v.Height)
	if track && lead >= captureLeadBytes && len(b.ahead) > 0 && v.Height > b.ahead[0].from && v.Height < viewTip(view)-1 {
		b.mu.Unlock()
		return nil, errIndexBackpressure
	}
	if time.Since(b.lastRawCheck) > 2*time.Second || b.rawFree < uint64(size+estimate+tableStoreHeadroom) {
		free, err := tableAvailableSpace(a.dataDir)
		if err != nil {
			b.mu.Unlock()
			return nil, err
		}
		b.rawFree = free
		b.lastRawCheck = time.Now()
	}
	free := b.rawFree
	b.mu.Unlock()
	if expanded && estimate > 0 {
		// Early small archives only need space to replace the current segment.
		first := existingSize(rawSegmentPath(a.dataDir, 0))
		if first > rawSegmentBytes-rawSegmentBlockBytes-rawSegmentFrameBytes {
			first = rawSegmentBytes
		}
		estimate -= rawSegmentBytes - min(rawSegmentBytes, max(0, first+size))
	}
	if free < uint64(size+estimate+2*tableStoreHeadroom) {
		return nil, fmt.Errorf("%w to save full blocks and finish pending work. Free space before continuing", errTableStoreFull)
	}
	ticket, err := a.reserveIndex(ctx, "", size+allowance, estimate)
	if err != nil {
		return nil, err
	}
	return func(written bool) {
		if !written {
			ticket.finish(0)
			a.refreshIndexUsage()
			return
		}
		charged := size
		if bodyCost > 0 {
			charged += existingSize(cursor) - before
		}
		ticket.finish(charged)
		b.mu.Lock()
		b.rawFree -= min(b.rawFree, uint64(max(0, charged)))
		if track {
			b.recordLead(v.Height, charged)
		}
		b.mu.Unlock()
	}, nil
}
func viewTip(v *fieldRunView) int64 {
	var tip int64
	if v != nil {
		for _, r := range v.Tracks {
			tip = max(tip, r.To, r.Target)
		}
	}
	return tip
}
