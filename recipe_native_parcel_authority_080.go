package main

import (
	"context"
	"encoding/json"
	"fmt"
)

// A completed proof read is an authority observation, including a rejected
// relationship. Keep only its immutable proof and fingerprint, not its raw
// evidence or caller-owned values, until the native head publication fence.
type nativeParcelParentAuthority080 struct {
	Proof bitmapParentProof
	Key   string
	Local bool
}

func (s *nativeParcelBitcoinState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	value, err := s.recipeParcelState.ReadOrdered(ctx, key)
	if err != nil || key.Table != "parent_replay" || value.Kind == "missing" {
		return value, err
	}
	if err = s.rememberParentAuthority(ctx, key, value); err != nil {
		return recipeOrderedValue{}, &recipeParcelUnavailable{cause: err}
	}
	return value, nil
}

func (s *nativeParcelBitcoinState) ownedParentProof(ctx context.Context, proof bitmapParentProof) (parcelReplayReceipt080, map[string][]byte, []byte, error) {
	var receipt parcelReplayReceipt080
	if s.s == nil || s.s.id != bitmapReplayParcelID || s.s.a == nil || s.s.hashAt == nil || proof.ReplayVersion != 4 || !proof.Verified || !validHash(proof.EvidenceHash) {
		return receipt, nil, nil, fmt.Errorf("native V4 completed parent authority required")
	}
	if err := readBitmapJSON(ctx, parcelReplayReceiptPath080(s.s.root, proof.EvidenceHash), &receipt); err != nil {
		return receipt, nil, nil, err
	}
	provider := s.s.parcelRecipeProvider
	if provider == "" {
		provider = "retained-raw"
	}
	if indexDigest(receipt) != proof.EvidenceHash || receipt.Provider != provider || receipt.Parent.ID != proof.ParentID || receipt.Child.ID != proof.ChildID || receipt.Parent.Ref != proof.ParentBlocator || receipt.Child.Ref != proof.ChildBlocator || receipt.Child.BlockHash != proof.ChildBlockHash || receipt.Child.Height != s.block.Height || receipt.Child.BlockHash != s.block.Hash || receipt.State != proof.RelationState {
		return receipt, nil, nil, fmt.Errorf("native V4 parent proof differs from its completed receipt")
	}
	if receipt.Negative != nil {
		if proof.EvaluationKind != "local-selected-raw-no-spend-attestation-v2" || proof.RelationState != "rejected" || proof.ScanFrom == nil || proof.ScanThrough == nil || *proof.ScanFrom != receipt.Negative.Point.Height || *proof.ScanThrough != receipt.Negative.Through {
			return receipt, nil, nil, fmt.Errorf("native V4 local scan binding changed")
		}
	} else if proof.EvaluationKind != "selected-chain-ordinary-parent-replay-v4" || proof.ScanFrom != nil || proof.ScanThrough != nil {
		return receipt, nil, nil, fmt.Errorf("native V4 parent evidence kind changed")
	}
	raw, attestation, err := parcelReplayOwnedBytes080(ctx, s.s.root, receipt, false)
	return receipt, raw, attestation, err
}

func (s *nativeParcelBitcoinState) rememberParentAuthority(ctx context.Context, stateKey recipeStateKey, value recipeOrderedValue) error {
	var proof bitmapParentProof
	if stateKey.Table != "parent_replay" || value.Kind != "object" || value.Object["proof"].Kind != "bytes" || json.Unmarshal(value.Object["proof"].Bytes, &proof) != nil || value.Object["child_ref"].Text != proof.ChildBlocator || value.Object["parent_ref"].Text != proof.ParentBlocator || value.Object["state"].Text != proof.RelationState || stateKey.Key != proof.ChildBlocator+";"+proof.ParentBlocator {
		return fmt.Errorf("native V4 parent read binding changed")
	}
	receipt, raw, attestation, err := s.ownedParentProof(ctx, proof)
	if err != nil {
		return err
	}
	key, local, err := parcelReplayCachedAuthority080(ctx, receipt, raw, s.s.hashAt, nil, s.s.a.dataDir, attestation)
	if err != nil {
		return err
	}
	if old, have := s.parentAuthorities[stateKey.Key]; have && (old.Key != key || old.Local != local || indexDigest(old.Proof) != indexDigest(proof)) {
		return fmt.Errorf("native V4 used parent authority changed")
	}
	if s.parentAuthorities == nil {
		s.parentAuthorities = map[string]nativeParcelParentAuthority080{}
	}
	s.parentAuthorities[stateKey.Key] = nativeParcelParentAuthority080{Proof: proof, Key: key, Local: local}
	return ctx.Err()
}

func (s *nativeParcelBitcoinState) publicationContext(ctx context.Context) context.Context {
	if len(s.parentAuthorities) == 0 {
		return ctx
	}
	return context.WithValue(ctx, indexRunPublicationKey{}, func() error {
		if err := checkIndexRunPublication(ctx); err != nil {
			return err
		}
		for _, used := range s.parentAuthorities {
			receipt, raw, attestation, err := s.ownedParentProof(ctx, used.Proof)
			if err != nil {
				return err
			}
			// Native publish holds its writer/head fence but no selected-header
			// mutex. Recheck live anchors here; no replay or scan occurs under
			// the publication guard when authority changes.
			key, local, err := parcelReplayCacheAuthority080(ctx, receipt, raw, s.s.hashAt, s.s.a.dataDir, attestation)
			if err != nil {
				return err
			}
			if key != used.Key || local != used.Local {
				return fmt.Errorf("native V4 used parent authority changed before publication")
			}
		}
		return ctx.Err()
	})
}
