package main

// Inactive integration boundary for the public ordinary satpoint controller.
// The caller must bind Start to authenticated ordinary placement/fee-origin
// output. This adapter alone does not authenticate an inscription or issue a
// relationship receipt. Selected Bitcoin transport supplies facts, not policy.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

//go:embed recipes/protocols/ord-parent-satpoint-replay-from-bitcoin.json
var nativeOrdParentControllerJSON []byte

const nativeOrdParentControllerTemplateSHA256 = "f3cd93c13b242fe4555fcdf63250c71c343cf16681289d95e207e1d1d77fb07a"
const nativeOrdParentControllerSelectionProfile = "gateway-ordinary-parent-satpoint-specialization-v1"
const nativeOrdParentControllerActive = false

type nativeOrdParentControllerRequest struct {
	Profile, TemplateJSONSHA256, Provider, BlockHash, ChildTxID string
	Height                                                      int64
	ChildTxIndex                                                int
	Start                                                       satlinePoint
	SpecializedSemanticHash, SpecializedJSONSHA256              string
}

type nativeOrdParentControllerResult struct {
	State, Reason string
	Vin           int
	Point         satlinePoint
	Request       nativeOrdParentControllerRequest
}

func nativeOrdParentControllerSpecialize(start satlinePoint, height int64, hash string, childIndex int, childID, provider string) (*recipeProgram, nativeOrdParentControllerRequest, error) {
	var request nativeOrdParentControllerRequest
	if start.Height < 0 || start.TxIndex < 0 || height < 0 || childIndex < 0 || !validHash(start.BlockHash) || !validHash(start.TxID) || !validHash(hash) || !validHash(childID) || start.BlockHash != strings.ToLower(start.BlockHash) || start.TxID != strings.ToLower(start.TxID) || hash != strings.ToLower(hash) || childID != strings.ToLower(childID) {
		return nil, request, fmt.Errorf("parent controller canonical source coordinates required")
	}
	if recipeStoreHash(nativeOrdParentControllerJSON) != nativeOrdParentControllerTemplateSHA256 {
		return nil, request, fmt.Errorf("parent controller public template changed; reviewed binding required")
	}
	d, err := parseRecipe(nativeOrdParentControllerJSON)
	if err != nil {
		return nil, request, err
	}
	var binding recipeSourceLookup
	for _, candidate := range recipeChainEvidenceLookupBindings() {
		if candidate.Provider == provider {
			binding = candidate
		}
	}
	if binding.Source == "" || len(d.Lookups) != 1 || d.Lookups[0].Name != binding.Name || d.Source != recipeBitcoinEventsSource || d.ExecutionProfile != recipeOrderedStreamingProfile || d.Flow == nil {
		return nil, request, fmt.Errorf("parent controller Bitcoin source binding changed")
	}
	value := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"enabled": rovBool(true), "child_tx_index": rovUint(uint64(childIndex)), "point_height": rovUint(uint64(start.Height)), "point_block": rovText(start.BlockHash), "point_txid": rovText(start.TxID), "point_tx_index": rovUint(uint64(start.TxIndex)), "point_vout": rovUint(uint64(start.Vout)), "point_offset": rovUint(start.Offset),
	}}
	literal, err := json.Marshal(value)
	if err != nil {
		return nil, request, err
	}
	leaf, lookups, uses := 0, 0, 0
	for i := range d.Flow.Nodes {
		n := &d.Flow.Nodes[i]
		if n.ID == "parent_request_literal" {
			var original recipeOrderedValue
			if n.Kind != "literal" || json.Unmarshal(n.Literal, &original) != nil || original.Kind != "object" || len(original.Object) != 8 || original.Object["enabled"].Kind != "bool" || original.Object["enabled"].Bool {
				return nil, request, fmt.Errorf("parent controller visible request literal changed")
			}
			n.Literal = literal
			leaf++
		}
		if n.Kind == "lookup" && n.Lookup != nil && n.Lookup.Name == binding.Name {
			copy := binding
			n.Lookup = &copy
			lookups++
		}
	}
	for _, edge := range d.Flow.Edges {
		if edge.From == "parent_request_literal" {
			uses++
		}
	}
	if leaf != 1 || uses != 1 || lookups != 1 {
		return nil, request, fmt.Errorf("parent controller request and source require one visible binding each")
	}
	derived, err := recipeFlowProgramDerive(d.ID, d.Name, d.Origin, d.Flow)
	if err != nil {
		return nil, request, err
	}
	derived.Flow = d.Flow
	p, err := compileRecipe(derived)
	if err != nil {
		return nil, request, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil || len(raw) > 256<<10 {
		return nil, request, fmt.Errorf("parent controller specialization exceeds document contract: %v", err)
	}
	request = nativeOrdParentControllerRequest{Profile: nativeOrdParentControllerSelectionProfile, TemplateJSONSHA256: nativeOrdParentControllerTemplateSHA256, Provider: provider, BlockHash: hash, Height: height, ChildTxIndex: childIndex, ChildTxID: childID, Start: start, SpecializedSemanticHash: p.semanticHash(), SpecializedJSONSHA256: recipeStoreHash(raw)}
	return p, request, nil
}

type nativeOrdParentControllerState struct {
	recipeOrderedJSONState
	read func(context.Context, string) (recipeOrderedValue, error)
}

func (s *nativeOrdParentControllerState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if key.Table != "chain_evidence" {
		return s.recipeOrderedJSONState.ReadOrdered(ctx, key)
	}
	if _, err := s.transaction.Get(ctx, key); err != nil {
		return recipeOrderedValue{}, err
	}
	return s.read(ctx, key.Key)
}

func nativeOrdParentControllerRun(ctx context.Context, p *recipeProgram, request nativeOrdParentControllerRequest, source func(func(map[string]recipeOrderedValue) error) error, read func(context.Context, string) (recipeOrderedValue, error)) (nativeOrdParentControllerResult, error) {
	empty := nativeOrdParentControllerResult{Vin: -1}
	if ctx == nil || p == nil || p.ordered == nil || source == nil || read == nil {
		return empty, fmt.Errorf("parent controller program, source and evidence reader required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	expected, expectedRequest, err := nativeOrdParentControllerSpecialize(request.Start, request.Height, request.BlockHash, request.ChildTxIndex, request.ChildTxID, request.Provider)
	if err != nil {
		return empty, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil || request != expectedRequest || request.SpecializedJSONSHA256 != recipeStoreHash(raw) || request.SpecializedSemanticHash != p.semanticHash() || indexDigest(p.ordered) != indexDigest(expected.ordered) {
		return empty, fmt.Errorf("parent controller specialization differs from reviewed ordinary policy")
	}
	txn, err := recipeStateBegin(nativeOrdPlacementBitcoinEmptyBackend{}, recipeStateVersion{Checkpoint: "candidate-parent-controller-empty"}, indexDigest(request), recipeStateLimits{MaxTouched: recipeStateHardTouched, MaxOperations: recipeStateHardOperations, MaxValueBytes: recipeStateHardValueBytes, MaxBytes: recipeStateHardBytes})
	if err != nil {
		return empty, err
	}
	defer txn.Abort()
	state := &nativeOrdParentControllerState{recipeOrderedJSONState: recipeOrderedJSONState{transaction: txn}, read: read}
	err = recipeOrderedExecuteStateStream(ctx, *p.ordered, state, source, nil)
	if err != nil {
		return empty, err
	}
	row, err := state.ReadOrdered(ctx, recipeStateKey{"relationships", request.BlockHash + ":requested"})
	if err != nil || row.Kind != "object" || len(row.Object) != 11 {
		return empty, fmt.Errorf("parent controller result unavailable: %v", err)
	}
	for _, key := range []string{"state", "reason", "point_block", "point_txid", "reference"} {
		if row.Object[key].Kind != "text" {
			return empty, fmt.Errorf("parent controller text shape changed")
		}
	}
	for _, key := range []string{"vin", "point_height", "point_tx_index", "point_vout", "point_offset"} {
		if row.Object[key].Kind != "uint" {
			return empty, fmt.Errorf("parent controller integer shape changed")
		}
	}
	v := row.Object
	if v["vin_present"].Kind != "bool" || v["reference"].Text != ordParentReference || v["point_height"].Uint > math.MaxInt64 || v["point_tx_index"].Uint > math.MaxInt32 || v["point_vout"].Uint > math.MaxUint32 || v["vin"].Uint > math.MaxInt32 || !validHash(v["point_block"].Text) || !validHash(v["point_txid"].Text) || v["state"].Text != "verified" && v["state"].Text != "rejected" && v["state"].Text != "pending" {
		return empty, fmt.Errorf("parent controller result codec changed")
	}
	result := nativeOrdParentControllerResult{State: v["state"].Text, Reason: v["reason"].Text, Vin: -1, Point: satlinePoint{Height: int64(v["point_height"].Uint), BlockHash: v["point_block"].Text, TxID: v["point_txid"].Text, TxIndex: int(v["point_tx_index"].Uint), Vout: uint32(v["point_vout"].Uint), Offset: v["point_offset"].Uint}, Request: request}
	if v["vin_present"].Bool {
		result.Vin = int(v["vin"].Uint)
	}
	return result, ctx.Err()
}

func nativeOrdParentControllerBitcoinCandidate(ctx context.Context, childBlock blockView, childIndex int, start satlinePoint, provider string, resolver *satlineResolver, hashAt func(int64) (string, error)) (nativeOrdParentControllerResult, error) {
	empty := nativeOrdParentControllerResult{Vin: -1}
	if ctx == nil {
		return empty, fmt.Errorf("parent controller context required")
	}
	source, err := recipeOrderedSourceFromBlock(ctx, childBlock)
	if err != nil {
		return empty, err
	}
	if childIndex < 0 || childIndex >= len(source.block.Transactions) {
		return empty, fmt.Errorf("parent controller child transaction unavailable")
	}
	p, request, err := nativeOrdParentControllerSpecialize(start, source.block.Height, source.block.Hash, childIndex, source.block.Transactions[childIndex].TxID, provider)
	if err != nil {
		return empty, err
	}
	transport, err := newRecipeChainEvidenceTransport(ctx, resolver, hashAt, source.block.Height, source.block.Hash)
	if err != nil {
		return empty, err
	}
	projection := recipeBitcoinEventsProjection(*p.ordered)
	return nativeOrdParentControllerRun(ctx, p, request, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, source.block, projection, yield)
	}, transport.Read)
}
