package main

import (
	"context"
	"errors"
	"fmt"
)

// Current browsing is nonpublishing checked knowledge. Its source may use the
// existing Core, peer, retained and locator capabilities; it is not a complete
// retained-raw prefix or a v4 receipt. Frozen v3 replay keeps its own policy.
func (a *app) evaluateOrdParent(ctx context.Context, child ordRecord, _ transactionView, _ int, parentID string) ordRelationship {
	canonical := func(height int64) (string, error) { return a.ordCanonicalHash(ctx, height) }
	backend := ordSelectedBackend{satlineBackend: ordContextBackend{contextSatlineBackend{appSatlineBackend{a}, ctx}}, canonical: canonical}
	fresh, block, err := a.authenticatedOrdRecord(ctx, child)
	if err != nil {
		return ordRelationship{ParentID: parentID, ChildID: child.ID, State: "pending", Reason: "Authenticated child reveal block unavailable.", ChildHeight: child.Height, ChildBlockHash: child.BlockHash, Reference: ordParentReference}
	}
	return a.evaluateOrdParent080Using(ctx, fresh, block, parentID, backend, canonical, func(ctx context.Context, id string) (ordRecord, blockView, error) {
		parent, err := a.resolveInscription(ctx, id, "")
		if err != nil {
			return ordRecord{}, blockView{}, err
		}
		return a.authenticatedOrdRecord(ctx, parent)
	})
}

// This seam accepts ordinary Bitcoin acquisition, not an injected policy result.
// Both endpoints are re-owned and their exact IDs are re-derived from inventory.
func (a *app) evaluateOrdParent080Using(ctx context.Context, child ordRecord, block blockView, parentID string, backend satlineBackend, canonical func(int64) (string, error), resolve func(context.Context, string) (ordRecord, blockView, error)) ordRelationship {
	result := ordRelationship{ParentID: parentID, ChildID: child.ID, State: "pending", ChildHeight: child.Height, ChildBlockHash: child.BlockHash, Reference: ordParentReference}
	if ctx == nil || backend == nil || canonical == nil || resolve == nil {
		result.Reason = "Checked on-demand relationship source unavailable."
		return result
	}
	if err := ctx.Err(); err != nil {
		result.Reason = err.Error()
		return result
	}
	owned, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		result.Reason = err.Error()
		return result
	}
	if child.Height != owned.block.Height || child.BlockHash != owned.block.Hash {
		result.Reason = "Authenticated child reveal coordinates changed."
		return result
	}
	if err = ordRequireSelected(canonical, child.Height, child.BlockHash); err != nil {
		result.Reason = err.Error()
		return result
	}
	owned.block.Verification.HeaderChainMatch = true
	child, err = a.authenticatedOrdFromBlockContext(ctx, child.ID, owned.block)
	if err != nil || child.TxIndex == nil {
		result.Reason = "Authenticated child reveal block unavailable."
		return result
	}
	query := func(parentHeight *int64) (nativeOrdSameTransactionBitcoinDecision, error) {
		p, request, err := nativeOrdSameTransactionBitcoinSpecializeAdmission(child, parentID, child.Height, child.BlockHash, *child.TxIndex, parentHeight)
		if err != nil {
			return nativeOrdSameTransactionBitcoinDecision{}, err
		}
		return nativeOrdSameTransactionBitcoinRunDecision(ctx, p, request, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalkProjected(ctx, owned.block, recipeBitcoinEventsProjection(*p.ordered), yield)
		})
	}
	finish := func(state, reason string, anchors ...inscriptionParentReplayReference) ordRelationship {
		result.State, result.Reason = state, reason
		for _, anchor := range anchors {
			if err := ordRequireSelected(canonical, anchor.Height, anchor.BlockHash); err != nil {
				result.State, result.Reason = "pending", err.Error()
				return result
			}
		}
		if err := ctx.Err(); err != nil {
			result.State, result.Reason = "pending", err.Error()
		}
		return result
	}
	childRef := inscriptionParentReplayReference{ID: child.ID, Ref: inscriptionCoordinate(uint32(*child.TxIndex), uint32(child.Index), child.Height), BlockHash: child.BlockHash, Height: child.Height, TxIndex: *child.TxIndex, Index: uint32(child.Index)}
	parentTx, _, _ := inscriptionParts(parentID)
	if parentTx == child.TxID {
		// Same-transaction policy includes absent/self/later parent decisions;
		// requiring a separate parent endpoint here would change those outcomes.
		decision, err := query(nil)
		if err != nil {
			return finish("pending", err.Error(), childRef)
		}
		return finish(decision.Relationship.State, decision.Relationship.Reason, childRef)
	}
	parent, parentBlock, err := resolve(ctx, parentID)
	if err != nil {
		result.Reason = "Parent reveal evidence unavailable: " + err.Error()
		return result
	}
	if parent.ID != parentID || parent.Height != parentBlock.Height || parent.BlockHash != parentBlock.Hash {
		result.Reason = "Parent reveal evidence unavailable: requested parent identity or coordinates changed"
		return result
	}
	parentSource, err := recipeOrderedSourceFromBlock(ctx, parentBlock)
	if err != nil {
		result.Reason = "Parent reveal evidence unavailable: " + err.Error()
		return result
	}
	if err = ordRequireSelected(canonical, parentSource.block.Height, parentSource.block.Hash); err != nil {
		result.Reason = "Parent reveal evidence unavailable: " + err.Error()
		return result
	}
	parentSource.block.Verification.HeaderChainMatch = true
	parent, err = a.authenticatedOrdFromBlockContext(ctx, parent.ID, parentSource.block)
	if err != nil || parent.TxIndex == nil || parent.ID != parentID {
		result.Reason = "Parent reveal evidence unavailable: inscription absent from authenticated witness"
		return result
	}
	parentRef := inscriptionParentReplayReference{ID: parent.ID, Ref: inscriptionCoordinate(uint32(*parent.TxIndex), uint32(parent.Index), parent.Height), BlockHash: parent.BlockHash, Height: parent.Height, TxIndex: *parent.TxIndex, Index: uint32(parent.Index)}
	decision, err := query(&parent.Height)
	if err != nil {
		return finish("pending", err.Error(), parentRef, childRef)
	}
	if decision.AdmissionState != "" {
		return finish(decision.AdmissionState, decision.AdmissionReason, parentRef, childRef)
	}
	if decision.DeclarationError != "" {
		return finish("pending", decision.DeclarationError, parentRef, childRef)
	}
	derived, err := runOrdParentPipeline080(ctx, backend, canonical, parentSource.block, owned.block, parentRef, childRef, "checked-demand")
	if err != nil {
		var initial *ordParentPipelineInitialError080
		if errors.As(err, &initial) {
			result.Reason = "Parent initial satpoint unavailable: " + err.Error()
		} else {
			result.Reason = err.Error()
		}
		return result
	}
	return finish(derived.State, derived.Reason, parentRef, childRef)
}

// Acquisition-stage context is compatibility glue. The error text remains the
// ordinary graph/provider output, with cancellation identity preserved.
type ordParentPipelineInitialError080 struct{ err error }

func (e *ordParentPipelineInitialError080) Error() string { return e.err.Error() }
func (e *ordParentPipelineInitialError080) Unwrap() error { return e.err }

func currentOrdDeclaredParent080(ctx context.Context, block blockView, child ordRecord, parentID string) (bool, error) {
	if child.TxIndex == nil {
		return false, fmt.Errorf("authenticated child position unavailable")
	}
	owned, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return false, err
	}
	p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, parentID, owned.block.Height, owned.block.Hash, *child.TxIndex)
	if err != nil {
		return false, err
	}
	decision, err := nativeOrdSameTransactionBitcoinRunDecision(ctx, p, request, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, owned.block, recipeBitcoinEventsProjection(*p.ordered), yield)
	})
	return decision.Declared, err
}
