package main

import (
	"context"

	"encoding/json"
	"fmt"
)

type bTrackRow struct {
	Tx     *int                       `json:"tx_index,omitempty"`
	Input  *int                       `json:"input_index,omitempty"`
	Output *int                       `json:"output_index,omitempty"`
	Item   *int                       `json:"item_index,omitempty"`
	Fields map[string]json.RawMessage `json:"fields"`
}
type bTrackTransaction struct {
	Index   int    `json:"tx_index"`
	ID      string `json:"txid"`
	Inputs  int    `json:"input_count"`
	Outputs int    `json:"output_count"`
}
type bTrackResult struct {
	Height           int64               `json:"height"`
	Hash             string              `json:"block_hash"`
	Index            string              `json:"index"`
	Revision         string              `json:"revision"`
	Kind             string              `json:"kind"`
	Schema           map[string]string   `json:"schema"`
	Transactions     []bTrackTransaction `json:"transactions"`
	TransactionCount int                 `json:"transaction_count,omitempty"`
	Rows             []bTrackRow         `json:"rows"`
	Checkpoint       *bTrackCheckpoint   `json:"checkpoint,omitempty"`
}

func (a *app) evaluateBTrack(ctx context.Context, e bTrackEntry, b blockView) (json.RawMessage, error) {
	return a.evaluateBTrackFrom(ctx, e, b, bTrackPrior{})
}

func (a *app) evaluateBTrackFrom(_ context.Context, _ bTrackEntry, _ blockView, _ bTrackPrior) (json.RawMessage, error) {
	return nil, fmt.Errorf("archived definitions are read-only")
}

type bTrackConsumer struct {
	a                    *app
	e                    bTrackEntry
	store                *bTrackStore
	plan                 recipeAdmissionPlan
	binding              recipeRunBinding
	next, target         int64
	lastHash, targetHash string
	lastUnit, startUnit  string
	pending              bTrackPrior
}

func (a *app) openBTrackConsumer(ctx context.Context, p recipeAdmissionPlan, b recipeRunBinding, saved indexRunProgress) (*bTrackConsumer, error) {
	if p.Index != b.Index || p.Revision != b.Revision || p.SemanticHash != b.Fingerprint || recipeAdmissionDigest(p) != p.PlanID {
		return nil, fmt.Errorf("invalid Workbench binding")
	}
	e, err := readBTrackFile(a.dataDir, p.Index, p.Revision)
	if err != nil {
		return nil, err
	}
	if !e.canRun() || e.SemanticHash != b.Fingerprint {
		return nil, fmt.Errorf("incompatible Workbench revision")
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		return nil, err
	}
	c := &bTrackConsumer{a: a, e: e, store: s, plan: p, binding: b, next: p.EffectiveFrom, target: p.TargetHeight, targetHash: p.TargetHash, startUnit: saved.RecipeStateToken}
	if e.State != nil && saved.Height >= c.next && recipeStoreHashValid(saved.Commitment) {
		// The run cursor is advisory. A matching selected unit can restore
		// the prefix without reopening every earlier result after restart.
		hash, err := a.bTrackHeader(saved.Height)
		if err == nil && hash == saved.BlockHash {
			raw, unit, found, err := s.Read(ctx, saved.Height, hash)
			if err != nil {
				return nil, err
			}
			if found && unit == saved.Commitment {
				if _, err = e.checkpoint(raw, saved.Height, hash); err != nil {
					return nil, err
				}
				c.next, c.lastHash, c.lastUnit = saved.Height+1, hash, unit
			}
		}
	}
	return c, ctx.Err()
}

func (c *bTrackConsumer) Rebind(ctx context.Context, height int64, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	selected, err := c.a.bTrackHeader(height)
	if err != nil {
		return err
	}
	if selected != hash {
		return fmt.Errorf("target header changed")
	}
	choice, _ := runSelection(c.plan.Request, c.e.ID)
	if c.plan.Request.Out != nil || !choice.Live {
		if height != c.plan.TargetHeight || hash != c.plan.TargetHash {
			return fmt.Errorf("finite target changed; review the new selected chain")
		}
	}
	if c.next > c.plan.EffectiveFrom {
		predecessor, err := c.a.bTrackHeader(c.next - 1)
		if err != nil || predecessor != c.lastHash || c.next > height+1 {
			c.next = c.plan.EffectiveFrom
			c.lastHash, c.lastUnit = "", ""
			c.pending = bTrackPrior{}
		}
	}
	c.target, c.targetHash = height, hash
	return nil
}

func (c *bTrackConsumer) Next(ctx context.Context) (recipeConsumerProgress, error) {
	p := recipeConsumerProgress{State: "range_complete", ChainSnapshot: c.targetHash, Evidence: "expected_block_hash_and_workbench_result"}
	var prior bTrackPrior
	if c.e.State != nil && c.next <= c.target {
		var err error
		prior, err = c.a.bTrackPrior(ctx, c.store, c.e, c.next)
		if err != nil {
			return p, err
		}
		if c.next == c.plan.EffectiveFrom && prior.Unit != c.startUnit {
			return p, fmt.Errorf("the reviewed starting checkpoint changed; review the selected interval again")
		}
		if c.next > c.plan.EffectiveFrom && (prior.Unit != c.lastUnit || prior.Hash != c.lastHash) {
			return p, fmt.Errorf("selected predecessor changed during Workbench checkpoint read")
		}
	}
	for c.next <= c.target {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		hash, err := c.a.bTrackHeader(c.next)
		if err != nil {
			return p, err
		}
		raw, unit, found, err := c.store.Read(ctx, c.next, hash)
		if err != nil {
			return p, err
		}
		if !found {
			p.State = "ready"
			c.pending = prior
			p.Work = &recipeConsumerWork{Height: c.next, PlanID: c.plan.PlanID, ChainSnapshot: c.targetHash, StateCommitment: prior.Unit}
			break
		}
		if c.e.State != nil {
			cp, err := c.e.checkpoint(raw, c.next, hash)
			if err != nil {
				return p, err
			}
			if cp.ParentUnit != prior.Unit || cp.ParentHash != prior.Hash {
				return p, fmt.Errorf("saved Workbench checkpoint has a different predecessor at height %d", c.next)
			}
			prior = bTrackPrior{hash, unit, cp.Root, cp.Values}
			c.lastUnit = unit
		}
		c.next++
		c.lastHash = hash
	}
	if c.next > c.plan.EffectiveFrom {
		h := c.next - 1
		p.VerifiedThrough = &h
		p.VerifiedHash = c.lastHash
		p.StateCommitment = c.lastUnit
	}
	if c.e.State != nil {
		target, err := c.a.bTrackHeader(c.target)
		if err != nil || target != c.targetHash {
			return p, fmt.Errorf("selected target changed during Workbench checkpoint read")
		}
	}
	return p, nil
}

func (c *bTrackConsumer) Apply(ctx context.Context, w recipeConsumerWork, b blockView, _ *inscriptionBlockResult, _ ...*recipeTransactionSource) error {
	if w.Height != b.Height || w.Height != c.next || w.Height > c.target || w.PlanID != c.plan.PlanID || w.ChainSnapshot != c.targetHash {
		return fmt.Errorf("Workbench source does not match admitted work")
	}
	if err := checkIndexRunPublication(ctx); err != nil {
		return err
	}
	prior := c.pending
	if prior.Unit != w.StateCommitment || (c.e.State != nil && w.Height == c.plan.EffectiveFrom && prior.Unit != c.startUnit) {
		return fmt.Errorf("Workbench work predecessor changed")
	}
	payload, err := c.a.evaluateBTrackFrom(ctx, c.e, b, prior)
	if err != nil {
		return err
	}
	guard := c.a.recipeLocalPublicationGuard(ctx, c.binding, b.Height, b.Hash)
	if c.e.State != nil {
		outer := guard
		guard = func(publish func() error) error {
			return outer(func() error {
				target, err := c.a.blockHashTargetLocked(c.target)
				if err != nil {
					return err
				}
				if target.HashDisplay != w.ChainSnapshot {
					return fmt.Errorf("selected Workbench run target changed before checkpoint publication")
				}
				return publish()
			})
		}
	}
	unit, err := c.store.Publish(ctx, b.Height, b.Hash, payload, prior.guard(ctx, c.store, b.Height, guard))
	if err != nil {
		return err
	}
	c.next++
	c.lastHash = b.Hash
	c.pending = bTrackPrior{}
	if c.e.State != nil {
		c.lastUnit = unit
	}
	return nil
}
