package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Deliberately exposes a captured anchor that no policy read requested. The
// producer must fence it, without making incidental provider capture semantic.
type ordPipelineExtraCaptureBackend080 struct {
	*parcelReplayBackend079
	extra recipeTablePointEvidence
}

func (b *ordPipelineExtraCaptureBackend080) OrdParentPipelineAnchors080() []recipeTablePointEvidence {
	return []recipeTablePointEvidence{b.extra}
}

func TestNativeOrdParentPipeline080OwnedMainnetAndBinding(t *testing.T) {
	ctx := context.Background()
	_, blocks, _, _, parent, child, hashAt := parcelReplayV4MainnetFixture(t)
	backend := &parcelReplayBackend079{blocks: blocks, through: child.Height, ctx: ctx, hashAt: hashAt}
	parentBlock, childBlock := blocks[parent.Height], blocks[child.Height]
	// This is a frozen policy oracle over the authentic evidence. The fixture
	// establishes a bounded positive path, not complete mainnet-prefix coverage.
	oracle := newSatlineResolver(backend)
	oracle.ctx = ctx
	oracle.cacheBlock(parentBlock)
	inventory, err := extractInscriptionOccurrences(parentBlock)
	if err != nil {
		t.Fatal(err)
	}
	var env ordEnvelope
	found := false
	for _, occurrence := range inventory.Occurrences {
		if occurrence.ID == parent.ID {
			env, found = occurrence.Envelope, true
		}
	}
	if !found {
		t.Fatal("authentic parent missing")
	}
	tx := parentBlock.Transactions[parent.TxIndex]
	placement, err := deriveOrdProvenancePlacement(ctx, tx, env, func(vin int) (uint64, error) {
		input := tx.Inputs[vin]
		return oracle.prevoutValue(input.PrevTxID, input.PrevVout, parent.Height)
	})
	if err != nil || placement.State != "verified_reveal_output" {
		t.Fatal("bounded parent placement", placement, err)
	}
	start := satlinePoint{TxID: tx.TxID, Vout: uint32(placement.OutputIndex), Offset: placement.Offset, Height: parent.Height, BlockHash: parent.BlockHash, TxIndex: parent.TxIndex}
	state, reason, vin, point := ordParentAtReveal(oracle, start, childBlock.Transactions[child.TxIndex], child.Height, child.TxIndex, hashAt)
	if state != "verified" {
		t.Fatal("bounded frozen relation", state, reason)
	}
	mutate := func(block blockView, at int) blockView {
		block.Transactions = append([]transactionView(nil), block.Transactions...)
		block.Transactions[at].Inputs, block.Transactions[at].Outputs = nil, nil
		block.Transactions[at].TxID = strings.Repeat("f", 64)
		// The existing private raw-receipt admission still requires its integrity
		// flags. Selected-chain membership is independently established below.
		block.Verification.HeaderChainMatch = false
		return block
	}
	got, err := runOrdParentPipeline080(ctx, backend, hashAt, mutate(parentBlock, parent.TxIndex), mutate(childBlock, child.TxIndex), parent, child, "retained-raw")
	if err != nil || got.State != state || got.Reason != reason || got.Vin != vin || got.Point != point {
		t.Fatal("ordinary owned pipeline differs from frozen replay", got.State, got.Reason, got.Vin, got.Point, err, state, reason, vin, point)
	}
	b := got.Binding
	if b.Mode != "cross_transaction" || !b.Declaration.Declared || b.Declaration.DeclarationError != "" || b.Placement != placement || b.Origin.Point != start || b.ControllerRequest.Start != start || b.Parent.Reference != parent || b.Child.Reference != child || b.Parent.TxID != tx.TxID || b.Child.InputIndex != 1 || !b.Child.HasPointer || b.Child.Pointer != 546 || b.Outcome != (ordParentPipelineOutcome080{state, reason, vin, point}) {
		t.Fatal("pipeline did not bind exact ordinary intermediate evidence", b)
	}
	if err := nativeOrdParentPipelineCheckBinding(b); err != nil {
		t.Fatal("valid pipeline binding", err)
	}
	// R10 predates explicit sparse diagnostic row ordinals. Its inventory and
	// policy identities cannot be transplanted into this current v4 transcript.
	const r10Policy = "12a6f9b278ba5d445d674629d7b90e14c3c681f569ae4381e9b46461ce5bf0a2"
	const r10InventoryBundle = "c0d565597cdcb627f76c55ac05ae977d4361ad2132903ee7be0fd46651a6cbdf"
	useR10Inventory := func(binding *ordParentPipelineBinding080) {
		binding.Inventory.Bundle = r10InventoryBundle
		binding.Inventory.JSONSHA256 = "de17bf2429675ac905ec1cb2aed3f63353351ae94a247ef47c6490158f3ed263"
		binding.Inventory.ProgramSemanticHash = "f7038f77218ed6b7986d2a69ae0f5973185f697ec775a2fa84af638f1bbf93d7"
	}
	if b.PolicyFingerprint == r10Policy || b.Inventory.Bundle == r10InventoryBundle {
		t.Fatal("current pipeline retained the superseded R10 policy identity")
	}
	for _, test := range []struct {
		name   string
		change func(*ordParentPipelineBinding080)
	}{
		{"policy", func(b *ordParentPipelineBinding080) { b.PolicyFingerprint = strings.Repeat("a", 64) }},
		{"inventory", func(b *ordParentPipelineBinding080) { b.Inventory.Bundle = strings.Repeat("a", 64) }},
		{"r10_inventory_with_current_policy", useR10Inventory},
		{"r10_policy_and_inventory", func(b *ordParentPipelineBinding080) { useR10Inventory(b); b.PolicyFingerprint = r10Policy }},
		{"provider", func(b *ordParentPipelineBinding080) { b.Provider = "unreviewed" }},
		{"endpoint_id", func(b *ordParentPipelineBinding080) { b.Parent.Reference.ID = " " + b.Parent.Reference.ID }},
		{"endpoint_txid", func(b *ordParentPipelineBinding080) { b.Child.TxID = strings.Repeat("a", 64) }},
		{"declaration_request", func(b *ordParentPipelineBinding080) { b.DeclarationRequest.ParentID = b.Child.Reference.ID }},
		{"declaration_error", func(b *ordParentPipelineBinding080) { b.Declaration.DeclarationError = "child does not declare parent" }},
		{"placement_coordinates", func(b *ordParentPipelineBinding080) { b.PlacementRequest.TxIndex++ }},
		{"placement_edge", func(b *ordParentPipelineBinding080) { b.Placement.Position++ }},
		{"origin_edge", func(b *ordParentPipelineBinding080) { b.Origin.Point.Offset++ }},
		{"controller_coordinates", func(b *ordParentPipelineBinding080) { b.ControllerRequest.ChildTxIndex++ }},
		{"missing_endpoint_anchors", func(b *ordParentPipelineBinding080) { b.Anchors = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, _ := json.Marshal(b)
			var changed ordParentPipelineBinding080
			if err := json.Unmarshal(raw, &changed); err != nil {
				t.Fatal(err)
			}
			test.change(&changed)
			if err := nativeOrdParentPipelineCheckBinding(changed); err == nil {
				t.Fatal("inconsistent pipeline binding accepted")
			}
		})
	}
	for _, test := range []struct {
		name   string
		change func(*inscriptionParentReplayReference)
	}{
		{"whitespace", func(r *inscriptionParentReplayReference) { r.ID = " " + r.ID }},
		{"uppercase", func(r *inscriptionParentReplayReference) { r.ID = strings.ToUpper(r.ID) }},
		{"leading_zero", func(r *inscriptionParentReplayReference) { r.ID += "0" }},
		{"coordinate", func(r *inscriptionParentReplayReference) { r.TxIndex++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := parent
			test.change(&changed)
			calls := 0
			result, err := runOrdParentPipeline080(ctx, backend, func(int64) (string, error) { calls++; return "", nil }, parentBlock, childBlock, changed, child, "retained-raw")
			if err == nil || calls != 0 || !reflect.DeepEqual(result, ordParentPipelineResult080{Vin: -1}) {
				t.Fatal("canonical endpoint admission widened", result, err, calls)
			}
		})
	}
	// Cancellation after all stages but while checking an incidental capture
	// must preserve errors.Is and return no result or partial binding.
	lateCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	extra := recipeTablePointEvidence{Height: 1, BlockHash: strings.Repeat("a", 64)}
	lateHash := func(height int64) (string, error) {
		if height == extra.Height {
			cancel()
			return "", lateCtx.Err()
		}
		return hashAt(height)
	}
	lateBackend := &ordPipelineExtraCaptureBackend080{parcelReplayBackend079: &parcelReplayBackend079{blocks: blocks, through: child.Height, ctx: lateCtx, hashAt: lateHash}, extra: extra}
	late, err := runOrdParentPipeline080(lateCtx, lateBackend, lateHash, parentBlock, childBlock, parent, child, "retained-raw")
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(late, ordParentPipelineResult080{Vin: -1}) {
		t.Fatal("late captured-anchor cancellation exposed a result", late, err)
	}
	pre, err := runOrdParentPipeline080(lateCtx, backend, hashAt, parentBlock, childBlock, parent, child, "retained-raw")
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(pre, ordParentPipelineResult080{Vin: -1}) {
		t.Fatal("entry cancellation", pre, err)
	}
	t.Logf("bounded ordinary parent pipeline: exact frozen outcome, placement and start; %d used anchors; policy=%s", len(b.Anchors), b.PolicyFingerprint)
}

func TestNativeOrdParentPipeline080OrdinaryDeclarationAdmission(t *testing.T) {
	base := strings.Repeat("2", 64)
	child := ordRecord{ID: base + "i0", TxID: base, Index: 0, Height: 792435}
	for _, declared := range []bool{true, false} {
		name := "absent"
		parentIndex := uint32(1)
		if declared {
			name, parentIndex = "declared", 0
		}
		t.Run(name, func(t *testing.T) {
			block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript([]byte{3}, recipeSameTransactionParent(parentIndex))))
			p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, base+"i0", block.Height, block.Hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			source := func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			}
			decision, err := nativeOrdSameTransactionBitcoinRunDecision(context.Background(), p, request, source)
			wantError := "child does not declare parent"
			if declared {
				wantError = ""
			}
			if err != nil || decision.Declared != declared || decision.DeclarationError != wantError {
				t.Fatal("ordinary declaration admission", decision, err)
			}
			old, err := nativeOrdSameTransactionBitcoinRun(context.Background(), p, request, source)
			wantState, wantReason := ordSameTransactionRelation079(child, block.Transactions[1], base+"i0")
			if err != nil || old != decision.Relationship || old.State != wantState || old.Reason != wantReason || old.Reference != ordParentReference {
				t.Fatal("three-field compatibility wrapper changed", old, err, wantState, wantReason)
			}
		})
	}
}
