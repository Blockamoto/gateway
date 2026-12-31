package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"./internal/updateapply"
)

// The Live data store is shared with unlimited runs. Never sweep the
// directory. Only these specific, content-checked objects can be released.
type tableWindowFile struct {
	id, digest string
	receipt    bool
}

type tableWindowCatalogue struct {
	dir  string
	info os.FileInfo
	ids  []string
}

// The folder lock protects Gateway writers. Also check that the selected
// directory is still the one scanned, including after a removable drive swap.
func (c tableWindowCatalogue) check() error {
	if err := updateapply.CheckPath(c.dir); err != nil {
		return err
	}
	current, err := os.Stat(c.dir)
	if c.info == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || c.info == nil || !os.SameFile(current, c.info) {
		return fmt.Errorf("the saved Live folder changed while checking ownership")
	}
	return nil
}

// Unlike a read-only listing, a collection pass cannot ignore an ambiguous
// owner. Recognise only canonical manifest and receipt names, including on
// case-insensitive filesystems.
func windowCatalogue(ctx context.Context, dir, suffix string, limit int) (tableWindowCatalogue, error) {
	c := tableWindowCatalogue{dir: dir}
	if err := updateapply.CheckPath(dir); err != nil {
		return c, err
	}
	d, err := os.Open(dir)
	if errors.Is(err, os.ErrNotExist) && suffix == ".bin" {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer d.Close()
	c.info, err = d.Stat()
	if err != nil || !c.info.IsDir() {
		return c, errTableSegmentDamage
	}
	for {
		if err = ctx.Err(); err != nil {
			return c, err
		}
		files, err := d.ReadDir(128)
		if err == io.EOF {
			return c, c.check()
		}
		if err != nil {
			return c, err
		}
		for _, file := range files {
			name := file.Name()
			if !strings.HasSuffix(strings.ToLower(strings.TrimRight(name, " .")), suffix) {
				continue
			}
			id, ok := strings.CutSuffix(name, suffix)
			if !ok || !recipeStoreHashValid(id) || !file.Type().IsRegular() || len(c.ids) >= limit {
				return c, fmt.Errorf("cannot establish ownership of saved Live files")
			}
			c.ids = append(c.ids, id)
		}
	}
}

// Pin one checked receipt directory per pass. Every leaf must be a plain
// file before and after opening. Its contents still pass the complete
// calculation reader, even if another field owns the result.
func readWindowReceipt(dir *os.Root, id string) (tableRunSummary, error) {
	var empty tableRunSummary
	if !recipeStoreHashValid(id) {
		return empty, errTableSegmentDamage
	}
	name := id + ".bin"
	before, err := dir.Lstat(name)
	if err != nil || !windowRegularFile(before) {
		return empty, errTableSegmentDamage
	}
	f, err := dir.Open(name)
	if err != nil {
		return empty, err
	}
	defer f.Close()
	open, err := f.Stat()
	if err != nil || !windowRegularFile(open) || !os.SameFile(before, open) {
		return empty, errTableSegmentDamage
	}
	row, err := readOpenTableRun(f, id, false)
	if err != nil {
		return empty, err
	}
	after, err := dir.Lstat(name)
	if err != nil || !windowRegularFile(after) || !os.SameFile(open, after) {
		return empty, errTableSegmentDamage
	}
	return row, nil
}

// Large catalogues can be dominated by independent file reads. Keep at
// most four receipts open, join before checking the next batch, and never
// perform a removal here. Small windows take the normal sequential path.
func readWindowBatch(ctx context.Context, dir *os.Root, ids []string) ([]tableRunSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	n := 1
	if len(ids) >= 16 {
		n = 4
	}
	rows := make([]tableRunSummary, n)
	if n == 1 {
		row, err := readWindowReceipt(dir, ids[0])
		rows[0] = row
		return rows, err
	}
	var group sync.WaitGroup
	var problems [4]error
	for i := 0; i < n; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			rows[i], problems[i] = readWindowReceipt(dir, ids[i])
		}(i)
	}
	group.Wait()
	for _, err := range problems {
		if err != nil {
			return nil, err
		}
	}
	return rows, ctx.Err()
}

// Account for every immutable reference, including references in sealed
// pages of ordinary Live runs. A malformed directory is never evidence that
// an object is unused. The segment slot and folder lock fence all writers.
func (p tableStorePin) windowShared(ctx context.Context, next *tableSegmentHead, committed bool) (bool, error) {
	heads, err := p.windowHeadCatalogue(ctx)
	if err != nil {
		return false, err
	}
	id, drop := next.id(), next.Window.Pending
	shared, found := false, false
	for _, other := range heads.ids {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		head, err := p.readHead(other)
		if err != nil {
			return false, err
		}
		if other == id {
			if found || head.Window == nil {
				return false, errTableSegmentDamage
			}
			found = true
			if committed {
				if head.Checksum != next.Checksum {
					return false, errTableSegmentDamage
				}
			} else {
				first, e := head.ref(p, 0)
				last, lastErr := next.ref(p, next.segments()-1)
				if e != nil || lastErr != nil || head.Window.Pending != nil || head.Window.Seed != drop.Before ||
					first != drop.Ref || head.Plan.FromHash != drop.Anchor ||
					next.Live != tableLiveNext(head.Live, last) {
					return false, errTableSegmentDamage
				}
			}
			head = *next
			// A checked series has one uniquely height-bound object per slot.
			// A sealed prefix was verified before publication or cold recovery.
			if len(head.Pages) > 0 {
				for _, page := range head.Pages {
					if page == drop.Ref.Hash || page == drop.Page {
						return false, errTableSegmentDamage
					}
				}
				for _, r := range head.Tail {
					if r.Hash == drop.Ref.Hash {
						return false, errTableSegmentDamage
					}
				}
				continue
			}
		}
		var total int64
		height, proof := head.Plan.From, head.liveSeed()
		for i := 0; i <= len(head.Pages); i++ {
			if err = ctx.Err(); err != nil {
				return false, err
			}
			refs, err := head.refs(p, i)
			if err != nil {
				return false, err
			}
			if i < len(head.Pages) {
				// Ambiguous reference keys must never hide a second claim.
				canonical, _ := json.Marshal(refs)
				if head.Window == nil && recipeStoreHash(canonical) != head.Pages[i] {
					return false, errTableSegmentDamage
				}
				if head.Pages[i] == drop.Ref.Hash {
					shared = true
				}
			}
			for _, ref := range refs {
				if ref.From != height {
					return false, errTableSegmentDamage
				}
				height, proof = ref.To+1, tableLiveNext(proof, ref)
				total += ref.Bytes
				if ref.Hash == drop.Ref.Hash {
					shared = true
				}
			}
		}
		if height != head.Through+1 || total != head.Bytes || proof != head.Live {
			return false, errTableSegmentDamage
		}
	}
	if !found {
		return false, errTableSegmentDamage
	}
	return shared, heads.check()
}

// Check the retired reference, its exact selected height, and any associated
// Live calculation before authorising a removal. A crash may have already
// removed some files, but only after the pending release was committed.
func (p tableStorePin) windowReleases(ctx context.Context, h *tableSegmentHead, committed bool) ([]tableWindowFile, error) {
	if !p.live || h.Window == nil || h.Window.Pending == nil || !h.validWindow() {
		return nil, errTableSegmentDamage
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	shared, err := p.windowShared(ctx, h, committed)
	if err != nil {
		return nil, err
	}
	drop := h.Window.Pending
	target, err := p.app.blockHashTargetLocked(drop.Ref.From)
	if err != nil || !target.LocalHeader || target.HashDisplay != drop.Anchor {
		return nil, fmt.Errorf("the previous rolling window anchor changed")
	}
	var files []tableWindowFile
	if drop.Page != "" {
		release, err := p.retiredWindowPage(ctx, h, committed)
		if err != nil {
			return nil, err
		}
		if release {
			files = append(files, tableWindowFile{drop.Page, drop.Page, false})
		}
	}
	receipts, err := windowCatalogue(ctx, p.liveRunsDir(), ".bin", tableLiveMaxRuns)
	if err != nil {
		return nil, err
	}
	var dir *os.Root
	if len(receipts.ids) > 0 {
		dir, err = os.OpenRoot(receipts.dir)
		if err != nil {
			return nil, err
		}
		defer dir.Close()
		if info, err := dir.Stat("."); err != nil || !os.SameFile(receipts.info, info) {
			return nil, fmt.Errorf("the Live calculation folder was replaced")
		}
	}
	// A receipt may be calculated retrospectively against a later verified
	// revision. Accept that proof only if its source included this height.
	wanted := map[string]int64{}
	through := map[string]int64{}
	owner := h.id()
	var total int64
	var packedIDs []string
	if !p.legacyTransactions {
		if err = p.pinTransactions(); err != nil {
			return nil, err
		}
		packedIDs, _, err = p.resultIDs(nil, 0, tableLiveMaxRuns-len(receipts.ids))
		if err != nil {
			return nil, err
		}
		for _, id := range receipts.ids {
			if _, ok := p.book.resultAt("l/" + id); ok {
				return nil, errTableSegmentDamage
			}
		}
	}
	for ids := receipts.ids; len(ids) > 0 || len(packedIDs) > 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var rows []tableRunSummary
		packed := len(ids) == 0
		if packed {
			row, err := p.openRun(receipts.dir, packedIDs[0], false)
			if err != nil {
				return nil, err
			}
			rows = []tableRunSummary{row}
			packedIDs = packedIDs[1:]
		} else {
			rows, err = readWindowBatch(ctx, dir, ids)
			if err != nil {
				return nil, err
			}
			ids = ids[len(rows):]
		}
		for _, row := range rows {
			if row.State == "damaged" || !tableLiveDefinition(row) || row.Bytes > tableLiveMaxReceipts-total {
				return nil, fmt.Errorf("cannot verify a Live receipt before releasing saved data")
			}
			total += row.Bytes
			if row.SourceID != owner {
				continue
			}
			wanted[row.SourceRevision] = -1
			through[row.SourceRevision] = max(row.To, through[row.SourceRevision])
			if packed != (!p.legacyTransactions && h.rangeColumns()) || !h.Window.owns(row) || row.From < drop.Ref.From {
				return nil, fmt.Errorf("unverified receipt for the rolling source")
			}
			if row.To == drop.Ref.To {
				if row.BlockHash != drop.Anchor || row.SourceRevision == h.Live {
					return nil, errTableSegmentDamage
				}
				files = append(files, tableWindowFile{row.ID, row.Revision, true})
			}
		}
	}
	if len(wanted) > 0 {
		if _, ok := wanted[h.Window.Seed]; ok {
			wanted[h.Window.Seed] = drop.Ref.To
		}
		if err := h.livePrefixes(ctx, p, wanted); err != nil {
			return nil, err
		}
		for digest, height := range through {
			if wanted[digest] < height {
				return nil, fmt.Errorf("unverified receipt for the rolling source")
			}
		}
	}
	if err := receipts.check(); err != nil {
		return nil, err
	}
	// Inspect the body itself too, even if a warm watcher covered it.
	if p.legacyTransactions || !h.rangeColumns() {
		path := p.segmentBlobPath(drop.Ref.Hash)
		if err = updateapply.CheckPath(path); err != nil {
			return nil, err
		}
		if info, problem := os.Lstat(path); problem != nil {
			if committed && !shared && errors.Is(problem, os.ErrNotExist) {
				return files, nil
			}
			return nil, problem
		} else if !windowRegularFile(info) {
			return nil, errTableSegmentDamage
		}
	}
	// Keep the Live format when verifying a pending drop. A header-only
	// reference commits to the canonical file instead of a materialized chunk.
	fields, _, err := h.openChunkRef(ctx, p, drop.Ref)
	if err != nil {
		return nil, err
	}
	if _, err = fields.verifyLocked(ctx, p.app); err != nil {
		return nil, err
	}
	if !shared {
		files = append(files, tableWindowFile{drop.Ref.Hash, drop.Ref.Hash, false})
	}
	return files, nil
}

// Restrict removal to an individual regular file below the pinned Table
// root. Verify the object by digest on the open handle and check both
// directory and file identities immediately before unlinking that name.
func (p tableStorePin) releaseWindowFile(ctx context.Context, file tableWindowFile) error {
	if !p.live || !recipeStoreHashValid(file.id) || !recipeStoreHashValid(file.digest) ||
		!file.receipt && file.id != file.digest {
		return errTableSegmentDamage
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.check(); err != nil {
		return err
	}
	path := p.segmentBlobPath(file.id)
	limit := int64(bitcoinFieldMaxBytes)
	if file.receipt {
		path = filepath.Join(p.liveRunsDir(), file.id+".bin")
		limit = tableRunRequestBytes + 1024
	}
	return p.releaseChecked(ctx, path, file.digest, limit)
}

// Unlink an exact reviewed file inside the pinned profile, after a fresh
// content check and a final identity check on both the directory and file.
func (p tableStorePin) releaseChecked(ctx context.Context, path, digest string, limit int64) error {
	if !recipeStoreHashValid(digest) {
		return errTableSegmentDamage
	}
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	relative, err := filepath.Rel(p.path, path)
	if err != nil || !filepath.IsLocal(relative) {
		return errTableSegmentDamage
	}
	root, err := os.OpenRoot(p.path)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Stat("."); err != nil || !os.SameFile(info, p.info) {
		return fmt.Errorf("the rolling index folder was replaced")
	}
	dir, err := root.OpenRoot(filepath.Dir(relative))
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(relative)
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !windowRegularFile(info) || info.Size() <= 0 || info.Size() > limit {
		f.Close()
		return errTableSegmentDamage
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(f, info.Size()+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || n != info.Size() || hex.EncodeToString(sum.Sum(nil)) != digest {
		return errTableSegmentDamage
	}
	if err = p.writable(); err != nil {
		return err
	}
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	if opened, e := dir.Stat("."); e != nil || !os.SameFile(opened, parent) {
		return fmt.Errorf("the rolling index subfolder was replaced")
	}
	if current, e := dir.Lstat(name); e != nil || !windowRegularFile(current) || !os.SameFile(current, info) {
		return fmt.Errorf("the rolling index file was replaced")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = dir.Remove(name); err != nil {
		return err
	}
	p.app.accountReleased(n)
	return syncDirectory(filepath.Dir(path))
}

// A sealed page is shared by any other series containing the same 256
// references. Only the page ending at the verified drop can be retired.
func (p tableStorePin) retiredWindowPage(ctx context.Context, h *tableSegmentHead, committed bool) (bool, error) {
	d := h.Window.Pending
	if d.Page == "" || h.Window.Skip != 0 || d.Ref.To < tableSegmentPageSize-1 {
		return false, errTableSegmentDamage
	}
	heads, err := p.windowHeadCatalogue(ctx)
	if err != nil {
		return false, err
	}
	shared := false
	for _, id := range heads.ids {
		head, err := p.readHead(id)
		if err != nil {
			return false, err
		}
		if id == h.id() {
			if !committed && (len(head.Pages) == 0 || head.Pages[0] != d.Page || head.Window == nil || head.Window.Skip != tableSegmentPageSize-1) {
				return false, errTableSegmentDamage
			}
			head = *h
		}
		for _, digest := range head.Pages {
			if digest == d.Page {
				shared = true
			}
		}
	}
	if err := heads.check(); err != nil {
		return false, err
	}
	if p.legacyTransactions || !h.rangeColumns() {
		path := p.segmentBlobPath(d.Page)
		if err := updateapply.CheckPath(path); err != nil {
			return false, err
		}
		info, err := os.Lstat(path)
		if committed && !shared && errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil || !windowRegularFile(info) {
			return false, errTableSegmentDamage
		}
	}
	check := tableSegmentHead{Plan: tableSegmentPlan{From: d.Ref.To - tableSegmentPageSize + 1, Fields: h.Plan.Fields}, Through: d.Ref.To, Window: &tableLiveWindow{}, Pages: []string{d.Page}}
	refs, err := check.refs(p, 0)
	if err != nil || refs[len(refs)-1] != d.Ref {
		return false, errTableSegmentDamage
	}
	return !shared, nil
}
