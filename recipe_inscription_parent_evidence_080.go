package main

import (
	"context"
	"encoding/json"
	"fmt"
)

// Maintenance verifies ownership and exact policy/extent bindings. Authority
// on an actual read additionally replays with live headers and the installation
// key below; a well-formed local attestation blob is not independent proof.
func recipeParentPointOwned080(ctx context.Context, root string, f recipeImportedFact, verified map[string]int64) (parcelReplayReceipt080, map[string][]byte, []byte, error) {
	var receipt parcelReplayReceipt080
	raw := map[string][]byte{}
	if err := recipeCheckParentPointFact(f); err != nil {
		return receipt, nil, nil, err
	}
	if recipeInscriptionParentLookupVersion(f.Lookup) != 4 || f.Value.Kind != "object" {
		return receipt, nil, nil, fmt.Errorf("owned v4 relationship proof required")
	}
	var proof bitmapParentProof
	if json.Unmarshal(f.Value.Object["proof"].Bytes, &proof) != nil {
		return receipt, nil, nil, fmt.Errorf("invalid owned v4 proof")
	}
	var attestation []byte
	seen, receipts, total := map[string]bool{}, 0, int64(0)
	for _, blob := range f.Blobs {
		if err := ctx.Err(); err != nil {
			return receipt, nil, nil, err
		}
		if err := recipeCheckSourceBlobRef(blob); err != nil {
			return receipt, nil, nil, err
		}
		if seen[blob.Role+":"+blob.Hash] || verified[blob.Hash] != 0 && verified[blob.Hash] != blob.Bytes {
			return receipt, nil, nil, fmt.Errorf("duplicate or conflicting owned v4 extent")
		}
		seen[blob.Role+":"+blob.Hash] = true
		if verified[blob.Hash] == 0 {
			if err := recipeVerifySourceBlob(ctx, root, blob); err != nil {
				return receipt, nil, nil, err
			}
			if verified != nil {
				verified[blob.Hash] = blob.Bytes
			}
		}
		path := recipeSourceBlobPath(root, blob.Hash)
		switch blob.Role {
		case "receipt":
			receipts++
			if err := utxoReadJSON(ctx, path, 1<<20, &receipt); err != nil {
				return receipt, nil, nil, err
			}
		case "block":
			if blob.Bytes > parcelReplayMaxBytes079-total {
				return receipt, nil, nil, fmt.Errorf("owned v4 raw exceeds receipt budget")
			}
			total += blob.Bytes
			body, err := recipeStoreReadBounded(path, parcelReplayMaxBytes079)
			if err != nil || int64(len(body)) != blob.Bytes {
				return receipt, nil, nil, fmt.Errorf("owned v4 raw unavailable: %v", err)
			}
			raw[blob.Hash] = body
		case "attestation":
			if attestation != nil {
				return receipt, nil, nil, fmt.Errorf("duplicate owned v4 attestation")
			}
			var err error
			attestation, err = recipeStoreReadBounded(path, 64<<10)
			if err != nil {
				return receipt, nil, nil, err
			}
		default:
			return receipt, nil, nil, fmt.Errorf("unsupported owned v4 evidence role")
		}
	}
	if receipts != 1 || receipt.Schema != 4 || receipt.Ord != ordParentReference || indexDigest(receipt) != proof.EvidenceHash || receipt.Provider != f.Lookup.Provider || receipt.Parent.ID != proof.ParentID || receipt.Child.ID != proof.ChildID || receipt.Parent.Ref != proof.ParentBlocator || receipt.Child.Ref != proof.ChildBlocator || receipt.Child.BlockHash != proof.ChildBlockHash || receipt.State != proof.RelationState || len(receipt.Blocks) == 0 || len(receipt.Blocks) > parcelReplayMaxBlocks079 || len(raw) != len(receipt.Blocks) {
		return receipt, nil, nil, fmt.Errorf("owned v4 receipt binding changed")
	}
	if err := nativeOrdParentPipelineCheckBinding(receipt.Binding); err != nil {
		return receipt, nil, nil, err
	}
	if receipt.Binding.Provider != receipt.Provider || receipt.Binding.Parent.Reference != receipt.Parent || receipt.Binding.Child.Reference != receipt.Child || receipt.Binding.Outcome != (ordParentPipelineOutcome080{State: receipt.State, Reason: receipt.Reason, Vin: receipt.Vin, Point: receipt.Point}) {
		return receipt, nil, nil, fmt.Errorf("owned v4 pipeline endpoint/result mismatch")
	}
	anchors := recipeParentPointAnchors080(f)
	last := int64(-1)
	for _, block := range receipt.Blocks {
		if block.Height <= last || anchors[block.Height] != block.Hash || raw[block.SHA256] == nil {
			return receipt, nil, nil, fmt.Errorf("owned v4 raw anchor changed")
		}
		last = block.Height
	}
	for _, anchor := range receipt.Binding.Anchors {
		if anchors[anchor.Height] != anchor.BlockHash {
			return receipt, nil, nil, fmt.Errorf("owned v4 policy anchor missing")
		}
	}
	if receipt.Negative == nil {
		if len(attestation) != 0 || proof.ScanFrom != nil || proof.ScanThrough != nil || proof.EvaluationKind != "selected-chain-ordinary-parent-replay-v4" {
			return receipt, nil, nil, fmt.Errorf("unexpected owned v4 local evidence")
		}
	} else {
		n := receipt.Negative
		var a parcelScanAttestation079
		if json.Unmarshal(attestation, &a) != nil || a.Schema != 1 || indexDigest(a) != n.Attestation || a.Point != n.Point || a.Through != n.Through || a.Through != receipt.Child.Height || a.BlockCount != a.Through-a.Point.Height+1 || a.Evaluation != "locally_evaluated_complete_no_spend_v1" || !validHash(a.HashListDigest) || !validHash(a.MAC) || anchors[a.Through] != a.EndHash || proof.ScanFrom == nil || *proof.ScanFrom != a.Point.Height || proof.ScanThrough == nil || *proof.ScanThrough != a.Through || proof.EvaluationKind != "local-selected-raw-no-spend-attestation-v2" || proof.RelationState != "rejected" {
			return receipt, nil, nil, fmt.Errorf("owned v4 local evidence binding changed")
		}
	}
	return receipt, raw, attestation, ctx.Err()
}

func recipeParentPointAnchors080(f recipeImportedFact) map[int64]string {
	anchors := map[int64]string{}
	for _, anchor := range f.Evidence {
		anchors[anchor.Height] = anchor.BlockHash
	}
	return anchors
}

func recipeCheckParentPointBlobs080(ctx context.Context, root string, f recipeImportedFact, verified map[string]int64) error {
	receipt, raw, _, err := recipeParentPointOwned080(ctx, root, f, verified)
	if err != nil {
		return err
	}
	anchors := recipeParentPointAnchors080(f)
	_, err = parcelReplayOwnedBlocks080(ctx, receipt.Blocks, raw, func(height int64) (string, error) {
		if hash := anchors[height]; hash != "" {
			return hash, nil
		}
		return "", fmt.Errorf("owned v4 selected evidence unavailable")
	})
	return err
}

func recipeCheckParentPointReplay080(ctx context.Context, root string, reader *recipeTablePointLookups, f recipeImportedFact) error {
	if recipeInscriptionParentLookupVersion(f.Lookup) != 4 || f.Value.Kind == "missing" {
		return nil
	}
	if reader == nil || reader.a == nil {
		return fmt.Errorf("owned v4 local replay authority unavailable")
	}
	receipt, raw, attestation, err := recipeParentPointOwned080(ctx, root, f, nil)
	if err != nil {
		return err
	}
	hashAt := func(height int64) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		header, err := reader.a.readSelectedHeader(height)
		if err != nil {
			return "", err
		}
		digest := hash256(header)
		return reverseHex(digest[:]), nil
	}
	key, local, err := parcelReplayCachedAuthority080(ctx, receipt, raw, hashAt, nil, reader.a.dataDir, attestation)
	if err != nil {
		return err
	}
	if receipt.Negative != nil {
		return reader.rememberParentAuthority080(root, f, key, local)
	}
	return ctx.Err()
}

type recipeParentPointAuthority080 struct {
	Root  string
	Fact  recipeImportedFact
	Key   string
	Local bool
}

func (r *recipeTablePointLookups) rememberParentAuthority080(root string, fact recipeImportedFact, key string, local bool) error {
	if !recipeStoreHashValid(key) {
		return fmt.Errorf("completed v4 authority fingerprint unavailable")
	}
	id := root + ":" + recipeImportedFactKey(fact)
	if old, have := r.parentAuthorities080[id]; have {
		if old.Key != key || old.Local != local || indexDigest(old.Fact) != indexDigest(fact) {
			return fmt.Errorf("used v4 parent authority changed")
		}
		return nil
	}
	encoded, err := json.Marshal(fact)
	if err != nil {
		return err
	}
	var owned recipeImportedFact
	if err = json.Unmarshal(encoded, &owned); err != nil {
		return err
	}
	if r.parentAuthorities080 == nil {
		r.parentAuthorities080 = map[string]recipeParentPointAuthority080{}
	}
	r.parentAuthorities080[id] = recipeParentPointAuthority080{Root: root, Fact: owned, Key: key, Local: local}
	return nil
}

// Called after checkHeadersLocked, under the same selected-header publication
// lease. Reuse those checked anchors without reacquiring the header mutex. This
// only re-owns/hashes bounded local bytes and rechecks the actual installation
// key; a changed authority fails rather than initiating policy replay or a scan.
func (r *recipeTablePointLookups) checkParentAuthorities080(ctx context.Context) error {
	for _, used := range r.parentAuthorities080 {
		if err := ctx.Err(); err != nil {
			return err
		}
		receipt, raw, attestation, err := recipeParentPointOwned080(ctx, used.Root, used.Fact, nil)
		if err != nil {
			return err
		}
		if r.a == nil || receipt.Negative == nil {
			return fmt.Errorf("used v4 negative authority unavailable")
		}
		hashAt := func(height int64) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if hash := r.anchors[height]; hash != "" {
				return hash, nil
			}
			return "", fmt.Errorf("v4 publication anchor was not fenced")
		}
		key, local, err := parcelReplayCacheAuthority080(ctx, receipt, raw, hashAt, r.a.dataDir, attestation)
		if err != nil {
			return err
		}
		if key != used.Key || local != used.Local {
			return fmt.Errorf("used v4 negative authority changed before publication")
		}
	}
	return ctx.Err()
}
