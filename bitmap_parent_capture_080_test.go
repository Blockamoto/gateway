package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Called by the real v4 receipt fixture so candidate-context checks reuse its
// authenticated proof rather than duplicating the expensive parent pipeline.
// The later District checkpoint below is an explicit controlled unit-test
// context. It is not evidence of complete mainnet District prefix processing.
func parcelReplayV4CandidateContextChecks(t *testing.T, a *app, blocks map[int64]blockView, parent, child inscriptionParentReplayReference, evidenceHash, oldHash string, hashAt func(int64) (string, error)) {
	t.Helper()
	ctx := context.Background()
	districtValue, err := openBitmapStoredConsumer(ctx, a, bitmapStandardDistrictID)
	if err != nil {
		t.Fatal(err)
	}
	defer districtValue.Close()
	district := districtValue.(*bitmapRunConsumer)
	district.districtBitcoin = true
	if err = district.Apply(ctx, blocks[parent.Height], nil); err != nil {
		t.Fatal("real ordinary District origin", err)
	}
	districtNumber, transactionNumber := uint64(0), uint64(0)
	proof := &bitmapParentProof{ReplayVersion: 4, ParentID: parent.ID, ChildID: child.ID, ParentBlocator: parent.Ref, ChildBlocator: child.Ref, ChildBlockHash: child.BlockHash, RelationState: "verified", EvaluationKind: "selected-chain-ordinary-parent-replay-v4", Verified: true, EvidenceHash: evidenceHash}
	candidate := bitmapDevelopmentCandidate{ID: child.ID, Kind: "parcel", District: &districtNumber, Transaction: &transactionNumber, Blocator: child.Ref, RevealHeight: child.Height, RevealHash: child.BlockHash, TxIndex: child.TxIndex, InscriptionIndex: child.Index, ParentBlocators: []string{parent.Ref}, SelectedParentDeclared: true, Eligibility: "eligible", Selection: "selected", Provenance: proof}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, candidate, hashAt); err == nil || !strings.Contains(err.Error(), "selected District interpretation unavailable") {
		t.Fatal("bounded origin checkpoint became full child-height coverage", err)
	}
	// Retain the actual ordinary-derived winner. Only its later checked
	// checkpoint context is controlled here, so receipt/version/reorg checks
	// can be isolated from the unavailable full prefix.
	controlled := *district.head
	controlled.Previous = district.head.Commitment
	controlled.Height, controlled.BlockHash = child.Height, child.BlockHash
	controlled.LastBlock = bitmapDevelopmentBlock{Height: child.Height, BlockHash: child.BlockHash, BlockEvaluated: true, CompleteScope: true, WinnerBlocators: []string{}}
	tree := newOrdinalTree(filepath.Join(district.dir, "pages"), controlled.BlockRoot).withContext(ctx)
	if err = tree.put(fmt.Sprintf("%016x", child.Height), controlled.LastBlock); err != nil {
		t.Fatal(err)
	}
	controlled.BlockRoot, err = tree.flush()
	if err != nil {
		t.Fatal(err)
	}
	if err = district.publish(ctx, controlled); err != nil {
		t.Fatal("controlled selected District checkpoint", err)
	}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, candidate, hashAt); err != nil {
		t.Fatal("current candidate rejected valid v4 proof in controlled District context", err)
	}
	encodedCandidate, _ := json.Marshal(candidate)
	var storedCandidate bitmapDevelopmentCandidate
	if err = json.Unmarshal(encodedCandidate, &storedCandidate); err != nil || storedCandidate.ID != "" {
		t.Fatal("canonical stored candidate identity representation changed", err)
	}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, storedCandidate, hashAt); err != nil {
		t.Fatal("canonical ID-empty candidate rejected", err)
	}
	for _, test := range []struct {
		name   string
		change func(*bitmapDevelopmentCandidate)
	}{
		{"child_id", func(c *bitmapDevelopmentCandidate) { c.ID = parent.ID }},
		{"child_kind", func(c *bitmapDevelopmentCandidate) { c.Kind = "district" }},
		{"child_height", func(c *bitmapDevelopmentCandidate) { c.RevealHeight++ }},
		{"child_hash", func(c *bitmapDevelopmentCandidate) { c.RevealHash = strings.Repeat("a", 64) }},
		{"child_tx_index", func(c *bitmapDevelopmentCandidate) { c.TxIndex++ }},
		{"child_reveal_index", func(c *bitmapDevelopmentCandidate) { c.InscriptionIndex++ }},
		{"missing_parent_ref", func(c *bitmapDevelopmentCandidate) { c.ParentBlocators = nil }},
		{"wrong_parent_ref", func(c *bitmapDevelopmentCandidate) { c.ParentBlocators = []string{child.Ref} }},
		{"extra_parent_ref", func(c *bitmapDevelopmentCandidate) { c.ParentBlocators = []string{parent.Ref, child.Ref} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := candidate
			test.change(&changed)
			if err := verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, changed, hashAt); err == nil {
				t.Fatal("candidate endpoint substitution accepted")
			}
		})
	}
	winnerTree := newOrdinalTree(filepath.Join(district.dir, "pages"), district.head.WinnerRoot).withContext(ctx)
	var actualParent bitmapDevelopmentCandidate
	if have, err := winnerTree.get(bitmapTargetKey(districtNumber, nil), &actualParent); err != nil || !have {
		t.Fatal("controlled selected parent unavailable", err)
	}
	originalWinnerRoot := district.head.WinnerRoot
	for _, test := range []struct {
		name   string
		change func(*bitmapDevelopmentCandidate)
	}{
		{"parent_id", func(c *bitmapDevelopmentCandidate) { c.ID = child.ID }},
		{"parent_kind", func(c *bitmapDevelopmentCandidate) { c.Kind = "parcel" }},
		{"parent_transaction", func(c *bitmapDevelopmentCandidate) { c.Transaction = &transactionNumber }},
		{"parent_height", func(c *bitmapDevelopmentCandidate) { c.RevealHeight++ }},
		{"parent_hash", func(c *bitmapDevelopmentCandidate) { c.RevealHash = strings.Repeat("a", 64) }},
		{"parent_tx_index", func(c *bitmapDevelopmentCandidate) { c.TxIndex++ }},
		{"parent_reveal_index", func(c *bitmapDevelopmentCandidate) { c.InscriptionIndex++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := actualParent
			test.change(&changed)
			tree := newOrdinalTree(filepath.Join(district.dir, "pages"), originalWinnerRoot).withContext(ctx)
			// A malformed persisted row can carry an ID despite normal canonical
			// serialization omitting it; deliberately bypass MarshalJSON here.
			type plainCandidate bitmapDevelopmentCandidate
			if err := tree.put(bitmapTargetKey(districtNumber, nil), plainCandidate(changed)); err != nil {
				t.Fatal(err)
			}
			root, err := tree.flush()
			if err != nil {
				t.Fatal(err)
			}
			head := *district.head
			head.Previous, head.WinnerRoot = head.Commitment, root
			if err := district.publish(ctx, head); err != nil {
				t.Fatal(err)
			}
			defer func() {
				restored := *district.head
				restored.Previous, restored.WinnerRoot = restored.Commitment, originalWinnerRoot
				if err := district.publish(ctx, restored); err != nil {
					t.Fatal("restore selected parent", err)
				}
			}()
			if err := verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, candidate, hashAt); err == nil {
				t.Fatal("selected parent endpoint substitution accepted")
			}
		})
	}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelLegacyID, candidate, hashAt); err == nil {
		t.Fatal("frozen v3 candidate accepted v4 proof")
	}
	oldProof := *proof
	oldProof.ReplayVersion, oldProof.EvaluationKind, oldProof.EvidenceHash = 3, "selected-chain-satpoint-replay-v3", oldHash
	oldCandidate := candidate
	oldCandidate.Provenance = &oldProof
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, oldCandidate, hashAt); err == nil {
		t.Fatal("current v4 candidate accepted frozen v3 proof")
	}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelLegacyID, oldCandidate, hashAt); err != nil {
		t.Fatal("frozen v3 reader changed under controlled context", err)
	}
	replaced := func(height int64) (string, error) {
		if height == parent.Height {
			return strings.Repeat("f", 64), nil
		}
		return hashAt(height)
	}
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, candidate, replaced); err == nil {
		t.Fatal("current candidate reused proof after parent reorg")
	}
	wrong := *proof
	wrong.ParentBlocator = "954i0.792435"
	wrongCandidate := candidate
	wrongCandidate.Provenance = &wrong
	if err = verifyBitmapCandidateEvidence079(ctx, a, bitmapReplayParcelID, wrongCandidate, hashAt); err == nil {
		t.Fatal("current candidate detached proof from selected District winner")
	}
	t.Log("real v4 proof + real District origin; later selected-District checkpoint is explicitly controlled unit context, not full-prefix evidence")
}
