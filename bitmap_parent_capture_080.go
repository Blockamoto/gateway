package main

import (
	"context"
	"fmt"
	"path/filepath"
)

// The current generation verifies v4 evidence only. Its separate store ID and
// profile prevent a saved v3 decision from silently acquiring new semantics.
func verifyBitmapCandidateEvidence080(ctx context.Context, a *app, candidate bitmapDevelopmentCandidate, hashAt func(int64) (string, error)) error {
	p := candidate.Provenance
	if p == nil {
		if candidate.Eligibility == "eligible" {
			return fmt.Errorf("selected Parcel is missing ordinary replay evidence")
		}
		return nil
	}
	validKind := p.EvaluationKind == "selected-chain-ordinary-parent-replay-v4" || p.EvaluationKind == "local-selected-raw-no-spend-attestation-v2" && p.RelationState == "rejected"
	if p.ReplayVersion != 4 || !p.Verified || !validKind || candidate.Kind != "parcel" || candidate.District == nil || candidate.Transaction == nil || !candidate.SelectedParentDeclared || len(candidate.ParentBlocators) != 1 || candidate.ParentBlocators[0] != p.ParentBlocator || p.ChildBlocator != candidate.Blocator || p.ChildBlockHash != candidate.RevealHash || (p.RelationState != "verified" && p.RelationState != "rejected") {
		return fmt.Errorf("ordinary Parcel replay candidate binding mismatch")
	}
	if candidate.Eligibility == "eligible" && p.RelationState != "verified" || candidate.Eligibility == "ineligible" && p.RelationState != "rejected" {
		return fmt.Errorf("ordinary Parcel replay result does not match candidate eligibility")
	}
	var receipt parcelReplayReceipt080
	if !validHash(p.EvidenceHash) || readBitmapJSON(ctx, parcelReplayReceiptPath080(a.dataDir, p.EvidenceHash), &receipt) != nil || indexDigest(receipt) != p.EvidenceHash {
		return fmt.Errorf("ordinary Parcel replay receipt unavailable")
	}
	if receipt.Parent.ID != p.ParentID || receipt.Child.ID != p.ChildID || candidate.ID != "" && candidate.ID != receipt.Child.ID || receipt.Child.Height != candidate.RevealHeight || receipt.Child.BlockHash != candidate.RevealHash || receipt.Child.TxIndex != candidate.TxIndex || receipt.Child.Index != candidate.InscriptionIndex || receipt.Child.Ref != candidate.Blocator {
		return fmt.Errorf("ordinary Parcel candidate differs from authenticated child endpoint")
	}
	if p.EvaluationKind == "local-selected-raw-no-spend-attestation-v2" {
		if receipt.Negative == nil || p.ScanFrom == nil || p.ScanThrough == nil || *p.ScanFrom != receipt.Negative.Point.Height || *p.ScanThrough != receipt.Negative.Through {
			return fmt.Errorf("ordinary Parcel local scan interval binding mismatch")
		}
	} else if receipt.Negative != nil || p.ScanFrom != nil || p.ScanThrough != nil {
		return fmt.Errorf("ordinary Parcel replay evidence kind mismatch")
	}
	d, err := bitmapHeadAt(ctx, a.dataDir, bitmapStandardDistrictID, candidate.RevealHeight)
	if err != nil {
		return err
	}
	if d == nil || d.ProfileHash != bitmapProfileHash(bitmapStandardProfile("district")) || d.BlockHash != candidate.RevealHash || !d.LastBlock.BlockEvaluated || !d.LastBlock.CompleteScope {
		return fmt.Errorf("selected District interpretation unavailable for ordinary Parcel")
	}
	var selected bitmapDevelopmentCandidate
	have, err := newOrdinalTree(filepath.Join(bitmapDevelopmentDir(a.dataDir, bitmapStandardDistrictID), "pages"), d.WinnerRoot).withContext(ctx).get(bitmapTargetKey(*candidate.District, nil), &selected)
	if err != nil {
		return err
	}
	if !have || selected.Kind != "district" || selected.Transaction != nil || selected.District == nil || *selected.District != *candidate.District || selected.Blocator != p.ParentBlocator || selected.Selection != "selected" || selected.Eligibility != "eligible" {
		return fmt.Errorf("ordinary Parcel parent is not the selected District")
	}
	if selected.ID != "" && selected.ID != receipt.Parent.ID || selected.RevealHeight != receipt.Parent.Height || selected.RevealHash != receipt.Parent.BlockHash || selected.TxIndex != receipt.Parent.TxIndex || selected.InscriptionIndex != receipt.Parent.Index || selected.Blocator != receipt.Parent.Ref {
		return fmt.Errorf("ordinary Parcel selected District differs from authenticated parent endpoint")
	}
	return loadParcelReplay080(ctx, a.dataDir, p.EvidenceHash, p.ParentID, p.ChildID, p.ParentBlocator, p.ChildBlocator, p.RelationState, hashAt)
}
