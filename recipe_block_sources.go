package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const recipeHeaderSource = "bitcoin.header"
const recipeBlockSource = "bitcoin.block"
const recipeBlockBodySource = "bitcoin.block_body"
const recipeHeaderSourceProfile = "gateway-owned-selected-header-events-v1"
const recipeBlockSourceProfile = "gateway-owned-verified-block-events-v1"
const recipeBlockBodySourceProfile = "gateway-owned-verified-block-body-events-v1"

func recipeWholeBlockSource(source string) bool {
	return source == recipeHeaderSource || source == recipeBlockSource || source == recipeBlockBodySource
}
func recipeHeaderSourceFromBlock(ctx context.Context, block blockView) (map[string]recipeOrderedValue, error) {
	header := block.verifiedHeader
	if header == nil {
		raw, _, err := exactVerifiedBlockPayload(block)
		if err != nil {
			return nil, err
		}
		header = raw[:80]
	}
	return recipeHeaderSourceEvent(ctx, block.Height, block.Hash, header)
}
func (a *app) recipeHeaderRunBlock(ctx context.Context, height int64) (blockView, error) {
	if err := ctx.Err(); err != nil {
		return blockView{}, err
	}
	header, err := a.readSelectedHeader(height)
	if err != nil {
		return blockView{}, err
	}
	digest := hash256(header)
	return blockView{Height: height, Hash: reverseHex(digest[:]), PreviousBlockHash: reverseHex(header[4:36]), verifiedHeader: append([]byte(nil), header...), VerificationState: "selected_header_only", Verification: verificationView{HeaderChainMatch: true}}, nil
}

func (p *recipeProgram) evaluateBlockSourceInto(ctx context.Context, block blockView, sink func(recipeRowProposal) error) error {
	if p == nil || !recipeWholeBlockSource(p.definition.Source) || block.Height < p.definition.Origin {
		return fmt.Errorf("invalid complete-source projection")
	}
	var event map[string]recipeOrderedValue
	var err error
	if p.definition.Source == recipeHeaderSource {
		event, err = recipeHeaderSourceFromBlock(ctx, block)
	} else if p.definition.Source == recipeBlockBodySource {
		event, err = recipeBlockBodySourceEvent(ctx, block)
	} else {
		event, err = recipeBlockSourceEvent(ctx, block)
	}
	if err != nil {
		return err
	}
	return p.evaluateOrderedSparseEventsInto(ctx, func(emit func(map[string]recipeOrderedValue) error) error { return emit(event) }, sink)
}
func recipeBlockSourceFields(source string) []recipeFieldCapability {
	if !recipeWholeBlockSource(source) {
		return nil
	}
	fields := []recipeFieldCapability{}
	add := func(kind string, names ...string) {
		for _, name := range names {
			fields = append(fields, recipeFieldCapability{Path: []string{name}, Type: recipeTypeSpec{Types: []string{kind}}})
		}
	}
	add("text", "kind", "block", "previous_block", "merkle_root")
	add("uint", "height", "version", "time", "bits", "nonce")
	add("bytes", "raw_header")
	if source == recipeBlockBodySource {
		fields = []recipeFieldCapability{}
		add("text", "kind", "block")
		add("bytes", "raw_header")
	}
	if source == recipeBlockSource || source == recipeBlockBodySource {
		add("text", "body_sha256")
		add("uint", "transaction_count", "serialized_bytes", "stripped_bytes", "weight")
		add("bytes", "raw_block")
	}
	return fields
}

// Hash-only retained bodies have no height claim. Their event deliberately
// omits height rather than substituting genesis or granting prefix coverage.
func recipeBlockBodySourceEvent(ctx context.Context, block blockView) (map[string]recipeOrderedValue, error) {
	if ctx == nil {
		return nil, fmt.Errorf("body source context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var owned *recipeOrderedOwnedSource
	if prepared := runPrepared(ctx); prepared != nil && prepared.block.Height == block.Height && prepared.block.Hash == block.Hash {
		if prepared.orderedErr != nil {
			return nil, prepared.orderedErr
		}
		owned = prepared.orderedSource
	}
	if owned == nil && block.verifiedRawProof != nil {
		// A body event needs only the immutable bytes and scalar inventory.
		// Check the owned copy against the original private parser receipt,
		// including the historical rule context. Ignore mutable decoded
		// transaction details and display totals, just as a reparse would.
		proof := *block.verifiedRawProof
		if proof.verifiedBlockIdentity != proof.original || proof.strippedBytes < 81 ||
			proof.strippedBytes > proof.Bytes || proof.Bytes > rawSegmentBlockBytes ||
			proof.Bytes != len(block.verifiedRaw) {
			return nil, fmt.Errorf("verified raw block receipt changed")
		}
		block.verifiedRawProof = &proof
		block.verifiedRaw = append([]byte(nil), block.verifiedRaw...)
		if _, _, err := exactVerifiedBlockPayload(block); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return recipeOwnedBodyFields(block.verifiedRaw, &proof, proof.strippedBytes, 3*proof.strippedBytes+proof.Bytes), nil
	}
	if owned == nil {
		// A decoded legacy view has no original receipt. Preserve its full,
		// strict source validation without granting a new historical exception.
		raw, _, err := exactVerifiedBlockPayload(block)
		if err != nil {
			return nil, err
		}
		checked, err := parseBlockAtTarget(block.recheckTarget(raw), raw, "owned block body source", false)
		if err != nil || !integrityVerified(checked) {
			return nil, fmt.Errorf("invalid body source: %v", err)
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		owned = &recipeOrderedOwnedSource{block: checked}
	}
	b := owned.block
	if b.verifiedRawProof == nil || len(b.verifiedRaw) < 81 || b.TransactionCount == 0 || b.TransactionCount != uint64(len(b.Transactions)) || b.StrippedBytes < 0 || b.Weight < 0 {
		return nil, fmt.Errorf("incomplete owned body source")
	}
	return recipeOwnedBodyFields(b.verifiedRaw, b.verifiedRawProof, b.StrippedBytes, b.Weight), nil
}

func recipeOwnedBodyFields(raw []byte, proof *verifiedBlockBytes, stripped, weight int) map[string]recipeOrderedValue {
	return map[string]recipeOrderedValue{
		"kind":              rovText("block_body"),
		"block":             rovText(proof.Hash),
		"raw_header":        rovBytes(raw[:80]),
		"raw_block":         {Kind: "bytes", Bytes: raw},
		"body_sha256":       rovText(hex.EncodeToString(proof.SHA[:])),
		"transaction_count": rovUint(proof.Transactions),
		"serialized_bytes":  rovUint(uint64(len(raw))),
		"stripped_bytes":    rovUint(uint64(stripped)),
		"weight":            rovUint(uint64(weight)),
	}
}

// These adapters establish byte identity, not selected-chain authority. Header
// admission, consensus-context checks and publication fences belong to callers.
func recipeHeaderSourceEvent(ctx context.Context, height int64, hash string, header []byte) (map[string]recipeOrderedValue, error) {
	if ctx == nil {
		return nil, fmt.Errorf("header source context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if height < 0 || !validHash(hash) || len(header) != 80 {
		return nil, fmt.Errorf("header source identity/extent invalid")
	}
	digest := hash256(header)
	if reverseHex(digest[:]) != hash {
		return nil, fmt.Errorf("header source bytes differ from anchor")
	}
	return map[string]recipeOrderedValue{"kind": rovText("header"), "height": rovUint(uint64(height)), "block": rovText(hash), "previous_block": rovText(reverseHex(header[4:36])), "merkle_root": rovText(reverseHex(header[36:68])), "version": rovUint(uint64(binary.LittleEndian.Uint32(header[:4]))), "time": rovUint(uint64(binary.LittleEndian.Uint32(header[68:72]))), "bits": rovUint(uint64(binary.LittleEndian.Uint32(header[72:76]))), "nonce": rovUint(uint64(binary.LittleEndian.Uint32(header[76:80]))), "raw_header": rovBytes(header)}, nil
}

func recipeBlockSourceEvent(ctx context.Context, block blockView) (map[string]recipeOrderedValue, error) {
	if ctx == nil {
		return nil, fmt.Errorf("complete block source context required")
	}
	if prepared := runPrepared(ctx); prepared != nil && prepared.block.Height == block.Height && prepared.block.Hash == block.Hash {
		if prepared.orderedErr != nil {
			return nil, prepared.orderedErr
		}
		if prepared.orderedSource != nil {
			return recipeOwnedBlockSourceEvent(ctx, prepared.orderedSource)
		}
	}
	owned, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return nil, err
	}
	return recipeOwnedBlockSourceEvent(ctx, owned)
}
func recipeOwnedBlockSourceEvent(ctx context.Context, owned *recipeOrderedOwnedSource) (map[string]recipeOrderedValue, error) {
	if owned == nil || len(owned.block.verifiedRaw) < 81 {
		return nil, fmt.Errorf("owned complete block source required")
	}
	block := owned.block
	event, err := recipeHeaderSourceEvent(ctx, block.Height, block.Hash, block.verifiedRaw[:80])
	if err != nil {
		return nil, err
	}
	if !integrityVerified(block) || block.TransactionCount != uint64(len(block.Transactions)) || block.TransactionCount == 0 || block.StrippedBytes < 0 || block.Weight < 0 {
		return nil, fmt.Errorf("owned block inventory differs from verified bytes")
	}
	proof := block.verifiedRawProof
	if proof == nil {
		return nil, fmt.Errorf("owned block byte receipt required")
	}
	event["kind"] = rovText("block")
	event["raw_block"] = recipeOrderedValue{Kind: "bytes", Bytes: block.verifiedRaw}
	event["body_sha256"] = rovText(hex.EncodeToString(proof.SHA[:]))
	event["transaction_count"] = rovUint(block.TransactionCount)
	event["serialized_bytes"] = rovUint(uint64(len(block.verifiedRaw)))
	event["stripped_bytes"] = rovUint(uint64(block.StrippedBytes))
	event["weight"] = rovUint(uint64(block.Weight))
	return event, nil
}
