package main

// Candidate native adapter for the public ordinary placement graph. Activation
// must migrate live and detached receipt policy together; no current entrypoint
// calls this adapter. The host owns Bitcoin bytes, identity representation,
// selected-source coordinates and lazy checked amounts, not Ord decisions.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
)

const nativeOrdPlacementBitcoinActive = false
const nativeOrdPlacementBitcoinTemplateSHA256 = "a3a8bf0752dac4bfe396d757676aade2d6ed07c9e1d0ea313f8b304703187756"
const nativeOrdPlacementBitcoinSelectionProfile = "gateway-ord-placement-literal-selection-v1"

//go:embed recipes/protocols/ord-provenance-placement-from-bitcoin.json
var nativeOrdPlacementBitcoinJSON []byte

var nativeOrdPlacementBitcoinOnce sync.Once
var nativeOrdPlacementBitcoinTemplateError error

type nativeOrdPlacementBitcoinRequest struct {
	Profile, TemplateJSONSHA256, IdentityCodec string
	CanonicalID, BlockHash                     string
	Height                                     int64
	TxIndex                                    int
	SpecializedSemanticHash                    string
	SpecializedJSONSHA256                      string
}

func (r nativeOrdPlacementBitcoinRequest) digest() string {
	raw, _ := json.Marshal(r)
	return recipeStoreHash(raw)
}

func nativeOrdPlacementBitcoinTemplate() error {
	nativeOrdPlacementBitcoinOnce.Do(func() {
		if recipeStoreHash(nativeOrdPlacementBitcoinJSON) != nativeOrdPlacementBitcoinTemplateSHA256 {
			nativeOrdPlacementBitcoinTemplateError = fmt.Errorf("public placement template changed; explicit adapter review required")
			return
		}
		d, err := parseRecipe(nativeOrdPlacementBitcoinJSON)
		if err == nil {
			_, err = compileRecipe(d)
		}
		nativeOrdPlacementBitcoinTemplateError = err
	})
	return nativeOrdPlacementBitcoinTemplateError
}

// Only one dedicated text literal may differ from the exact pinned public
// template. Both the visible graph and executable AST receive the same value;
// normal compilation then checks their equivalence. No arbitrary AST is accepted.
func nativeOrdPlacementBitcoinSpecialize(id string, height int64, blockHash string, txIndex int) (*recipeProgram, nativeOrdPlacementBitcoinRequest, error) {
	var request nativeOrdPlacementBitcoinRequest
	txid, index, err := inscriptionParts(id)
	if err != nil {
		return nil, request, err
	}
	if height < 0 || txIndex < 0 || !validHash(blockHash) {
		return nil, request, fmt.Errorf("selected placement coordinates unavailable")
	}
	if err = nativeOrdPlacementBitcoinTemplate(); err != nil {
		return nil, request, err
	}
	d, err := parseRecipe(nativeOrdPlacementBitcoinJSON)
	if err != nil {
		return nil, request, err
	}
	ordered, err := parseOrderedRecipeProgram(d.Ordered, false, d.ExecutionProfile)
	if err != nil {
		return nil, request, err
	}
	canonical := txid + "i" + strconv.Itoa(index)
	if len(ordered.Steps) != 1 || ordered.Steps[0].Op != "for_events" || len(ordered.Steps[0].Body) == 0 {
		return nil, request, fmt.Errorf("placement selection template unavailable")
	}
	selector := &ordered.Steps[0].Body[0]
	if selector.Op != "let" || selector.Name != "layout_target_id" || selector.Expr.Literal == nil || selector.Expr.Literal.Kind != "text" || selector.Expr.Literal.Text != "" {
		return nil, request, fmt.Errorf("placement selection literal changed")
	}
	selector.Expr.Literal.Text = canonical
	d.Ordered, err = recipeOrderedProgramJSON(ordered)
	if err != nil {
		return nil, request, err
	}
	leaf := -1
	for i, node := range d.Flow.Nodes {
		if node.ID == "placement_target_literal" {
			if leaf >= 0 || node.Kind != "literal" {
				return nil, request, fmt.Errorf("placement selection graph leaf changed")
			}
			leaf = i
		}
	}
	uses := 0
	for _, edge := range d.Flow.Edges {
		if edge.From == "placement_target_literal" {
			uses++
		}
	}
	if leaf < 0 || uses != 1 {
		return nil, request, fmt.Errorf("placement selection literal must have one visible use")
	}
	d.Flow.Nodes[leaf].Literal, err = json.Marshal(rovText(canonical))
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
	request = nativeOrdPlacementBitcoinRequest{
		Profile: nativeOrdPlacementBitcoinSelectionProfile, TemplateJSONSHA256: nativeOrdPlacementBitcoinTemplateSHA256,
		IdentityCodec: nativeOrdSameTransactionIdentityCodec, CanonicalID: canonical, BlockHash: blockHash, Height: height, TxIndex: txIndex,
		SpecializedSemanticHash: p.semanticHash(), SpecializedJSONSHA256: recipeStoreHash(raw),
	}
	return p, request, nil
}

// The adapter uses the existing generic bounded JSON transaction for temporary
// state and has no publishing backend. Reads/writes own their byte snapshots.
type nativeOrdPlacementBitcoinEmptyBackend struct{}

func (nativeOrdPlacementBitcoinEmptyBackend) ReadState(context.Context, recipeStateVersion, recipeStateKey) (recipeStateValue, error) {
	return recipeStateValue{}, nil
}
func (nativeOrdPlacementBitcoinEmptyBackend) ApplyState(context.Context, recipeStateVersion, string, recipeStateBatch) (recipeStateVersion, error) {
	return recipeStateVersion{}, fmt.Errorf("candidate placement state cannot publish")
}

type nativeOrdPlacementBitcoinState struct {
	recipeOrderedJSONState
	request nativeOrdPlacementBitcoinRequest
	inputs  int
	value   func(int) (uint64, error)
}

func (s *nativeOrdPlacementBitcoinState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if key.Table != "input_values" {
		return s.recipeOrderedJSONState.ReadOrdered(ctx, key)
	}
	// Count lookup access in the same generic operation budget as table reads.
	if _, err := s.transaction.Get(ctx, key); err != nil {
		return recipeOrderedValue{}, err
	}
	position, err := parseTXIOPosition("input", key.Key)
	if err != nil || position.Height != s.request.Height || position.TxIndex != s.request.TxIndex || position.IOIndex < 0 || position.IOIndex >= s.inputs || s.value == nil {
		return recipeOrderedValue{}, fmt.Errorf("checked placement input amount unavailable")
	}
	value, err := s.value(position.IOIndex)
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"value": rovUint(value)}}, err
}

func nativeOrdPlacementBitcoinRun(ctx context.Context, p *recipeProgram, request nativeOrdPlacementBitcoinRequest, inputCount int, value func(int) (uint64, error), source func(func(map[string]recipeOrderedValue) error) error) (inscriptionInitialPlacement, error) {
	empty := inscriptionInitialPlacement{OutputIndex: -1}
	if ctx == nil || p == nil || p.ordered == nil || source == nil {
		return empty, fmt.Errorf("candidate placement context, program and source required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	compiledJSON, err := json.Marshal(p.definition)
	txid, index, identityErr := inscriptionParts(request.CanonicalID)
	if err != nil || identityErr != nil || request.CanonicalID != txid+"i"+strconv.Itoa(index) || request.Profile != nativeOrdPlacementBitcoinSelectionProfile || request.TemplateJSONSHA256 != nativeOrdPlacementBitcoinTemplateSHA256 || request.IdentityCodec != nativeOrdSameTransactionIdentityCodec || request.SpecializedSemanticHash != p.semanticHash() || request.SpecializedJSONSHA256 != recipeStoreHash(compiledJSON) {
		return empty, fmt.Errorf("placement specialization identity mismatch")
	}
	if len(p.ordered.Steps) != 1 || len(p.ordered.Steps[0].Body) == 0 || p.ordered.Steps[0].Body[0].Name != "layout_target_id" || p.ordered.Steps[0].Body[0].Expr.Literal == nil || p.ordered.Steps[0].Body[0].Expr.Literal.Text != request.CanonicalID {
		return empty, fmt.Errorf("placement specialization caller identity mismatch")
	}
	// Self-consistent supplied hashes do not establish the reviewed policy.
	// Re-derive the sole permitted literal specialization, including the runtime
	// AST that execution will consume, before any source or lookup is entered.
	expected, expectedRequest, err := nativeOrdPlacementBitcoinSpecialize(request.CanonicalID, request.Height, request.BlockHash, request.TxIndex)
	if err != nil {
		return empty, err
	}
	if request != expectedRequest || request.SpecializedJSONSHA256 != recipeStoreHash(compiledJSON) || indexDigest(p.ordered) != indexDigest(expected.ordered) {
		return empty, fmt.Errorf("placement specialization differs from reviewed policy")
	}
	txn, err := recipeStateBegin(nativeOrdPlacementBitcoinEmptyBackend{}, recipeStateVersion{Checkpoint: "candidate-placement-empty"}, request.digest(), recipeStateLimits{
		MaxTouched: recipeStateHardTouched, MaxOperations: recipeStateHardOperations, MaxValueBytes: recipeStateHardValueBytes, MaxBytes: recipeStateHardBytes,
	})
	if err != nil {
		return empty, err
	}
	defer txn.Abort()
	state := &nativeOrdPlacementBitcoinState{recipeOrderedJSONState: recipeOrderedJSONState{transaction: txn}, request: request, inputs: inputCount, value: value}
	m := recipeOrderedMachine{ctx: ctx, orderedState: state, vars: map[string]recipeOrderedValue{}, source: source, executionProfile: p.ordered.ExecutionProfile}
	err = m.exec(p.ordered.Steps, 0)
	// A failed lazy read retains the historical partial position, but no state
	// can publish. All values/error messages were computed by ordinary steps.
	values := map[string]recipeOrderedValue{}
	for _, field := range []string{"state", "note", "position", "has_output", "output_index", "offset"} {
		values[field] = m.vars["placement_"+field]
	}
	result := nativeOrdPlacementResult(values)
	if err != nil {
		if message := m.vars["placement_error"]; message.Kind == "text" && message.Text != "" {
			return result, fmt.Errorf("%s", message.Text)
		}
		return result, err
	}
	ref := inscriptionCoordinate(uint32(request.TxIndex), uint32(index), request.Height)
	row, err := state.ReadOrdered(ctx, recipeStateKey{"placements", ref})
	if err != nil {
		return result, err
	}
	if row.Kind != "object" || len(row.Object) != 14 || row.Object["id"].Text != request.CanonicalID || row.Object["txid"].Text != txid || row.Object["reveal_index"].Uint != uint64(index) || row.Object["ref"].Text != ref || row.Object["block"].Text != request.BlockHash || row.Object["height"].Uint != uint64(request.Height) || row.Object["tx_index"].Uint != uint64(request.TxIndex) {
		return empty, fmt.Errorf("selected placement occurrence unavailable")
	}
	for _, name := range []string{"state", "note", "id", "ref", "block", "txid"} {
		if row.Object[name].Kind != "text" {
			return empty, fmt.Errorf("selected placement text shape changed")
		}
	}
	for _, name := range []string{"height", "tx_index", "reveal_index", "input_index", "position", "output_index", "offset"} {
		if row.Object[name].Kind != "uint" {
			return empty, fmt.Errorf("selected placement integer shape changed")
		}
	}
	if row.Object["has_output"].Kind != "bool" {
		return empty, fmt.Errorf("selected placement output presence changed")
	}
	return nativeOrdPlacementResult(row.Object), nil
}

func nativeOrdPlacementBitcoinCandidate(ctx context.Context, block blockView, txIndex int, id string, value func(int) (uint64, error)) (inscriptionInitialPlacement, error) {
	empty := inscriptionInitialPlacement{OutputIndex: -1}
	if ctx == nil {
		return empty, fmt.Errorf("candidate placement context required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	txid, _, err := inscriptionParts(id)
	if err != nil {
		return empty, err
	}
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return empty, err
	}
	if txIndex < 0 || txIndex >= len(source.block.Transactions) || source.block.Transactions[txIndex].TxID != txid {
		return empty, fmt.Errorf("selected placement transaction identity mismatch")
	}
	p, request, err := nativeOrdPlacementBitcoinSpecialize(id, source.block.Height, source.block.Hash, txIndex)
	if err != nil {
		return empty, err
	}
	return nativeOrdPlacementBitcoinRun(ctx, p, request, len(source.block.Transactions[txIndex].Inputs), value, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, source.block, func(event map[string]recipeOrderedValue) error {
			// This is a Bitcoin transaction selection, not an envelope inventory.
			// All transaction controls remain; only the selected transaction's
			// inputs/outputs enter the ordinary parser and placement program.
			if event["kind"].Text == "tx_begin" || int(event["tx_index"].Uint) == txIndex {
				return yield(event)
			}
			return nil
		})
	})
}
