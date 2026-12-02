package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type bTrackRow struct {
	Tx     *int                       `json:"tx_index,omitempty"`
	Input  *int                       `json:"input_index,omitempty"`
	Output *int                       `json:"output_index,omitempty"`
	Fields map[string]json.RawMessage `json:"fields"`
}
type bTrackTransaction struct {
	Index   int    `json:"tx_index"`
	ID      string `json:"txid"`
	Inputs  int    `json:"input_count"`
	Outputs int    `json:"output_count"`
}
type bTrackResult struct {
	Height       int64               `json:"height"`
	Hash         string              `json:"block_hash"`
	Index        string              `json:"index"`
	Revision     string              `json:"revision"`
	Kind         string              `json:"kind"`
	Schema       map[string]string   `json:"schema"`
	Transactions []bTrackTransaction `json:"transactions"`
	Rows         []bTrackRow         `json:"rows"`
}

func (a *app) evaluateBTrack(ctx context.Context, e bTrackEntry, b blockView) (json.RawMessage, error) {
	if !e.canRun() {
		return nil, fmt.Errorf("recipe revision requires a different Workbench interpreter")
	}
	if !b.Verification.HeaderChainMatch || !integrityVerified(b) || uint64(len(b.Transactions)) != b.TransactionCount {
		return nil, fmt.Errorf("Workbench track requires a complete selected, verified block")
	}
	raw, proof, err := exactVerifiedBlockPayload(b)
	if err != nil {
		return nil, err
	}
	anchor := map[string]any{"kind": "gateway", "network": "mainnet", "evidence": "gateway-selected-header", "height": b.Height, "block_hash": b.Hash, "size": len(raw), "sha256": hex.EncodeToString(proof.SHA[:])}
	var result bTrackResult
	if err = a.bTrackCall(ctx, "run", map[string]any{"recipe": e.Recipe, "raw": raw, "anchor": anchor}, &result); err != nil {
		return nil, err
	}
	if result.Kind != e.Kind || indexDigest(result.Schema) != indexDigest(e.Schema) || result.Rows == nil {
		return nil, fmt.Errorf("Workbench returned an incompatible result schema")
	}
	result.Height, result.Hash, result.Index, result.Revision = b.Height, b.Hash, e.ID, e.Revision
	if uint64(len(result.Transactions)) != proof.Transactions {
		return nil, fmt.Errorf("incomplete serialized transaction inventory")
	}
	for i, t := range result.Transactions {
		if t.Index != i || !validHash(t.ID) || t.Inputs < 1 || t.Outputs < 1 {
			return nil, fmt.Errorf("invalid serialized transaction inventory")
		}
	}
	for _, r := range result.Rows {
		if r.Input != nil && r.Output != nil || r.Tx == nil && (r.Input != nil || r.Output != nil) {
			return nil, fmt.Errorf("invalid source coordinate")
		}
		if r.Tx != nil {
			if *r.Tx < 0 || *r.Tx >= len(result.Transactions) {
				return nil, fmt.Errorf("transaction coordinate outside verified block")
			}
			tx := result.Transactions[*r.Tx]
			if r.Input != nil && (*r.Input < 0 || *r.Input >= tx.Inputs) || r.Output != nil && (*r.Output < 0 || *r.Output >= tx.Outputs) {
				return nil, fmt.Errorf("input/output coordinate outside verified transaction")
			}
		}
		if len(r.Fields) != len(e.Schema) {
			return nil, fmt.Errorf("incomplete result row")
		}
		for k := range e.Schema {
			if _, ok := r.Fields[k]; !ok {
				return nil, fmt.Errorf("missing result field %q", k)
			}
		}
	}
	return json.Marshal(result)
}

type bTrackConsumer struct {
	a                    *app
	e                    bTrackEntry
	store                *bTrackStore
	plan                 recipeAdmissionPlan
	binding              recipeRunBinding
	next, target         int64
	lastHash, targetHash string
}

func (a *app) openBTrackConsumer(ctx context.Context, p recipeAdmissionPlan, b recipeRunBinding) (*bTrackConsumer, error) {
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
	return &bTrackConsumer{a: a, e: e, store: s, plan: p, binding: b, next: p.EffectiveFrom, target: p.TargetHeight, targetHash: p.TargetHash}, ctx.Err()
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
		if err != nil || predecessor != c.lastHash {
			c.next = c.plan.EffectiveFrom
			c.lastHash = ""
		}
	}
	c.target, c.targetHash = height, hash
	return nil
}

func (c *bTrackConsumer) Next(ctx context.Context) (recipeConsumerProgress, error) {
	p := recipeConsumerProgress{State: "range_complete", ChainSnapshot: c.targetHash, Evidence: "selected_header_and_workbench_result"}
	for c.next <= c.target {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		hash, err := c.a.bTrackHeader(c.next)
		if err != nil {
			return p, err
		}
		_, _, found, err := c.store.Read(ctx, c.next, hash)
		if err != nil {
			return p, err
		}
		if !found {
			p.State = "ready"
			p.Work = &recipeConsumerWork{Height: c.next, PlanID: c.plan.PlanID, ChainSnapshot: c.targetHash}
			break
		}
		c.next++
		c.lastHash = hash
	}
	if c.next > c.plan.EffectiveFrom {
		h := c.next - 1
		p.VerifiedThrough = &h
		p.VerifiedHash = c.lastHash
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
	payload, err := c.a.evaluateBTrack(ctx, c.e, b)
	if err != nil {
		return err
	}
	_, err = c.store.Publish(ctx, b.Height, b.Hash, payload, c.a.recipeLocalPublicationGuard(ctx, c.binding, b.Height, b.Hash))
	if err != nil {
		return err
	}
	c.next++
	c.lastHash = b.Hash
	return nil
}
