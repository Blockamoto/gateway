package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Only completed ordinary verifications are memoized. No body, proof result or
// caller-owned value is retained, and nothing survives process restart. Exact
// owned bytes, selected headers and local negative authority are checked on
// every hit. An explicit full-interval audit always executes independently.
const parcelReplayVerifiedCacheLimit080 = 64

var parcelReplayVerifiedCache080 = struct {
	sync.Mutex
	entries map[string]uint64
	clock   uint64
	hits    uint64
}{entries: map[string]uint64{}}

func parcelReplayCached080(ctx context.Context, receipt parcelReplayReceipt080, raw map[string][]byte, hashAt func(int64) (string, error), read func(context.Context, int64, string) (*blockView, error), root string, attestation []byte) error {
	_, _, err := parcelReplayCachedAuthority080(ctx, receipt, raw, hashAt, read, root, attestation)
	return err
}

// Return the exact completed authority observation for a caller's publication
// fence. A nonlocal complete-owned-interval proof remains noncacheable.
func parcelReplayCachedAuthority080(ctx context.Context, receipt parcelReplayReceipt080, raw map[string][]byte, hashAt func(int64) (string, error), read func(context.Context, int64, string) (*blockView, error), root string, attestation []byte) (string, bool, error) {
	if read != nil {
		return "", false, replayParcelParent080(ctx, receipt, raw, hashAt, read, root, attestation)
	}
	key, eligible, err := parcelReplayCacheAuthority080(ctx, receipt, raw, hashAt, root, attestation)
	if err != nil {
		return "", false, err
	}
	hit := false
	if eligible {
		parcelReplayVerifiedCache080.Lock()
		_, hit = parcelReplayVerifiedCache080.entries[key]
		parcelReplayVerifiedCache080.Unlock()
	}
	if !hit {
		if err = replayParcelParent080(ctx, receipt, raw, hashAt, nil, root, attestation); err != nil {
			return "", false, err
		}
	}
	// This second fence also detects authority/key changes during a cold
	// replay; a hit does not turn previously checked headers into a snapshot.
	after, afterEligible, err := parcelReplayCacheAuthority080(ctx, receipt, raw, hashAt, root, attestation)
	if err != nil {
		return "", false, err
	}
	if afterEligible != eligible || after != key {
		return "", false, fmt.Errorf("v4 verified receipt authority changed before use")
	}
	if err = ctx.Err(); err != nil {
		return "", false, err
	}
	if !eligible {
		return key, false, nil
	}
	parcelReplayVerifiedCache080.Lock()
	defer parcelReplayVerifiedCache080.Unlock()
	if err = ctx.Err(); err != nil {
		return "", false, err
	}
	if _, exists := parcelReplayVerifiedCache080.entries[key]; !exists && len(parcelReplayVerifiedCache080.entries) >= parcelReplayVerifiedCacheLimit080 {
		var oldest string
		var order uint64
		for candidate, used := range parcelReplayVerifiedCache080.entries {
			if oldest == "" || used < order {
				oldest, order = candidate, used
			}
		}
		delete(parcelReplayVerifiedCache080.entries, oldest)
	}
	parcelReplayVerifiedCache080.clock++
	parcelReplayVerifiedCache080.entries[key] = parcelReplayVerifiedCache080.clock
	if hit {
		parcelReplayVerifiedCache080.hits++
	}
	return key, true, nil
}

func parcelReplayCacheAuthority080(ctx context.Context, receipt parcelReplayReceipt080, raw map[string][]byte, hashAt func(int64) (string, error), root string, attestation []byte) (string, bool, error) {
	if ctx == nil || hashAt == nil {
		return "", false, fmt.Errorf("v4 cache checked authority required")
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if receipt.Schema != 4 || receipt.Ord != ordParentReference || (receipt.State != "verified" && receipt.State != "rejected") || len(receipt.Blocks) == 0 || len(receipt.Blocks) > parcelReplayMaxBlocks079 || len(raw) != len(receipt.Blocks) {
		return "", false, fmt.Errorf("invalid v4 verified receipt shape")
	}
	if err := nativeOrdParentPipelineCheckBinding(receipt.Binding); err != nil {
		return "", false, err
	}
	if receipt.Provider != receipt.Binding.Provider || receipt.Parent != receipt.Binding.Parent.Reference || receipt.Child != receipt.Binding.Child.Reference || receipt.Binding.Outcome != (ordParentPipelineOutcome080{State: receipt.State, Reason: receipt.Reason, Vin: receipt.Vin, Point: receipt.Point}) {
		return "", false, fmt.Errorf("v4 cache receipt policy edge changed")
	}
	anchors := map[int64]string{}
	addAnchor := func(height int64, hash string) error {
		if height < 0 || !validHash(hash) || hash != strings.ToLower(hash) {
			return fmt.Errorf("v4 cache invalid selected anchor")
		}
		if previous := anchors[height]; previous != "" && previous != hash {
			return fmt.Errorf("v4 cache conflicting selected anchors")
		}
		anchors[height] = hash
		return nil
	}
	last, total := int64(-1), 0
	for _, ref := range receipt.Blocks {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		body := raw[ref.SHA256]
		if ref.Height <= last || !validHash(ref.SHA256) || len(body) < 81 || len(body) > parcelReplayMaxBytes079-total || recipeStoreHash(body) != ref.SHA256 {
			return "", false, fmt.Errorf("v4 cache raw byte identity changed")
		}
		last, total = ref.Height, total+len(body)
		if err := addAnchor(ref.Height, ref.Hash); err != nil {
			return "", false, err
		}
	}
	for _, anchor := range receipt.Binding.Anchors {
		if err := addAnchor(anchor.Height, anchor.BlockHash); err != nil {
			return "", false, err
		}
	}
	for _, endpoint := range []inscriptionParentReplayReference{receipt.Parent, receipt.Child} {
		if err := parcelReplayEndpoint080(endpoint); err != nil {
			return "", false, err
		}
		if err := addAnchor(endpoint.Height, endpoint.BlockHash); err != nil {
			return "", false, err
		}
	}
	localKey, eligible := "", true
	if receipt.Negative != nil {
		if err := verifyParcelScanAttestation080(ctx, root, receipt.Negative, attestation, hashAt); err != nil {
			if ctx.Err() != nil {
				return "", false, ctx.Err()
			}
			eligible = false
		} else {
			key, err := parcelScanKey079(root, false)
			if err != nil {
				eligible = false
			} else {
				localKey = recipeStoreHash(key)
			}
		}
	} else if len(attestation) != 0 {
		return "", false, fmt.Errorf("v4 cache unexpected negative authority")
	}
	heights := make([]int64, 0, len(anchors))
	for height := range anchors {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		selected, err := hashAt(height)
		if err != nil {
			return "", false, err
		}
		if selected != anchors[height] {
			return "", false, fmt.Errorf("v4 cached receipt left selected chain")
		}
	}
	return indexDigest(struct{ Receipt, Policy, Attestation, LocalKey string }{indexDigest(receipt), receipt.Binding.PolicyFingerprint, recipeStoreHash(attestation), localKey}), eligible, ctx.Err()
}
