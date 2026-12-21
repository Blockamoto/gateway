package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Read only data structures with the frozen release identity. The ordinary
// server open methods may create locators, schedule repairs, or run recipes.
// This adapter never opens a producer.
func (j *import079Job) store(id string) (*indexStore, error) {
	d, ok := import079Sources[id]
	if !ok {
		return nil, fmt.Errorf("unknown source family %s", id)
	}
	dir := filepath.Join(j.source, "indexes", id)
	if id == "blocks" {
		var redirect blocksStorageRoot
		e := import079JSON(filepath.Join(dir, "storage-v2.json"), 8192, &redirect)
		if e == nil {
			if redirect.Schema != 2 || redirect.Root != "v2" {
				return nil, fmt.Errorf("invalid storage generation")
			}
			dir = filepath.Join(dir, "v2")
		} else if !os.IsNotExist(e) {
			return nil, e
		}
	}
	s := &indexStore{dir: dir, definition: d, profileRoot: j.source, locatorContext: j.ctx}
	err := import079JSON(filepath.Join(dir, "head.json"), 64<<20, &s.head)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !validHash(s.head.Commitment) {
		return nil, fmt.Errorf("missing %s commitment", id)
	}
	return s, nil
}
func (j *import079Job) batch(s *indexStore, commit string) (indexBatch, error) {
	if !validHash(commit) {
		return indexBatch{}, fmt.Errorf("invalid commit identity")
	}
	data, e := import079Read(filepath.Join(s.dir, "commits", commit+".json"), 64<<20)
	if e != nil {
		return indexBatch{}, e
	}
	reader := &indexStore{dir: s.dir, profileRoot: s.profileRoot, definition: s.definition}
	if v1, ok := import079Prior[s.definition.ID]; ok {
		var meta struct {
			Checkpoint indexCheckpoint `json:"checkpoint"`
		}
		if e = json.Unmarshal(data, &meta); e != nil {
			return indexBatch{}, e
		}
		if meta.Checkpoint.Version == 1 {
			reader.definition.Version = 1
			reader.definition.RuleHash = v1
		}
	}
	b, e := reader.validateBatchBytes(commit, data)
	if e != nil {
		return b, e
	}
	cp := b.Checkpoint
	if e = j.anchor(cp.Height, cp.BlockHash); e != nil {
		return b, e
	}
	if cp.Height > 0 {
		if e = j.anchor(cp.Height-1, b.PreviousBlockHash); e != nil {
			return b, fmt.Errorf("incorrect previous block: %w", e)
		}
	} else if b.PreviousBlockHash != "" && b.PreviousBlockHash != "0000000000000000000000000000000000000000000000000000000000000000" {
		return b, fmt.Errorf("invalid genesis parent")
	}
	return b, nil
}

// Walk newest first, bounding memory by a single old commitment. Monotonically
// decreasing heights detect cycles as well as holes. The height and original
// nested positions, never file order, identify a row.
func (j *import079Job) walkBatches(id string, visit func(indexBatch) error) error {
	s, e := j.store(id)
	if e != nil || s == nil {
		return e
	}
	var next, first, top int64
	var rule string
	for key := s.head.Commitment; key != ""; {
		if e = j.ctx.Err(); e != nil {
			return e
		}
		b, err := j.batch(s, key)
		if err != nil {
			return fmt.Errorf("%s receipt %s: %w", id, key[:min(12, len(key))], err)
		}
		cp := b.Checkpoint
		if rule == "" {
			first = cp.From
			next = cp.Height
			top = cp.Height
			rule = cp.RuleHash
		}
		if cp.Height != next || cp.From != first || cp.RuleHash != rule {
			return fmt.Errorf("%s changed rules or skipped height %d", id, next)
		}
		if err = j.event("Read "+id, "Verify old commitments", top-next, top-first+1); err != nil {
			return err
		}
		if err = visit(b); err != nil {
			return fmt.Errorf("%s at %d: %w", id, cp.Height, err)
		}
		next--
		key = cp.PreviousCommitment
	}
	if next != first-1 {
		return fmt.Errorf("incomplete %s prefix", id)
	}
	return nil
}
