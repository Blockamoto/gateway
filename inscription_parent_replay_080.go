package main

import (
	"context"
	"fmt"
	"strings"
)

// The v4 producer supplies authenticated evidence to the ordinary composition.
// All declaration, placement, movement and relationship decisions belong to
// that composition. The frozen v3 producer remains available to old bindings.
func replayInscriptionParent080(ctx context.Context, source inscriptionParentReplaySource, childBlock blockView, occurrence inscriptionOccurrence, parent inscriptionParentReplayReference, provider string) (*bitmapParentProof, error) {
	if ctx == nil || source.app == nil || source.hashAt == nil || source.blockAt == nil {
		return nil, fmt.Errorf("selected-chain source required for ordinary parent replay")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	owned, err := recipeOrderedSourceFromBlock(ctx, childBlock)
	if err != nil {
		return nil, err
	}
	childBlock = owned.block
	canonical := source.hashAt
	base := ordSelectedBackend{satlineBackend: ordContextBackend{contextSatlineBackend{appSatlineBackend{source.app}, ctx}}, canonical: canonical}
	b := &parcelCaptureBackend079{satlineBackend: base, app: source.app, ctx: ctx, hashAt: canonical, blockAt: source.blockAt, rawSpender: source.spender, rawTransaction: source.transaction, childHeight: childBlock.Height, blocks: map[int64]blockView{}}
	if err = b.capture(childBlock); err != nil {
		return nil, err
	}
	parentBlock, err := b.BlockByHeight(parent.Height)
	if err != nil {
		return nil, err
	}
	child := inscriptionParentReplayReference{ID: occurrence.ID, Ref: inscriptionCoordinate(uint32(occurrence.TxIndex), occurrence.Index, childBlock.Height), BlockHash: childBlock.Hash, Height: childBlock.Height, TxIndex: occurrence.TxIndex, Index: occurrence.Index}
	result, err := runOrdParentPipeline080(ctx, b, canonical, parentBlock, childBlock, parent, child, provider)
	if err != nil {
		return nil, err
	}
	if result.State != "verified" && result.State != "rejected" {
		return nil, fmt.Errorf("parent replay %s: %s", result.State, result.Reason)
	}
	blocks := make([]blockView, 0, len(b.blocks))
	for _, block := range b.blocks {
		blocks = append(blocks, block)
	}
	read := func(ctx context.Context, height int64, hash string) (*blockView, error) {
		block, err := source.blockAt(ctx, height)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(block.Hash, hash) {
			return nil, fmt.Errorf("ordinary parent proof source changed")
		}
		return &block, nil
	}
	hash, err := storeParcelReplay080(ctx, source.root, parent, child, provider, result, blocks, canonical, b.negative, read)
	if err != nil {
		return nil, err
	}
	proof := &bitmapParentProof{ReplayVersion: 4, ParentID: parent.ID, ChildID: child.ID, RelationState: result.State, ParentBlocator: parent.Ref, ChildBlocator: child.Ref, ChildBlockHash: child.BlockHash, EvaluationKind: "selected-chain-ordinary-parent-replay-v4", Verified: true, EvidenceHash: hash}
	if b.negative != nil {
		proof.EvaluationKind = "local-selected-raw-no-spend-attestation-v2"
		from, through := b.negative.Point.Height, b.negative.Through
		proof.ScanFrom, proof.ScanThrough = &from, &through
		proof.AuditNote = "Locally evaluated no-spend scan. Independent replay needs verified Bitcoin block bytes for this interval; Raw Off may leave those bytes unretained."
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return proof, nil
}

func bitmapParcelReplayVersion(id string) int {
	switch id {
	case bitmapReplayParcelID:
		return 4
	case bitmapReplayParcelLegacyID:
		return 3
	}
	return 0
}
