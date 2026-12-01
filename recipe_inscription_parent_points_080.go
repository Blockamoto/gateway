package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

const recipeInscriptionParentLookupProfile080 = "gateway-selected-ordinary-inscription-parent-replay-point-v4"

// These are additional bindings. The old three revisions/fingerprints stay
// installed for frozen recipe definitions and already-owned imported facts.
func recipeInscriptionParentLookupBindings080() []recipeSourceLookup {
	policy, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil {
		return nil
	}
	result := []recipeSourceLookup{}
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		lookup := recipeSourceLookup{Name: "ordinary_parent_" + strings.ReplaceAll(provider, "-", "_"), Source: "bitcoin.inscription_parent", Provider: provider, Key: "inscription_pair", Type: "inscription_parent"}
		lookup.Revision = indexDigest(struct{ Profile, Source, Provider, Key, Type string }{recipeInscriptionParentLookupProfile080, lookup.Source, lookup.Provider, lookup.Key, lookup.Type})
		lookup.SemanticHash = indexDigest(struct {
			Revision, Network, Policy, Authority string
			Verifier                             int
		}{lookup.Revision, "bitcoin-mainnet", policy, "ordinary-v4-policy-bound-owned-receipts-raw-and-local-attestations-v1", blockVerifierVersion})
		result = append(result, lookup)
	}
	return result
}

func recipeInscriptionParentLookupVersion(lookup *recipeSourceLookup) int {
	if lookup == nil || lookup.Source != "bitcoin.inscription_parent" {
		return 0
	}
	for _, versions := range []struct {
		version  int
		bindings []recipeSourceLookup
	}{{3, recipeInscriptionParentLookupBindings()}, {4, recipeInscriptionParentLookupBindings080()}} {
		for _, binding := range versions.bindings {
			binding.Name = lookup.Name
			if binding == *lookup {
				return versions.version
			}
		}
	}
	return 0
}

func (r *recipeTablePointLookups) readParent080(ctx context.Context, lookup recipeSourceLookup, key string) (recipeOrderedValue, error) {
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	childPosition, parentPosition, ok := recipeInscriptionParentKey(key, r.block.Height)
	if !ok || recipeInscriptionParentLookupVersion(&lookup) != 4 {
		return recipeOrderedValue{}, fmt.Errorf("ordinary relationship requires its pinned v4 source and positional pair")
	}
	cacheKey := recipeParentPointCacheKey(lookup, key)
	if result, have := r.parentFacts[cacheKey]; have {
		if result.Value.Kind == "object" {
			var proof bitmapParentProof
			if r.a == nil || json.Unmarshal(result.Value.Object["proof"].Bytes, &proof) != nil || proof.ReplayVersion != 4 {
				return recipeOrderedValue{}, fmt.Errorf("cached ordinary relationship proof unavailable")
			}
			hashAt := func(height int64) (string, error) {
				if err := ctx.Err(); err != nil {
					return "", err
				}
				header, err := r.a.readSelectedHeader(height)
				if err != nil {
					return "", err
				}
				digest := hash256(header)
				return reverseHex(digest[:]), nil
			}
			if err := loadParcelReplay080(ctx, r.a.dataDir, proof.EvidenceHash, proof.ParentID, proof.ChildID, proof.ParentBlocator, proof.ChildBlocator, proof.RelationState, hashAt); err != nil {
				return recipeOrderedValue{}, err
			}
		}
		return result.Value, ctx.Err()
	}
	source, err := r.parentSource(ctx, lookup.Provider)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	anchors := map[int64]string{}
	originalHashAt := source.hashAt
	source.hashAt = func(height int64) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		hash, err := originalHashAt(height)
		if err != nil {
			return "", err
		}
		if height < 0 || !validHash(hash) || hash != strings.ToLower(hash) {
			return "", fmt.Errorf("ordinary relationship selected anchor invalid")
		}
		if previous := r.anchors[height]; previous != "" && previous != hash {
			return "", fmt.Errorf("ordinary relationship selected anchor changed")
		}
		anchors[height], r.anchors[height] = hash, hash
		return hash, ctx.Err()
	}
	for _, height := range []int64{childPosition.Height, parentPosition.Height} {
		if _, err = source.hashAt(height); err != nil {
			return recipeOrderedValue{}, err
		}
	}
	if anchors[r.block.Height] != r.block.Hash {
		return recipeOrderedValue{}, fmt.Errorf("ordinary relationship child is on a replaced branch")
	}
	parentBlock := r.block
	if parentPosition.Height != r.block.Height {
		parentBlock, err = source.blockAt(ctx, parentPosition.Height)
		if err != nil {
			return recipeOrderedValue{}, err
		}
		if parentBlock.Height != parentPosition.Height || parentBlock.Hash != anchors[parentPosition.Height] {
			return recipeOrderedValue{}, fmt.Errorf("ordinary relationship parent raw source changed")
		}
	}
	child, haveChild, err := r.parentOccurrence(ctx, r.block, childPosition)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	parent, haveParent, err := r.parentOccurrence(ctx, parentBlock, parentPosition)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	result := recipeParentPointResult{Value: recipeOrderedValue{Kind: "missing"}}
	if haveChild && haveParent {
		parts := strings.Split(key, ";")
		// Parent membership is decided by the ordinary declaration stage in
		// the pipeline. The host only selects authenticated endpoint coordinates.
		proof, err := replayInscriptionParent080(ctx, source, r.block, child, inscriptionParentReplayReference{ID: parent.ID, Ref: parts[1], BlockHash: parentBlock.Hash, Height: parentBlock.Height, TxIndex: parent.TxIndex, Index: parent.Index}, lookup.Provider)
		if err != nil {
			if ctx.Err() != nil {
				return recipeOrderedValue{}, ctx.Err()
			}
			return recipeOrderedValue{}, fmt.Errorf("%w: ordinary relationship replay unavailable (%v)", errRecipeDependencyUnavailable, err)
		}
		if proof == nil || !proof.Verified || proof.ReplayVersion != 4 || !validHash(proof.EvidenceHash) {
			return recipeOrderedValue{}, fmt.Errorf("ordinary relationship v4 proof unavailable")
		}
		encoded, err := json.Marshal(proof)
		if err != nil {
			return recipeOrderedValue{}, err
		}
		result.Value = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"child_ref": rovText(parts[0]), "parent_ref": rovText(parts[1]), "state": rovText(proof.RelationState), "proof": rovBytes(encoded)}}
		var receipt parcelReplayReceipt080
		path := parcelReplayReceiptPath080(source.root, proof.EvidenceHash)
		if err = readBitmapJSON(ctx, path, &receipt); err != nil {
			return recipeOrderedValue{}, err
		}
		if indexDigest(receipt) != proof.EvidenceHash || receipt.Provider != lookup.Provider {
			return recipeOrderedValue{}, fmt.Errorf("ordinary relationship receipt source changed")
		}
		if err = recipeParentPointAddBlob080(ctx, &result, "receipt", path); err != nil {
			return recipeOrderedValue{}, err
		}
		for _, block := range receipt.Blocks {
			if _, err = source.hashAt(block.Height); err != nil {
				return recipeOrderedValue{}, err
			}
			if anchors[block.Height] != block.Hash {
				return recipeOrderedValue{}, fmt.Errorf("ordinary relationship raw evidence left selected chain")
			}
			if err = recipeParentPointAddBlob080(ctx, &result, "block", parcelReplayBlockPath080(source.root, block.SHA256)); err != nil {
				return recipeOrderedValue{}, err
			}
			if result.Blobs[len(result.Blobs)-1].Ref.Hash != block.SHA256 {
				return recipeOrderedValue{}, fmt.Errorf("ordinary relationship raw digest changed")
			}
		}
		if receipt.Negative != nil {
			if _, err = source.hashAt(receipt.Negative.Through); err != nil {
				return recipeOrderedValue{}, err
			}
			if err = recipeParentPointAddBlob080(ctx, &result, "attestation", parcelReplayAttestationPath080(source.root, receipt.Negative.Attestation)); err != nil {
				return recipeOrderedValue{}, err
			}
		}
	}
	heights := make([]int64, 0, len(anchors))
	for height := range anchors {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		if _, err = source.hashAt(height); err != nil {
			return recipeOrderedValue{}, err
		}
		result.Evidence = append(result.Evidence, recipeTablePointEvidence{Height: height, BlockHash: anchors[height]})
	}
	if r.parentFacts == nil {
		r.parentFacts = map[string]recipeParentPointResult{}
	}
	r.parentFacts[cacheKey] = result
	return result.Value, ctx.Err()
}

func recipeParentPointAddBlob080(ctx context.Context, result *recipeParentPointResult, role, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > parcelReplayMaxBytes079 {
		return fmt.Errorf("ordinary relationship evidence extent invalid")
	}
	hash, err := recipeSourceFileDigest(ctx, file)
	if err != nil {
		return err
	}
	result.Blobs = append(result.Blobs, recipeSourceBlobInput{Ref: recipeSourceBlob{Role: role, Hash: hash, Bytes: info.Size()}, Path: path})
	return ctx.Err()
}
