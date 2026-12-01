package main

// Inactive adapter for ordinary initial fee-origin policy. Its request carries
// an upstream ordinary placement result, not a host-computed fee/subsidy. Live
// and detached receipts must bind both producers before this can be activated.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

const nativeOrdFeeOriginBitcoinActive = false
const nativeOrdFeeOriginBitcoinTemplateSHA256 = "eba8fde21b7ac079b183410587a68c6ffbee89cb644578d44235f2ac270e42fd"
const nativeOrdFeeOriginBitcoinRequestProfile = "gateway-ord-initial-fee-origin-request-v1"

//go:embed recipes/protocols/ord-initial-fee-origin-from-bitcoin.json
var nativeOrdFeeOriginBitcoinJSON []byte

var nativeOrdFeeOriginBitcoinOnce sync.Once
var nativeOrdFeeOriginBitcoinTemplateError error

type nativeOrdFeeOriginBitcoinRequest struct {
	Profile, TemplateJSONSHA256, SourceProfile, VerifierProfile string
	BlockHash, TxID                                             string
	Height                                                      int64
	TxCount, TxIndex                                            int
	Placement                                                   inscriptionInitialPlacement
	SpecializedSemanticHash, SpecializedJSONSHA256              string
}

func (r nativeOrdFeeOriginBitcoinRequest) digest() string {
	raw, _ := json.Marshal(r)
	return recipeStoreHash(raw)
}

func nativeOrdFeeOriginBitcoinTemplate() error {
	nativeOrdFeeOriginBitcoinOnce.Do(func() {
		if recipeStoreHash(nativeOrdFeeOriginBitcoinJSON) != nativeOrdFeeOriginBitcoinTemplateSHA256 {
			nativeOrdFeeOriginBitcoinTemplateError = fmt.Errorf("public fee-origin template changed; explicit review required")
			return
		}
		d, err := parseRecipe(nativeOrdFeeOriginBitcoinJSON)
		if err == nil {
			_, err = compileRecipe(d)
		}
		nativeOrdFeeOriginBitcoinTemplateError = err
	})
	return nativeOrdFeeOriginBitcoinTemplateError
}

func nativeOrdFeeOriginBitcoinSpecialize(height int64, blockHash string, txCount, txIndex int, txid string, placement inscriptionInitialPlacement) (*recipeProgram, nativeOrdFeeOriginBitcoinRequest, error) {
	var request nativeOrdFeeOriginBitcoinRequest
	if height < 0 || txIndex < 0 || txCount < 0 || !validHash(blockHash) || !validHash(txid) {
		return nil, request, fmt.Errorf("initial fee-origin Bitcoin coordinates unavailable")
	}
	if err := nativeOrdFeeOriginBitcoinTemplate(); err != nil {
		return nil, request, err
	}
	d, err := parseRecipe(nativeOrdFeeOriginBitcoinJSON)
	if err != nil {
		return nil, request, err
	}
	program, err := parseOrderedRecipeProgram(d.Ordered, false, d.ExecutionProfile)
	if err != nil {
		return nil, request, err
	}
	literal := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"enabled": rovBool(true), "height": rovUint(uint64(height)), "block": rovText(blockHash), "tx_count": rovUint(uint64(txCount)), "tx_index": rovUint(uint64(txIndex)), "txid": rovText(txid),
		"placement_state": rovText(placement.State), "placement_note": rovText(placement.Note), "position": rovUint(placement.Position),
	}}
	if len(program.Steps) != 1 || len(program.Steps[0].Body) == 0 || program.Steps[0].Body[0].Op != "let" || program.Steps[0].Body[0].Name != "origin_request" || program.Steps[0].Body[0].Expr.Literal == nil || program.Steps[0].Body[0].Expr.Literal.Kind != "object" {
		return nil, request, fmt.Errorf("fee-origin request template changed")
	}
	program.Steps[0].Body[0].Expr.Literal = &literal
	d.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		return nil, request, err
	}
	leaves, uses := 0, 0
	for i := range d.Flow.Nodes {
		if d.Flow.Nodes[i].ID == "fee_origin_request_literal" {
			leaves++
			d.Flow.Nodes[i].Literal, err = json.Marshal(literal)
			if err != nil {
				return nil, request, err
			}
		}
	}
	for _, edge := range d.Flow.Edges {
		if edge.From == "fee_origin_request_literal" {
			uses++
		}
	}
	if leaves != 1 || uses != 1 {
		return nil, request, fmt.Errorf("fee-origin request must have one dedicated visible graph leaf")
	}
	p, err := compileRecipe(d)
	if err != nil {
		return nil, request, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil {
		return nil, request, err
	}
	request = nativeOrdFeeOriginBitcoinRequest{
		Profile: nativeOrdFeeOriginBitcoinRequestProfile, TemplateJSONSHA256: nativeOrdFeeOriginBitcoinTemplateSHA256,
		SourceProfile: recipeBitcoinEventsProfile, VerifierProfile: recipeVerifiedBlockParserProfile,
		BlockHash: blockHash, Height: height, TxCount: txCount, TxIndex: txIndex, TxID: txid, Placement: placement,
		SpecializedSemanticHash: p.semanticHash(), SpecializedJSONSHA256: recipeStoreHash(raw),
	}
	return p, request, nil
}

type nativeOrdFeeOriginBitcoinState struct {
	recipeOrderedJSONState
	block       blockView
	value       func(int, int) (uint64, error)
	lookupError error
}

func (s *nativeOrdFeeOriginBitcoinState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if key.Table != "input_values" {
		return s.recipeOrderedJSONState.ReadOrdered(ctx, key)
	}
	if _, err := s.transaction.Get(ctx, key); err != nil {
		return recipeOrderedValue{}, err
	}
	position, err := parseTXIOPosition("input", key.Key)
	if err != nil || position.Height != s.block.Height || position.TxIndex < 0 || position.TxIndex >= len(s.block.Transactions) || position.IOIndex < 0 || position.IOIndex >= len(s.block.Transactions[position.TxIndex].Inputs) || s.value == nil {
		return recipeOrderedValue{}, fmt.Errorf("checked fee-origin input amount unavailable")
	}
	value, err := s.value(position.TxIndex, position.IOIndex)
	if err != nil {
		s.lookupError = err
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"value": rovUint(value)}}, err
}

type nativeOrdFeeOriginBitcoinResult struct {
	Point                                   satlinePoint
	Position, FeeOffset, PriorFees, Subsidy uint64
}

func nativeOrdFeeOriginBitcoinRun(ctx context.Context, p *recipeProgram, request nativeOrdFeeOriginBitcoinRequest, block blockView, value func(int, int) (uint64, error), source func(func(map[string]recipeOrderedValue) error) error) (nativeOrdFeeOriginBitcoinResult, error) {
	var empty nativeOrdFeeOriginBitcoinResult
	if ctx == nil || p == nil || p.ordered == nil || source == nil {
		return empty, fmt.Errorf("fee-origin context, program and source required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	expected, binding, err := nativeOrdFeeOriginBitcoinSpecialize(request.Height, request.BlockHash, request.TxCount, request.TxIndex, request.TxID, request.Placement)
	if err != nil {
		return empty, err
	}
	raw, err := json.Marshal(p.definition)
	if err != nil || binding != request || recipeStoreHash(raw) != binding.SpecializedJSONSHA256 || indexDigest(p.ordered) != indexDigest(expected.ordered) || block.Height != request.Height || block.Hash != request.BlockHash || len(block.Transactions) != request.TxCount {
		return empty, fmt.Errorf("fee-origin specialization identity mismatch")
	}
	txn, err := recipeStateBegin(nativeOrdPlacementBitcoinEmptyBackend{}, recipeStateVersion{Checkpoint: "candidate-fee-origin-empty"}, request.digest(), recipeStateLimits{
		MaxTouched: recipeStateHardTouched, MaxOperations: recipeStateHardOperations, MaxValueBytes: recipeStateHardValueBytes, MaxBytes: recipeStateHardBytes,
	})
	if err != nil {
		return empty, err
	}
	defer txn.Abort()
	state := &nativeOrdFeeOriginBitcoinState{recipeOrderedJSONState: recipeOrderedJSONState{transaction: txn}, block: block, value: value}
	m := recipeOrderedMachine{ctx: ctx, orderedState: state, vars: map[string]recipeOrderedValue{}, source: source, executionProfile: p.ordered.ExecutionProfile}
	if err = m.exec(p.ordered.Steps, 0); err != nil {
		if state.lookupError != nil {
			prefix := m.vars["origin_lookup_error_prefix"]
			if prefix.Kind != "text" {
				return empty, fmt.Errorf("fee-origin ordinary lookup context unavailable: %w", state.lookupError)
			}
			return empty, fmt.Errorf("%s%w", prefix.Text, state.lookupError)
		}
		if message := m.vars["origin_error"]; message.Kind == "text" && message.Text != "" {
			return empty, fmt.Errorf("%s", message.Text)
		}
		return empty, err
	}
	row, err := state.ReadOrdered(ctx, recipeStateKey{"origins", outputCoordinate(0, request.TxIndex, request.Height)})
	if err != nil {
		return empty, err
	}
	if row.Kind != "object" || len(row.Object) != 10 || row.Object["block"].Kind != "text" || row.Object["txid"].Kind != "text" || row.Object["block"].Text != request.BlockHash {
		return empty, fmt.Errorf("fee-origin proposal unavailable")
	}
	for _, field := range []string{"height", "tx_index", "vout", "offset", "position", "fee_offset", "prior_fees", "subsidy"} {
		if row.Object[field].Kind != "uint" {
			return empty, fmt.Errorf("fee-origin proposal integer shape changed")
		}
	}
	ti, vout := row.Object["tx_index"].Uint, row.Object["vout"].Uint
	if row.Object["height"].Uint != uint64(block.Height) || ti >= uint64(len(block.Transactions)) || row.Object["txid"].Text != block.Transactions[ti].TxID || vout >= uint64(len(block.Transactions[ti].Outputs)) {
		return empty, fmt.Errorf("fee-origin proposal Bitcoin coordinates changed")
	}
	return nativeOrdFeeOriginBitcoinResult{Point: satlinePoint{TxID: row.Object["txid"].Text, Vout: uint32(vout), Offset: row.Object["offset"].Uint, Height: block.Height, BlockHash: block.Hash, TxIndex: int(ti)}, Position: row.Object["position"].Uint, FeeOffset: row.Object["fee_offset"].Uint, PriorFees: row.Object["prior_fees"].Uint, Subsidy: row.Object["subsidy"].Uint}, nil
}

func nativeOrdFeeOriginBitcoinCandidate(ctx context.Context, block blockView, txIndex int, placement inscriptionInitialPlacement, value func(int, int) (uint64, error)) (nativeOrdFeeOriginBitcoinResult, error) {
	var empty nativeOrdFeeOriginBitcoinResult
	if ctx == nil {
		return empty, fmt.Errorf("fee-origin context required")
	}
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return empty, err
	}
	owned := source.block
	if txIndex < 0 || txIndex >= len(owned.Transactions) {
		return empty, fmt.Errorf("transaction index %d outside block", txIndex)
	}
	p, request, err := nativeOrdFeeOriginBitcoinSpecialize(owned.Height, owned.Hash, len(owned.Transactions), txIndex, owned.Transactions[txIndex].TxID, placement)
	if err != nil {
		return empty, err
	}
	return nativeOrdFeeOriginBitcoinRun(ctx, p, request, owned, value, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, owned, yield)
	})
}
