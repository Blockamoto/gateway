package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// A normal append only extends a committed prefix. Creating or replacing
// a range also introduces a file name. Log just those names before creation
// so an interrupted switch never requires guessing which files can be freed.
const txPendingFile = "pending-ranges.json"

type txPending struct {
	Before string
	Files  []txRange
	Digest string
}

func (t *txRangeWrite) noteRanges(ctx context.Context, files ...txRange) error {
	plan := &t.pending
	plan.Before = t.book.Revision
	for _, v := range files {
		plan.Files = append(plan.Files, txRange{First: v.First, Last: v.Last, Generation: v.Generation, Size: v.Size})
	}
	plan.Digest = indexDigest([]any{plan.Before, plan.Files})
	raw, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	if len(raw) > locatorHeadLimit {
		return errTableSegmentDamage
	}
	return t.p.save(ctx, filepath.Join(t.p.transactionsRoot(), txPendingFile), raw)
}

func (p tableStorePin) recoverRanges(ctx context.Context, b transactionsBook) error {
	file := filepath.Join(p.transactionsRoot(), txPendingFile)
	raw, e := recipeStoreReadBounded(file, locatorHeadLimit)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	var plan txPending
	if json.Unmarshal(raw, &plan) != nil || !recipeStoreHashValid(plan.Before) || len(plan.Files) == 0 || len(plan.Files) > 200000 || plan.Digest != indexDigest([]any{plan.Before, plan.Files}) {
		return errTableSegmentDamage
	}
	live := make(map[string]bool, len(b.Ranges))
	for _, v := range b.Ranges {
		live[v.filename()] = true
	}
	retired := map[string]txRange{}
	for _, v := range plan.Files {
		if v.First < 0 || v.Last < v.First || v.Last > 1<<31-1 || v.Size < txFileHeader || v.Size > 1<<48 || len(v.Generation) != 16 || len(v.Tail)+len(v.Tables)+len(v.Pages) != 0 {
			return errTableSegmentDamage
		}
		id, err := hex.DecodeString(v.Generation)
		if err != nil || hex.EncodeToString(id) != v.Generation {
			return errTableSegmentDamage
		}
		if live[v.filename()] {
			continue
		}
		// With the old catalog in place only the newly allocated file can
		// be unreferenced. A missing old catalog must never authorize cleanup.
		if b.Revision == plan.Before && v.Size != txFileHeader {
			// A replacement can itself be retired in the same batch. Its
			// allocation must have been recorded before this retirement.
			if _, allocated := retired[v.filename()]; !allocated {
				return errTableSegmentDamage
			}
		}
		retired[v.filename()] = v
	}
	var proof *txChangeProof
	if len(retired) > 0 {
		p.observeTemp = nil
		proof = p.watchTransactionWrite()
		if proof != nil {
			defer proof.watch.close()
		}
	}
	for name, v := range retired {
		if err := ctx.Err(); err != nil {
			return err
		}
		st, e := os.Lstat(p.rangePath(v))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		if st.Size() < v.Size || st.Size() > 1<<48 || !windowRegularFile(st) {
			return errTableSegmentDamage
		}
		// An interrupted first write can have an unpublished suffix.
		v.Size = st.Size()
		if e = p.retireRange(v); e != nil {
			return e
		}
		if proof != nil {
			proof.names[filepath.Join("ranges", name)] = true
		}
	}
	if proof != nil {
		proof.marker = txPendingFile
		proof.after = (*segmentWatch)(nil).refresh(p.rangesRoot(), false)
	}
	e = p.releaseChecked(ctx, file, recipeStoreHash(raw), locatorHeadLimit)
	if proof != nil && e == nil {
		proof.finish()
	}
	return e
}
