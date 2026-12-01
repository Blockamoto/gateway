package main

// Version 4 receipts bind an ordinary parent-policy composition and own their
// evidence independently of frozen version 3 generations. A receipt is only a
// replay transcript; selected District/candidate admission remains the caller's
// separate responsibility.
import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"./internal/updateapply"
)

type parcelReplayReceipt080 struct {
	Schema   int                              `json:"schema"`
	Ord      string                           `json:"ord_reference"`
	Provider string                           `json:"provider"`
	Parent   inscriptionParentReplayReference `json:"parent"`
	Child    inscriptionParentReplayReference `json:"child"`
	Binding  ordParentPipelineBinding080      `json:"pipeline_binding"`
	State    string                           `json:"state"`
	Reason   string                           `json:"reason"`
	Vin      int                              `json:"vin"`
	Point    satlinePoint                     `json:"point"`
	Negative *parcelReplayNegative079         `json:"negative,omitempty"`
	Blocks   []parcelReplayBlock079           `json:"blocks"`
}

func parcelReplayEndpoint080(endpoint inscriptionParentReplayReference) error {
	txid, index, err := inscriptionParts(endpoint.ID)
	if err != nil || endpoint.Height < 0 || endpoint.TxIndex < 0 || endpoint.ID != txid+"i"+fmt.Sprint(index) || uint64(index) != uint64(endpoint.Index) || !validHash(endpoint.BlockHash) || endpoint.BlockHash != strings.ToLower(endpoint.BlockHash) || endpoint.Ref != inscriptionCoordinate(uint32(endpoint.TxIndex), endpoint.Index, endpoint.Height) {
		return fmt.Errorf("invalid v4 canonical inscription endpoint")
	}
	return nil
}

// Replay re-owns every raw block and recomputes all intermediate policy edges.
// Neither a self-consistent supplied request nor a supplied initial satpoint is
// accepted as authority. An optional reader is an explicit complete Raw audit.
func replayParcelParent080(ctx context.Context, receipt parcelReplayReceipt080, raw map[string][]byte, hashAt func(int64) (string, error), read func(context.Context, int64, string) (*blockView, error), root string, attestation []byte) error {
	if ctx == nil {
		return fmt.Errorf("v4 replay context required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if receipt.Schema != 4 || receipt.Ord != ordParentReference || (receipt.State != "verified" && receipt.State != "rejected") || hashAt == nil {
		return fmt.Errorf("invalid ordinary parent v4 receipt")
	}
	if err := parcelReplayEndpoint080(receipt.Parent); err != nil {
		return err
	}
	if err := parcelReplayEndpoint080(receipt.Child); err != nil {
		return err
	}
	if err := nativeOrdParentPipelineCheckBinding(receipt.Binding); err != nil {
		return err
	}
	if receipt.Binding.Provider != receipt.Provider || receipt.Binding.Parent.Reference != receipt.Parent || receipt.Binding.Child.Reference != receipt.Child || receipt.Binding.Outcome != (ordParentPipelineOutcome080{State: receipt.State, Reason: receipt.Reason, Vin: receipt.Vin, Point: receipt.Point}) {
		return fmt.Errorf("v4 receipt differs from its ordinary pipeline endpoints/result")
	}
	if receipt.Negative == nil && len(attestation) != 0 || receipt.Negative != nil && (receipt.Negative.Through != receipt.Child.Height || receipt.Negative.Point.Height < 0 || receipt.Negative.Point.Height > receipt.Negative.Through || !validHash(receipt.Negative.Attestation)) {
		return fmt.Errorf("v4 negative evidence interval changed")
	}
	blocks, err := parcelReplayOwnedBlocks080(ctx, receipt.Blocks, raw, hashAt)
	if err != nil {
		return err
	}
	parentBlock, parentHave := blocks[receipt.Parent.Height]
	childBlock, childHave := blocks[receipt.Child.Height]
	if !parentHave || !childHave || parentBlock.Hash != receipt.Parent.BlockHash || childBlock.Hash != receipt.Child.BlockHash {
		return fmt.Errorf("v4 authenticated endpoint blocks unavailable")
	}
	anchors := map[int64]string{}
	for height, block := range blocks {
		anchors[height] = block.Hash
	}
	var checkedRead func(context.Context, int64, string) (*blockView, error)
	if read != nil {
		checkedRead = func(ctx context.Context, height int64, hash string) (*blockView, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			acquired, err := read(ctx, height, hash)
			if err != nil || acquired == nil {
				return nil, fmt.Errorf("v4 audit raw block unavailable: %w", err)
			}
			owned, err := recipeOrderedSourceFromBlock(ctx, *acquired)
			if err != nil {
				return nil, err
			}
			block := owned.block
			if block.Height != height || block.Hash != hash {
				return nil, fmt.Errorf("v4 audit raw block identity changed")
			}
			if previous := anchors[height]; previous != "" && previous != hash {
				return nil, fmt.Errorf("v4 audit mixes selected branches")
			}
			anchors[height] = hash
			return &block, ctx.Err()
		}
	}
	backend := &parcelReplayBackend080{parcelReplayBackend079: &parcelReplayBackend079{blocks: blocks, through: receipt.Child.Height, ctx: ctx, hashAt: hashAt, readRaw: checkedRead}, root: root, ownedScan: attestation, negativeV4: receipt.Negative}
	result, err := runOrdParentPipeline080(ctx, backend, hashAt, parentBlock, childBlock, receipt.Parent, receipt.Child, receipt.Provider)
	if err != nil {
		return err
	}
	if result.State != receipt.State || result.Reason != receipt.Reason || result.Vin != receipt.Vin || result.Point != receipt.Point || indexDigest(result.Binding) != indexDigest(receipt.Binding) {
		return fmt.Errorf("v4 ordinary parent policy binding or result differs")
	}
	if receipt.Negative != nil && !backend.negativeUsed {
		return fmt.Errorf("v4 receipt carries unused negative authority")
	}
	// The native adapter bypasses table imports, so it needs its own final
	// fence over every raw/audit anchor in addition to the pipeline's fence.
	heights := make([]int64, 0, len(anchors))
	for height := range anchors {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		if err := ctx.Err(); err != nil {
			return err
		}
		selected, err := hashAt(height)
		if err != nil || !strings.EqualFold(selected, anchors[height]) {
			return fmt.Errorf("v4 selected raw evidence changed before completion")
		}
	}
	return ctx.Err()
}

// The caller supplies a completed pipeline result, but publication independently
// replays it. Raw extents/attestations live in v4, never by v3-GC cross-reference.
func storeParcelReplay080(ctx context.Context, root string, parent, child inscriptionParentReplayReference, provider string, result ordParentPipelineResult080, blocks []blockView, hashAt func(int64) (string, error), negative *parcelReplayNegative079, read func(context.Context, int64, string) (*blockView, error)) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("v4 receipt context required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(blocks) == 0 || len(blocks) > parcelReplayMaxBlocks079 {
		return "", fmt.Errorf("v4 receipt block count outside budget")
	}
	receipt := parcelReplayReceipt080{Schema: 4, Ord: ordParentReference, Provider: provider, Parent: parent, Child: child, Binding: result.Binding, State: result.State, Reason: result.Reason, Vin: result.Vin, Point: result.Point, Negative: negative, Blocks: []parcelReplayBlock079{}}
	raw := map[string][]byte{}
	total := 0
	for _, block := range blocks {
		owned, err := recipeOrderedSourceFromBlock(ctx, block)
		if err != nil {
			return "", err
		}
		body := owned.block.verifiedRaw
		if len(body) < 81 || len(body) > parcelReplayMaxBytes079-total {
			return "", fmt.Errorf("v4 receipt raw extent outside budget")
		}
		total += len(body)
		digest := recipeStoreHash(body)
		raw[digest] = body
		receipt.Blocks = append(receipt.Blocks, parcelReplayBlock079{Height: owned.block.Height, Hash: owned.block.Hash, SHA256: digest})
	}
	sort.Slice(receipt.Blocks, func(i, j int) bool { return receipt.Blocks[i].Height < receipt.Blocks[j].Height })
	var attestation []byte
	if negative != nil {
		if !validHash(negative.Attestation) {
			return "", fmt.Errorf("v4 negative attestation digest unavailable")
		}
		// Capture produces the existing local attestation. Validate and copy it;
		// neither the installation key nor a v3 receipt becomes a v4 dependency.
		var a parcelScanAttestation079
		if err := readBitmapJSON(ctx, parcelScanAttestationPath079(root, negative.Attestation), &a); err != nil {
			return "", err
		}
		attestation, _ = json.Marshal(a)
		if err := verifyParcelScanAttestation080(ctx, root, negative, attestation, hashAt); err != nil {
			return "", err
		}
		// Creating a receipt consumes the completed local evaluation. A caller
		// may explicitly audit with loadParcelReplayWithSource080 afterwards.
		read = nil
	}
	if err := replayParcelParent080(ctx, receipt, raw, hashAt, read, root, attestation); err != nil {
		return "", err
	}
	if err := parcelReplayWriteRaw080(ctx, root, raw); err != nil {
		return "", err
	}
	if negative != nil {
		if err := parcelReplayWriteMetadata080(ctx, parcelReplayAttestationPath080(root, negative.Attestation), attestation); err != nil {
			return "", err
		}
	}
	// Recheck after evidence writes, immediately before the visible receipt.
	for _, ref := range receipt.Blocks {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		selected, err := hashAt(ref.Height)
		if err != nil || !strings.EqualFold(selected, ref.Hash) {
			return "", fmt.Errorf("v4 selected evidence changed before receipt publication")
		}
	}
	if negative != nil {
		if err := verifyParcelScanAttestation080(ctx, root, negative, attestation, hashAt); err != nil {
			return "", err
		}
	}
	hash := indexDigest(receipt)
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	if err = parcelReplayWriteMetadata080(ctx, parcelReplayReceiptPath080(root, hash), encoded); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	return hash, nil
}

func parcelReplayWriteMetadata080(ctx context.Context, path string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(old, raw) {
			return fmt.Errorf("existing immutable v4 metadata changed")
		}
		return ctx.Err()
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := writeBitmapChainBytes(ctx, path, raw); err != nil {
		return err
	}
	return ctx.Err()
}

func loadParcelReplay080(ctx context.Context, root, hash, expectedParent, expectedChild, expectedParentBlocator, expectedChildBlocator, expectedState string, hashAt func(int64) (string, error)) error {
	return loadParcelReplayWithSource080(ctx, root, hash, expectedParent, expectedChild, expectedParentBlocator, expectedChildBlocator, expectedState, hashAt, nil)
}

func loadParcelReplayWithSource080(ctx context.Context, root, hash, expectedParent, expectedChild, expectedParentBlocator, expectedChildBlocator, expectedState string, hashAt func(int64) (string, error), read func(context.Context, int64, string) (*blockView, error)) error {
	if ctx == nil || !validHash(hash) || !isInscriptionID(expectedParent) || !isInscriptionID(expectedChild) || !bitmapValidInscriptionBlocator(expectedParentBlocator) || !bitmapValidInscriptionBlocator(expectedChildBlocator) || (expectedState != "verified" && expectedState != "rejected") {
		return fmt.Errorf("invalid expected v4 Parcel relationship")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var receipt parcelReplayReceipt080
	if err := readBitmapJSON(ctx, parcelReplayReceiptPath080(root, hash), &receipt); err != nil {
		return err
	}
	if indexDigest(receipt) != hash {
		return fmt.Errorf("v4 receipt digest mismatch")
	}
	if !strings.EqualFold(receipt.Parent.ID, expectedParent) || !strings.EqualFold(receipt.Child.ID, expectedChild) || receipt.Parent.Ref != expectedParentBlocator || receipt.Child.Ref != expectedChildBlocator || receipt.State != expectedState {
		return fmt.Errorf("v4 receipt relationship does not match candidate")
	}
	raw, attestation, err := parcelReplayOwnedBytes080(ctx, root, receipt, read != nil)
	if err != nil {
		return err
	}
	return parcelReplayCached080(ctx, receipt, raw, hashAt, read, root, attestation)
}

// Re-own the bounded immutable evidence without replaying policy. A native
// publication fence uses this same loader as an ordinary receipt read. Only an
// explicit full-interval audit may proceed without a local attestation blob.
func parcelReplayOwnedBytes080(ctx context.Context, root string, receipt parcelReplayReceipt080, allowMissingAttestation bool) (map[string][]byte, []byte, error) {
	if receipt.Schema != 4 || len(receipt.Blocks) == 0 || len(receipt.Blocks) > parcelReplayMaxBlocks079 {
		return nil, nil, fmt.Errorf("invalid v4 receipt extent")
	}
	raw := map[string][]byte{}
	total := int64(0)
	for _, ref := range receipt.Blocks {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if !validHash(ref.SHA256) {
			return nil, nil, fmt.Errorf("invalid v4 raw digest")
		}
		path := parcelReplayBlockPath080(root, ref.SHA256)
		if err := updateapply.CheckPath(path); err != nil {
			return nil, nil, err
		}
		stat, err := os.Stat(path)
		if err != nil {
			return nil, nil, err
		}
		if stat.Size() < 81 || stat.Size() > parcelReplayMaxBytes079-total {
			return nil, nil, fmt.Errorf("v4 receipt exceeds bounded raw read budget")
		}
		total += stat.Size()
		body, err := recipeStoreReadBounded(path, parcelReplayMaxBytes079)
		if err != nil {
			return nil, nil, err
		}
		raw[ref.SHA256] = body
	}
	var attestation []byte
	if receipt.Negative != nil {
		if !validHash(receipt.Negative.Attestation) {
			return nil, nil, fmt.Errorf("invalid v4 local attestation digest")
		}
		path := parcelReplayAttestationPath080(root, receipt.Negative.Attestation)
		if err := updateapply.CheckPath(path); err != nil {
			return nil, nil, err
		}
		var err error
		attestation, err = recipeStoreReadBounded(path, 64<<10)
		if err != nil && !allowMissingAttestation {
			return nil, nil, err
		}
	}
	return raw, attestation, ctx.Err()
}

func parcelReplayBlockPath080(root, hash string) string {
	return filepath.Join(root, "indexes", "bitmap-parent-replay-v4", "blocks", hash[:2], hash+".block")
}
func parcelReplayReceiptPath080(root, hash string) string {
	return filepath.Join(root, "indexes", "bitmap-parent-replay-v4", "receipts", hash[:2], hash+".json")
}
func parcelReplayAttestationPath080(root, hash string) string {
	return filepath.Join(root, "indexes", "bitmap-parent-replay-v4", "attestations", hash[:2], hash+".json")
}

// This is the existing installation-local no-spend contract, over a v4-owned
// copy of the attestation. The real installation key is read without creating
// or copying it; possession of an attestation blob alone supplies no authority.
func verifyParcelScanAttestation080(ctx context.Context, root string, negative *parcelReplayNegative079, raw []byte, hashAt func(int64) (string, error)) error {
	if ctx == nil || negative == nil || !validHash(negative.Attestation) || hashAt == nil || len(raw) == 0 || len(raw) > 64<<10 {
		return fmt.Errorf("v4 local scan attestation unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var a parcelScanAttestation079
	if json.Unmarshal(raw, &a) != nil || a.Schema != 1 || indexDigest(a) != negative.Attestation || a.Point != negative.Point || a.Through != negative.Through || a.Through < a.Point.Height || a.BlockCount != a.Through-a.Point.Height+1 || !validHash(a.HashListDigest) || a.Evaluation != "locally_evaluated_complete_no_spend_v1" {
		return fmt.Errorf("v4 local scan attestation binding changed")
	}
	key, err := parcelScanKey079(root, false)
	if err != nil {
		return err
	}
	actual, err := hex.DecodeString(a.MAC)
	if err != nil || !hmac.Equal(actual, mustDecodeParcelMAC079(parcelScanMAC079(a, key))) {
		return fmt.Errorf("v4 local scan attestation is not from this installation")
	}
	selected, err := hashAt(a.Through)
	if err != nil || !strings.EqualFold(selected, a.EndHash) {
		return fmt.Errorf("v4 local scan attestation left selected chain")
	}
	return ctx.Err()
}

type parcelReplayBackend080 struct {
	*parcelReplayBackend079
	root         string
	ownedScan    []byte
	negativeV4   *parcelReplayNegative079
	negativeUsed bool
}

func (b *parcelReplayBackend080) OrdParentPipelineAnchors080() []recipeTablePointEvidence {
	anchors := make([]recipeTablePointEvidence, 0, len(b.blocks))
	for height, block := range b.blocks {
		anchors = append(anchors, recipeTablePointEvidence{Height: height, BlockHash: block.Hash})
	}
	return anchors
}

func (b *parcelReplayBackend080) SpenderPoint(point satlinePoint) (spenderLookupView, error) {
	if err := b.ctx.Err(); err != nil {
		return spenderLookupView{}, err
	}
	// The frozen raw-fact backend can prove a positive spend, or absence when
	// every block is already owned. Its v3 attestation branch stays disabled.
	value, err := b.parcelReplayBackend079.SpenderPoint(point)
	if err != nil || value.ConfirmedState != "unknown" {
		if err == nil && value.ConfirmedState == "unspent_at_snapshot" && b.negativeV4 != nil && b.negativeV4.Point == point && b.negativeV4.Through == b.through {
			b.negativeUsed = true
		}
		return value, err
	}
	n := b.negativeV4
	if n == nil || n.Point != point || n.Through != b.through {
		return value, nil
	}
	if b.readRaw != nil {
		// An explicitly requested independent audit can replay the complete
		// interval. It does not accept the MAC as a substitute for those bytes.
		audit := *b.parcelReplayBackend079
		audit.negative = n
		value, err = audit.SpenderPoint(point)
		if err == nil && value.ConfirmedState == "unspent_at_snapshot" {
			b.negativeUsed = true
		}
		return value, err
	}
	if err = verifyParcelScanAttestation080(b.ctx, b.root, n, b.ownedScan, b.hashAt); err != nil {
		return spenderLookupView{}, err
	}
	hash, err := b.hashAt(b.through)
	if err != nil {
		return spenderLookupView{}, err
	}
	b.negativeUsed = true
	return spenderLookupView{ConfirmedState: "unspent_at_snapshot", VerificationState: "header_anchored", Snapshot: &chainSnapshot{Height: b.through, Hash: hash, Source: "local_scan_attestation"}, Note: "Locally evaluated no-spend interval; independent replay requires retained Raw blocks."}, b.ctx.Err()
}

func parcelReplayOwnedBlocks080(ctx context.Context, refs []parcelReplayBlock079, raw map[string][]byte, hashAt func(int64) (string, error)) (map[int64]blockView, error) {
	if ctx == nil || hashAt == nil || len(refs) == 0 || len(refs) > parcelReplayMaxBlocks079 || len(raw) != len(refs) {
		return nil, fmt.Errorf("invalid v4 raw evidence extent")
	}
	blocks := map[int64]blockView{}
	last, total := int64(-1), 0
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if ref.Height <= last || !validHash(ref.Hash) || ref.Hash != strings.ToLower(ref.Hash) || !validHash(ref.SHA256) {
			return nil, fmt.Errorf("invalid v4 ordered block reference")
		}
		last = ref.Height
		body := raw[ref.SHA256]
		if len(body) < 81 || len(body) > parcelReplayMaxBytes079-total || recipeStoreHash(body) != ref.SHA256 {
			return nil, fmt.Errorf("v4 raw block missing, altered or oversized")
		}
		total += len(body)
		selected, err := hashAt(ref.Height)
		if err != nil || !strings.EqualFold(selected, ref.Hash) {
			return nil, fmt.Errorf("v4 raw block is not on selected chain")
		}
		block, err := parseBlockDetailed(ref.Height, ref.Hash, body[:80], body, "ordinary parent v4 replay", false)
		if err != nil || !integrityVerified(block) {
			return nil, fmt.Errorf("invalid v4 raw block: %v", err)
		}
		// Preserve the historical checked-evidence ordering boundary: header
		// integrity alone cannot make a later same-block transaction a prevout.
		positions := make(map[string]int, len(block.Transactions))
		for i, tx := range block.Transactions {
			positions[tx.TxID] = i
		}
		for i, tx := range block.Transactions {
			for _, input := range tx.Inputs {
				if earlier, ok := positions[input.PrevTxID]; !input.Coinbase && ok && earlier >= i {
					return nil, fmt.Errorf("v4 receipt has a nonpreceding same-block prevout")
				}
			}
		}
		blocks[ref.Height] = block
	}
	return blocks, ctx.Err()
}

func parcelReplayWriteRaw080(ctx context.Context, root string, raw map[string][]byte) error {
	keys := make([]string, 0, len(raw))
	for hash := range raw {
		keys = append(keys, hash)
	}
	sort.Strings(keys)
	for _, hash := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := parcelReplayBlockPath080(root, hash)
		if err := updateapply.CheckPath(path); err != nil {
			return err
		}
		old, err := os.ReadFile(path)
		if err == nil {
			if recipeStoreHash(old) != hash {
				return fmt.Errorf("existing v4 raw block differs from its digest")
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err = atomicWriteBytes(path, raw[hash]); err != nil {
			return err
		}
	}
	return ctx.Err()
}
