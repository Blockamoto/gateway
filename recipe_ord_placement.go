package main

// Private initial-provenance policy candidate. No receipt producer/reader or
// enabled native call path uses it. Input values are lazy read-only facts;
// pointer/unbound/FIFO/output/fee decisions remain visible ordinary operations.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed recipes/candidates/ord-provenance-placement.json
var nativeOrdPlacementJSON []byte

const nativeOrdPlacementJSONSHA256 = "fcd8c40f7517ba74eafe7298255a0babcc4f1be7ea9574b2c5f3c143c821e581"
const nativeOrdPlacementSource = "candidate.ord.provenance_placement_facts"
const nativeOrdPlacementFactsProfile = "gateway-owned-ord-provenance-placement-facts-v1"

var nativeOrdPlacementOnce sync.Once
var nativeOrdPlacementProgram recipeOrderedProgram
var nativeOrdPlacementError error

func nativeOrdPlacementPolicy() (recipeOrderedProgram, error) {
	nativeOrdPlacementOnce.Do(func() {
		if recipeStoreHash(nativeOrdPlacementJSON) != nativeOrdPlacementJSONSHA256 {
			nativeOrdPlacementError = fmt.Errorf("private placement JSON/graph changed; explicit review required")
			return
		}
		var d nativeOrdSameTransactionDocument
		if err := json.Unmarshal(nativeOrdPlacementJSON, &d); err != nil {
			nativeOrdPlacementError = err
			return
		}
		lookup := recipeInputValueLookupBinding()
		lookup.Name = "input_values"
		if d.Format != "gateway-private-ordered-candidate-v1" || d.Activation != "inactive" || d.SourceProfile != nativeOrdPlacementFactsProfile || d.Reference != ordParentReference || d.Definition.Source != nativeOrdPlacementSource || d.Definition.ExecutionProfile != recipeOrderedStreamingProfile || d.Definition.Flow == nil || d.Definition.Flow.Version != 2 || len(d.Definition.Lookups) != 1 || d.Definition.Lookups[0] != lookup {
			nativeOrdPlacementError = fmt.Errorf("private placement facts/lookup contract changed")
			return
		}
		nativeOrdPlacementProgram, nativeOrdPlacementError = parseOrderedRecipeProgram(d.Definition.Ordered, true, d.Definition.ExecutionProfile)
	})
	return nativeOrdPlacementProgram, nativeOrdPlacementError
}

type nativeOrdPlacementInputState struct {
	value   func(int) (uint64, error)
	height  int64
	txIndex int
	inputs  int
	aborted bool
}

func (s *nativeOrdPlacementInputState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	p, err := parseTXIOPosition("input", key.Key)
	if err != nil || key.Table != "input_values" || p.Height != s.height || p.TxIndex != s.txIndex || p.IOIndex < 0 || p.IOIndex >= s.inputs || s.value == nil {
		return recipeOrderedValue{}, fmt.Errorf("private input-value fact unavailable")
	}
	value, err := s.value(p.IOIndex)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	// The public bitcoin.input_value point additionally owns creation anchors.
	// This private callback boundary supplies only the value consumed by policy.
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"value": rovUint(value)}}, nil
}
func (*nativeOrdPlacementInputState) PutOrdered(context.Context, recipeStateKey, recipeOrderedValue) error {
	return fmt.Errorf("private placement policy cannot write state")
}
func (*nativeOrdPlacementInputState) DeleteOrdered(context.Context, recipeStateKey) error {
	return fmt.Errorf("private placement policy cannot delete state")
}
func (s *nativeOrdPlacementInputState) AbortOrdered() { s.aborted = true }

func nativeOrdPlacementFacts(ctx context.Context, tx transactionView, height int64, env ordEnvelope) (map[string]recipeOrderedValue, error) {
	if height < 0 || tx.Index < 0 {
		return nil, fmt.Errorf("private placement coordinate unavailable")
	}
	inputs := make([]recipeOrderedValue, len(tx.Inputs))
	for i, input := range tx.Inputs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		inputs[i] = rovBool(input.Coinbase)
	}
	outputs := make([]recipeOrderedValue, len(tx.Outputs))
	for i, output := range tx.Outputs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		outputs[i] = rovUint(output.ValueSats)
	}
	input, pointer := uint64(0), uint64(0)
	if env.Input >= 0 {
		input = uint64(env.Input)
	}
	if env.Pointer != nil {
		pointer = *env.Pointer
	}
	return map[string]recipeOrderedValue{
		"height": rovUint(uint64(height)), "tx_index": rovUint(uint64(tx.Index)),
		"input_present": rovBool(env.Input >= 0), "input_index": rovUint(input), "unbound": rovBool(env.Unbound),
		"has_pointer": rovBool(env.Pointer != nil), "pointer": rovUint(pointer),
		"inputs_coinbase": {Kind: "list", List: inputs}, "outputs": {Kind: "list", List: outputs},
	}, nil
}

func nativeOrdPlacementResult(values map[string]recipeOrderedValue) inscriptionInitialPlacement {
	result := inscriptionInitialPlacement{OutputIndex: -1}
	result.State, result.Note = values["state"].Text, values["note"].Text
	result.Position, result.Offset = values["position"].Uint, values["offset"].Uint
	if values["has_output"].Bool {
		result.OutputIndex = int(values["output_index"].Uint)
	}
	return result
}

func nativeOrdPlacementEvaluate(ctx context.Context, tx transactionView, height int64, env ordEnvelope, value func(int) (uint64, error)) (inscriptionInitialPlacement, error) {
	empty := inscriptionInitialPlacement{OutputIndex: -1}
	if ctx == nil {
		return empty, fmt.Errorf("private placement context required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	program, err := nativeOrdPlacementPolicy()
	if err != nil {
		return empty, err
	}
	facts, err := nativeOrdPlacementFacts(ctx, tx, height, env)
	if err != nil {
		return empty, err
	}
	state := &nativeOrdPlacementInputState{value: value, height: height, txIndex: tx.Index, inputs: len(tx.Inputs)}
	count := 0
	// Use the same generic machine directly so a failed lazy read can preserve
	// the historical helper's partial Position return alongside the original
	// error object. No partial result grants publication/proof authority.
	m := recipeOrderedMachine{ctx: ctx, orderedState: state, vars: map[string]recipeOrderedValue{}, executionProfile: program.ExecutionProfile}
	m.source = func(yield func(map[string]recipeOrderedValue) error) error { return yield(facts) }
	m.emit = func(table, key string, v recipeOrderedValue) error {
		if table != "placement" || key != "result" || count != 0 || v.Kind != "object" || len(v.Object) != 7 {
			return fmt.Errorf("private placement proposal differs from its schema")
		}
		for _, name := range []string{"state", "note", "error"} {
			if v.Object[name].Kind != "text" {
				return fmt.Errorf("private placement text field unavailable")
			}
		}
		for _, name := range []string{"position", "output_index", "offset"} {
			if v.Object[name].Kind != "uint" {
				return fmt.Errorf("private placement integer field unavailable")
			}
		}
		if v.Object["has_output"].Kind != "bool" {
			return fmt.Errorf("private placement output presence unavailable")
		}
		count++
		return nil
	}
	err = m.exec(program.Steps, 0)
	result := nativeOrdPlacementResult(m.vars)
	if err != nil {
		state.AbortOrdered()
		return result, err
	}
	if count != 1 || state.aborted {
		return empty, fmt.Errorf("private placement proposal missing")
	}
	if message := m.vars["error"].Text; message != "" {
		return result, fmt.Errorf("%s", message)
	}
	return result, nil
}

// The caller explicitly supplies checked amounts; this adapter never discovers
// them or upgrades their evidence. Raw ownership and ordinary inventory derive
// the envelope and transaction, independently of mutable decoded/cache fields.
func nativeOrdPlacementCandidate(ctx context.Context, block blockView, txIndex int, revealIndex uint32, value func(int) (uint64, error)) (inscriptionInitialPlacement, error) {
	empty := inscriptionInitialPlacement{OutputIndex: -1}
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return empty, err
	}
	owned := source.block
	owned.Verification = block.Verification
	if txIndex < 0 || txIndex >= len(owned.Transactions) {
		return empty, fmt.Errorf("private placement transaction unavailable")
	}
	inventory, err := nativeInventoryBitcoinCollect(ctx, owned, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, source.block, yield)
	})
	if err != nil {
		return empty, err
	}
	for _, occurrence := range inventory.Occurrences {
		if occurrence.TxIndex == txIndex && occurrence.Index == revealIndex {
			return nativeOrdPlacementEvaluate(ctx, owned.Transactions[txIndex], owned.Height, occurrence.Envelope, value)
		}
	}
	return empty, fmt.Errorf("private placement occurrence unavailable")
}
