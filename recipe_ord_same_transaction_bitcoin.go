package main

// Inactive native adapter for the public ordinary relationship graph. External
// identifier representation is explicit compatibility glue. All relationship
// decisions, including absent/undeclared requests, remain graph instructions.
// Live producers and detached receipt readers must migrate together separately.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

const nativeOrdSameTransactionBitcoinActive = false
const nativeOrdSameTransactionBitcoinTemplateSHA256 = "6311ec175fc85314ec8ac078cc1a22c3731e667eed8f0456daab3482a2a071ec"
const nativeOrdSameTransactionBitcoinRequestProfile = "gateway-ord-same-transaction-literal-request-v1"

//go:embed recipes/protocols/ord-same-transaction-from-bitcoin.json
var nativeOrdSameTransactionBitcoinJSON []byte

var nativeOrdSameTransactionBitcoinOnce sync.Once
var nativeOrdSameTransactionBitcoinTemplateError error

type nativeOrdSameTransactionBitcoinRequest struct {
	Profile, TemplateJSONSHA256, IdentityCodec, SourceProfile, VerifierProfile string
	ParentID, ChildID, ChildTxID, BlockHash                                    string
	ChildIndex, TxIndex                                                        int
	ChildHeight, Height                                                        int64
	ParentHeightPresent                                                        bool
	ParentHeight                                                               int64
	SpecializedSemanticHash, SpecializedJSONSHA256                             string
}

func (r nativeOrdSameTransactionBitcoinRequest) digest() string { return indexDigest(r) }

func nativeOrdSameTransactionBitcoinTemplate() error {
	nativeOrdSameTransactionBitcoinOnce.Do(func() {
		if recipeStoreHash(nativeOrdSameTransactionBitcoinJSON) != nativeOrdSameTransactionBitcoinTemplateSHA256 {
			nativeOrdSameTransactionBitcoinTemplateError = fmt.Errorf("public relationship template changed; explicit adapter review required")
			return
		}
		d, err := parseRecipe(nativeOrdSameTransactionBitcoinJSON)
		if err == nil && (d.Source != recipeBitcoinEventsSource || d.Storage != recipeTablesStorage || d.ExecutionProfile != recipeOrderedStreamingProfile || len(d.Dependencies) != 0 || len(d.Lookups) != 0 || len(d.Tables) != 5) {
			err = fmt.Errorf("public relationship source/state contract changed")
		}
		if err == nil {
			_, err = compileRecipe(d)
		}
		nativeOrdSameTransactionBitcoinTemplateError = err
	})
	return nativeOrdSameTransactionBitcoinTemplateError
}

// inscriptionParts is the existing TrimSpace/lowercase/uint32 codec. Preserve
// the original lowercase declaration spelling separately: trimming it or
// canonicalizing leading zeroes would change ordinary membership decisions.
// Signed record fields use presence bits, not a host eligibility decision.
func nativeOrdSameTransactionBitcoinLiteral(child ordRecord, parentID string, txIndex int) recipeOrderedValue {
	parentTx, parentIndex, parentErr := inscriptionParts(parentID)
	childTx, childIndex, childErr := inscriptionParts(child.ID)
	if parentErr != nil {
		parentTx, parentIndex = "", 0
	}
	if childErr != nil {
		childTx, childIndex = "", 0
	}
	index, height := uint64(0), uint64(0)
	if child.Index >= 0 {
		index = uint64(child.Index)
	}
	if child.Height >= 0 {
		height = uint64(child.Height)
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"enabled": rovBool(true), "tx_index": rovUint(uint64(txIndex)),
		"parent_id_valid": rovBool(parentErr == nil), "parent_txid": rovText(parentTx), "parent_index": rovUint(uint64(parentIndex)),
		"child_id_valid": rovBool(childErr == nil), "child_id_txid": rovText(childTx), "child_id_index": rovUint(uint64(childIndex)),
		"child_index_present": rovBool(child.Index >= 0), "child_record_index": rovUint(index),
		"height_present": rovBool(child.Height >= 0), "height": rovUint(height),
		"child_record_txid_fold": rovText(strings.ToLower(child.TxID)), "parent_declaration_fold": rovText(strings.ToLower(parentID)),
	}}
}

func nativeOrdSameTransactionBitcoinSpecialize(child ordRecord, parentID string, height int64, blockHash string, txIndex int) (*recipeProgram, nativeOrdSameTransactionBitcoinRequest, error) {
	return nativeOrdSameTransactionBitcoinSpecializeAdmission(child, parentID, height, blockHash, txIndex, nil)
}

// Optional parent height is authenticated transport metadata. The visible
// ordinary query chooses its admission status before any amount acquisition.
func nativeOrdSameTransactionBitcoinSpecializeAdmission(child ordRecord, parentID string, height int64, blockHash string, txIndex int, parentHeight *int64) (*recipeProgram, nativeOrdSameTransactionBitcoinRequest, error) {
	var request nativeOrdSameTransactionBitcoinRequest
	if height < 0 || txIndex < 0 || !validHash(blockHash) || parentHeight != nil && *parentHeight < 0 {
		return nil, request, fmt.Errorf("selected relationship coordinates unavailable")
	}
	if err := nativeOrdSameTransactionBitcoinTemplate(); err != nil {
		return nil, request, err
	}
	d, err := parseRecipe(nativeOrdSameTransactionBitcoinJSON)
	if err != nil {
		return nil, request, err
	}
	ordered, err := parseOrderedRecipeProgram(d.Ordered, false, d.ExecutionProfile)
	if err != nil {
		return nil, request, err
	}
	if len(ordered.Steps) != 1 || ordered.Steps[0].Op != "for_events" || len(ordered.Steps[0].Body) == 0 {
		return nil, request, fmt.Errorf("relationship request template unavailable")
	}
	selector := &ordered.Steps[0].Body[0]
	if selector.Op != "let" || selector.Name != "relationship_request" || selector.Expr.Literal == nil || selector.Expr.Literal.Kind != "object" || selector.Expr.Literal.Object["enabled"].Bool {
		return nil, request, fmt.Errorf("relationship request literal changed")
	}
	literal := nativeOrdSameTransactionBitcoinLiteral(child, parentID, txIndex)
	literal.Object["parent_height_present"], literal.Object["parent_height"] = rovBool(parentHeight != nil), rovUint(0)
	if parentHeight != nil {
		literal.Object["parent_height"] = rovUint(uint64(*parentHeight))
	}
	selector.Expr.Literal = &literal
	d.Ordered, err = recipeOrderedProgramJSON(ordered)
	if err != nil {
		return nil, request, err
	}
	leaf, uses := -1, 0
	for i, node := range d.Flow.Nodes {
		if node.ID == "relationship_request_literal" {
			if leaf >= 0 || node.Kind != "literal" {
				return nil, request, fmt.Errorf("relationship request graph leaf changed")
			}
			leaf = i
		}
	}
	for _, edge := range d.Flow.Edges {
		if edge.From == "relationship_request_literal" {
			uses++
		}
	}
	if leaf < 0 || uses != 1 {
		return nil, request, fmt.Errorf("relationship request literal must have one visible use")
	}
	d.Flow.Nodes[leaf].Literal, err = json.Marshal(literal)
	if err != nil {
		return nil, request, err
	}
	p, err := compileRecipe(d)
	if err != nil {
		return nil, request, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil {
		return nil, request, err
	}
	request = nativeOrdSameTransactionBitcoinRequest{
		Profile: nativeOrdSameTransactionBitcoinRequestProfile, TemplateJSONSHA256: nativeOrdSameTransactionBitcoinTemplateSHA256,
		IdentityCodec: nativeOrdSameTransactionIdentityCodec, SourceProfile: recipeBitcoinEventsProfile, VerifierProfile: recipeVerifiedBlockParserProfile,
		ParentID: parentID, ChildID: child.ID, ChildTxID: child.TxID, ChildIndex: child.Index, ChildHeight: child.Height,
		BlockHash: blockHash, Height: height, TxIndex: txIndex, SpecializedSemanticHash: p.semanticHash(), SpecializedJSONSHA256: recipeStoreHash(raw),
	}
	if parentHeight != nil {
		request.ParentHeightPresent, request.ParentHeight = true, *parentHeight
	}
	return p, request, nil
}

type nativeOrdSameTransactionBitcoinEmptyBackend struct{}

func (nativeOrdSameTransactionBitcoinEmptyBackend) ReadState(context.Context, recipeStateVersion, recipeStateKey) (recipeStateValue, error) {
	return recipeStateValue{}, nil
}
func (nativeOrdSameTransactionBitcoinEmptyBackend) ApplyState(context.Context, recipeStateVersion, string, recipeStateBatch) (recipeStateVersion, error) {
	return recipeStateVersion{}, fmt.Errorf("candidate relationship state cannot publish")
}

type nativeOrdSameTransactionBitcoinDecision struct {
	Relationship     nativeOrdSameTransactionResult
	Declared         bool
	DeclarationError string
	AdmissionState   string
	AdmissionReason  string
}

func nativeOrdSameTransactionBitcoinRunDecision(ctx context.Context, p *recipeProgram, request nativeOrdSameTransactionBitcoinRequest, source func(func(map[string]recipeOrderedValue) error) error) (nativeOrdSameTransactionBitcoinDecision, error) {
	empty := nativeOrdSameTransactionBitcoinDecision{}
	if ctx == nil || p == nil || p.ordered == nil || source == nil {
		return empty, fmt.Errorf("candidate relationship context, program and source required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	// Re-derive the permitted specialization from the pinned template. Merely
	// trusting caller-supplied semantic hashes would admit an arbitrary policy.
	child := ordRecord{ID: request.ChildID, TxID: request.ChildTxID, Index: request.ChildIndex, Height: request.ChildHeight}
	var parentHeight *int64
	if request.ParentHeightPresent {
		parentHeight = &request.ParentHeight
	}
	expected, binding, err := nativeOrdSameTransactionBitcoinSpecializeAdmission(child, request.ParentID, request.Height, request.BlockHash, request.TxIndex, parentHeight)
	if err != nil {
		return empty, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil || request != binding || recipeStoreHash(raw) != binding.SpecializedJSONSHA256 || p.semanticHash() != expected.semanticHash() || indexDigest(p.ordered) != indexDigest(expected.ordered) {
		return empty, fmt.Errorf("relationship specialization identity mismatch")
	}
	txn, err := recipeStateBegin(nativeOrdSameTransactionBitcoinEmptyBackend{}, recipeStateVersion{Checkpoint: "candidate-relationship-empty"}, request.digest(), recipeStateLimits{
		MaxTouched: recipeStateHardTouched, MaxOperations: recipeStateHardOperations, MaxValueBytes: recipeStateHardValueBytes, MaxBytes: recipeStateHardBytes,
	})
	if err != nil {
		return empty, err
	}
	defer txn.Abort()
	state := recipeOrderedJSONState{transaction: txn}
	if err = recipeOrderedExecuteStateStream(ctx, *p.ordered, state, source, nil); err != nil {
		return empty, err
	}
	row, err := state.ReadOrdered(ctx, recipeStateKey{"relationship_query", "result"})
	if err != nil {
		return empty, err
	}
	if row.Kind != "object" || len(row.Object) != 7 || row.Object["declared"].Kind != "bool" || row.Object["declaration_error"].Kind != "text" || row.Object["admission_state"].Kind != "text" || row.Object["admission_reason"].Kind != "text" || row.Object["state"].Kind != "text" || row.Object["reason"].Kind != "text" || row.Object["reference"].Kind != "text" || row.Object["reference"].Text != ordParentReference {
		return empty, fmt.Errorf("selected relationship proposal unavailable")
	}
	switch row.Object["state"].Text {
	case "pending", "verified", "rejected":
	default:
		return empty, fmt.Errorf("invalid relationship proposal status")
	}
	if err = ctx.Err(); err != nil {
		return empty, err
	}
	return nativeOrdSameTransactionBitcoinDecision{Relationship: nativeOrdSameTransactionResult{State: row.Object["state"].Text, Reason: row.Object["reason"].Text, Reference: row.Object["reference"].Text}, Declared: row.Object["declared"].Bool, DeclarationError: row.Object["declaration_error"].Text, AdmissionState: row.Object["admission_state"].Text, AdmissionReason: row.Object["admission_reason"].Text}, nil
}

func nativeOrdSameTransactionBitcoinRun(ctx context.Context, p *recipeProgram, request nativeOrdSameTransactionBitcoinRequest, source func(func(map[string]recipeOrderedValue) error) error) (nativeOrdSameTransactionResult, error) {
	decision, err := nativeOrdSameTransactionBitcoinRunDecision(ctx, p, request, source)
	return decision.Relationship, err
}

func nativeOrdSameTransactionBitcoinCandidate(ctx context.Context, block blockView, txIndex int, child ordRecord, parentID string) (nativeOrdSameTransactionResult, error) {
	empty := nativeOrdSameTransactionResult{}
	if ctx == nil {
		return empty, fmt.Errorf("candidate relationship context required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return empty, err
	}
	if txIndex < 0 || txIndex >= len(source.block.Transactions) {
		return empty, fmt.Errorf("selected relationship transaction unavailable")
	}
	p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, parentID, source.block.Height, source.block.Hash, txIndex)
	if err != nil {
		return empty, err
	}
	return nativeOrdSameTransactionBitcoinRun(ctx, p, request, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, source.block, yield)
	})
}
