package main

import (
	"context"
	"encoding/json"
	"fmt"
)

type bTrackStateSpec struct {
	Origin int64    `json:"origin"`
	Slots  []string `json:"slots"`
	Keyed  bool     `json:"keyed,omitempty"`
	Ledger bool     `json:"ledger,omitempty"`
}

// Rows and the resulting state share one immutable unit and one pack publication.
// The origin is part of the saved recipe. Its first unit has no parent.
type bTrackCheckpoint struct {
	Root       string            `json:"root,omitempty"`
	ParentHash string            `json:"parent_hash,omitempty"`
	ParentUnit string            `json:"parent_unit,omitempty"`
	Values     map[string]uint64 `json:"values"`
}

type bTrackPrior struct {
	Hash, Unit, Root string
	Values           map[string]uint64
}

func (e bTrackEntry) checkState(cp *bTrackCheckpoint) error {
	if e.State == nil && cp == nil {
		return nil
	}
	if e.State == nil || cp == nil || len(cp.Values) != len(e.State.Slots) {
		return fmt.Errorf("Workbench checkpoint has incompatible state")
	}
	if e.State.Keyed != (cp.Root != "") || (e.State.Keyed && cp.Root != bEmptyTree && !recipeStoreHashValid(cp.Root)) {
		return fmt.Errorf("invalid Workbench keyed checkpoint")
	}
	for _, name := range e.State.Slots {
		if _, ok := cp.Values[name]; !ok {
			return fmt.Errorf("Workbench checkpoint lacks state slot %q", name)
		}
	}
	return nil
}

// Decode only checkpoint metadata when resuming, even if the result has many rows.
func (e bTrackEntry) checkpoint(raw json.RawMessage, height int64, hash string) (*bTrackCheckpoint, error) {
	var r struct {
		Height          *int64 `json:"height"`
		Hash            string `json:"block_hash"`
		Index, Revision string
		Checkpoint      *bTrackCheckpoint
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if r.Height == nil || *r.Height != height || r.Hash != hash || r.Index != e.ID || r.Revision != e.Revision {
		return nil, fmt.Errorf("Workbench checkpoint identity differs at height %d", height)
	}
	return r.Checkpoint, e.validateCheckpoint(r.Checkpoint, height)
}

func (e bTrackEntry) validateCheckpoint(cp *bTrackCheckpoint, height int64) error {
	if err := e.checkState(cp); err != nil {
		return err
	}
	if height < e.State.Origin || (height == e.State.Origin && (cp.ParentHash != "" || cp.ParentUnit != "")) ||
		(height > e.State.Origin && (!recipeStoreHashValid(cp.ParentHash) || !recipeStoreHashValid(cp.ParentUnit))) {
		return fmt.Errorf("invalid Workbench checkpoint parent at height %d", height)
	}
	return nil
}

func (a *app) bTrackPrior(ctx context.Context, s *bTrackStore, e bTrackEntry, h int64) (bTrackPrior, error) {
	var prior bTrackPrior
	if e.State == nil || h == e.State.Origin {
		return prior, nil
	}
	if h < e.State.Origin {
		return prior, fmt.Errorf("block precedes declared state origin %d", e.State.Origin)
	}
	hash, err := a.bTrackHeader(h - 1)
	if err != nil {
		return prior, err
	}
	raw, unit, found, err := s.Read(ctx, h-1, hash)
	if err != nil {
		return prior, fmt.Errorf("read predecessor checkpoint at height %d: %w", h-1, err)
	}
	if !found {
		return prior, fmt.Errorf("state needs the selected checkpoint at height %d; run the missing interval starting at the declared origin %d or an existing checkpoint", h-1, e.State.Origin)
	}
	cp, err := e.checkpoint(raw, h-1, hash)
	if err != nil {
		return prior, err
	}
	return bTrackPrior{hash, unit, cp.Root, cp.Values}, nil
}

// The outer guard holds the selected headers and exact recipe revision throughout
// publication. Every Workbench writer takes that fence before entering a pack lock.
func (p bTrackPrior) guard(ctx context.Context, s *bTrackStore, height int64, outer recipeStoreGuard) recipeStoreGuard {
	if p.Unit == "" {
		return outer
	}
	return func(publish func() error) error {
		return outer(func() error {
			_, unit, found, err := s.Read(ctx, height-1, p.Hash)
			if err != nil {
				return err
			}
			if !found || unit != p.Unit {
				return fmt.Errorf("Workbench predecessor checkpoint changed at height %d", height-1)
			}
			return publish()
		})
	}
}

func (a *app) planBTrackState(ctx context.Context, resolved resolvedSavedRecipe, q *indexRunProgress) error {
	q.RangeMode = "continuous_prefix"
	q.Reason = fmt.Sprintf("State begins at height %d. Each block commits its rows and state together.", resolved.Origin)
	if q.From == resolved.Origin {
		return nil
	}
	e, err := readBTrackFile(a.dataDir, resolved.ID, resolved.Revision)
	if err != nil {
		return err
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		return err
	}
	prior, err := a.bTrackPrior(ctx, s, e, q.From)
	if err != nil {
		q.State, q.AdmissionState, q.RequiresLeadIn = "needs_prerequisite", "blocked", true
		q.Reason = err.Error()
		return ctx.Err()
	}
	q.RecipeStateToken = prior.Unit
	q.Reason = fmt.Sprintf("Continue from the saved checkpoint at height %d.", q.From-1)
	return nil
}
