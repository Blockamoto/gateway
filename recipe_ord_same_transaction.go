package main

// Inactive private policy candidate. Its ordered AST uses only generic
// operations, but its owned-fact source is not a public compiler capability.
// No native writer, lookup, receipt verifier or Explorer route calls it yet.
import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed recipes/candidates/ord-same-transaction-policy.json
var nativeOrdSameTransactionJSON []byte

const nativeOrdSameTransactionJSONSHA256 = "adef6723d1385c7e573f54821a884376a5cccdf9f763e542a3666bc4010372cd"
const nativeOrdSameTransactionFactsProfile = "gateway-owned-ord-same-transaction-facts-v1"
const nativeOrdSameTransactionIdentityCodec = "gateway-inscription-id-trimspace-lowercase-uint32-v1"
const nativeOrdSameTransactionSource = "candidate.ord.same_transaction_facts"

type nativeOrdSameTransactionDocument struct {
	Format        string           `json:"candidate_format"`
	Activation    string           `json:"activation"`
	SourceProfile string           `json:"source_profile"`
	IdentityCodec string           `json:"identity_codec"`
	Reference     string           `json:"reference"`
	Definition    recipeDefinition `json:"definition"`
}

func (d *nativeOrdSameTransactionDocument) UnmarshalJSON(raw []byte) error {
	type fields nativeOrdSameTransactionDocument
	var wire struct {
		*fields
		Document json.RawMessage `json:"definition"`
	}
	wire.fields = (*fields)(d)
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	definition, err := parseRecipe(wire.Document)
	if err != nil {
		return err
	}
	d.Definition = definition
	return nil
}

var nativeOrdSameTransactionOnce sync.Once
var nativeOrdSameTransactionProgram recipeOrderedProgram
var nativeOrdSameTransactionError error

func nativeOrdSameTransactionPolicy() (recipeOrderedProgram, error) {
	nativeOrdSameTransactionOnce.Do(func() {
		if recipeStoreHash(nativeOrdSameTransactionJSON) != nativeOrdSameTransactionJSONSHA256 {
			nativeOrdSameTransactionError = fmt.Errorf("private same-transaction JSON/graph changed; explicit review required")
			return
		}
		var d nativeOrdSameTransactionDocument
		if err := json.Unmarshal(nativeOrdSameTransactionJSON, &d); err != nil {
			nativeOrdSameTransactionError = err
			return
		}
		if d.Format != "gateway-private-ordered-candidate-v1" || d.Activation != "inactive" || d.SourceProfile != nativeOrdSameTransactionFactsProfile || d.IdentityCodec != nativeOrdSameTransactionIdentityCodec || d.Reference != ordParentReference || d.Definition.Source != nativeOrdSameTransactionSource || d.Definition.ExecutionProfile != recipeOrderedStreamingProfile || d.Definition.Flow == nil || d.Definition.Flow.Version != 2 || firstMainnetInscriptionHeight != 767430 {
			nativeOrdSameTransactionError = fmt.Errorf("private same-transaction contract changed")
			return
		}
		nativeOrdSameTransactionProgram, nativeOrdSameTransactionError = parseOrderedRecipeProgram(d.Definition.Ordered, true, d.Definition.ExecutionProfile)
	})
	return nativeOrdSameTransactionProgram, nativeOrdSameTransactionError
}

type nativeOrdSameTransactionResult struct {
	State, Reason, Reference string
}

type nativeOrdSameTransactionSink struct{ aborted bool }

func (*nativeOrdSameTransactionSink) ReadOrdered(context.Context, recipeStateKey) (recipeOrderedValue, error) {
	return recipeOrderedValue{}, fmt.Errorf("private relationship policy has no state input")
}
func (*nativeOrdSameTransactionSink) PutOrdered(context.Context, recipeStateKey, recipeOrderedValue) error {
	return fmt.Errorf("private relationship policy cannot write state")
}
func (*nativeOrdSameTransactionSink) DeleteOrdered(context.Context, recipeStateKey) error {
	return fmt.Errorf("private relationship policy cannot delete state")
}
func (s *nativeOrdSameTransactionSink) AbortOrdered() { s.aborted = true }

// The identifier codec is explicit compatibility glue: inscriptionParts uses
// Unicode TrimSpace, lowercase, and ParseUint(32), including leading zeroes.
// It does not decide whether a relationship is valid. Original declaration
// spelling is folded without trimming, preserving the legacy comparison.
// Signed-to-uint presence fields encode representation, not protocol eligibility.
func nativeOrdSameTransactionFacts(child ordRecord, tx transactionView, parentID string, envelopes []ordEnvelope) map[string]recipeOrderedValue {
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
	inputs := make([]recipeOrderedValue, len(tx.Inputs))
	for i, input := range tx.Inputs {
		inputs[i] = rovBool(input.Coinbase)
	}
	rows := make([]recipeOrderedValue, len(envelopes))
	for i, envelope := range envelopes {
		parents := make([]recipeOrderedValue, len(envelope.Parents))
		for j, parent := range envelope.Parents {
			parents[j] = rovText(strings.ToLower(parent))
		}
		input := uint64(0)
		if envelope.Input >= 0 {
			input = uint64(envelope.Input)
		}
		rows[i] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
			"input_present": rovBool(envelope.Input >= 0), "input_index": rovUint(input),
			"has_pointer": rovBool(envelope.Pointer != nil), "parents_fold": {Kind: "list", List: parents},
		}}
	}
	return map[string]recipeOrderedValue{
		"parent_id_valid": rovBool(parentErr == nil), "parent_txid": rovText(parentTx), "parent_index": rovUint(uint64(parentIndex)),
		"child_id_valid": rovBool(childErr == nil), "child_id_txid": rovText(childTx), "child_id_index": rovUint(uint64(childIndex)),
		"child_index_present": rovBool(child.Index >= 0), "child_record_index": rovUint(index),
		"height_present": rovBool(child.Height >= 0), "height": rovUint(height),
		"transaction_txid_fold": rovText(strings.ToLower(tx.TxID)), "child_record_txid_fold": rovText(strings.ToLower(child.TxID)),
		"parent_declaration_fold": rovText(strings.ToLower(parentID)),
		"inputs_coinbase":         {Kind: "list", List: inputs}, "envelopes": {Kind: "list", List: rows},
	}
}

func nativeOrdSameTransactionEvaluate(ctx context.Context, facts map[string]recipeOrderedValue) (nativeOrdSameTransactionResult, error) {
	program, err := nativeOrdSameTransactionPolicy()
	if err != nil {
		return nativeOrdSameTransactionResult{}, err
	}
	state := &nativeOrdSameTransactionSink{}
	var result nativeOrdSameTransactionResult
	count := 0
	err = recipeOrderedExecuteStateStream(ctx, program, state, func(yield func(map[string]recipeOrderedValue) error) error { return yield(facts) }, func(table, key string, value recipeOrderedValue) error {
		if table != "relationship" || key != "result" || count != 0 || value.Kind != "object" || len(value.Object) != 3 || value.Object["state"].Kind != "text" || value.Object["reason"].Kind != "text" || value.Object["reference"].Kind != "text" || value.Object["reference"].Text != ordParentReference {
			return fmt.Errorf("private relationship proposal differs from its schema")
		}
		count++
		result = nativeOrdSameTransactionResult{value.Object["state"].Text, value.Object["reason"].Text, value.Object["reference"].Text}
		return nil
	})
	if err != nil {
		return nativeOrdSameTransactionResult{}, err
	}
	if state.aborted || count != 1 {
		return nativeOrdSameTransactionResult{}, fmt.Errorf("private relationship proposal missing")
	}
	return result, nil
}

// Candidate-only end-to-end boundary: privately reparse authenticated Bitcoin
// bytes, derive the complete inventory through the pinned ordinary candidate,
// and then supply one transaction's ordered facts to the policy. No legacy Ord
// parser, cached envelope, caller-supplied subset, proof fetch or publication is
// used. This does not issue a native inventory receipt or relationship proof.
func nativeOrdSameTransactionCandidate(ctx context.Context, block blockView, txIndex int, child ordRecord, parentID string) (nativeOrdSameTransactionResult, error) {
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return nativeOrdSameTransactionResult{}, err
	}
	owned := source.block
	owned.Verification = block.Verification
	if txIndex < 0 || txIndex >= len(owned.Transactions) {
		return nativeOrdSameTransactionResult{}, fmt.Errorf("private relationship transaction is unavailable")
	}
	inventory, err := nativeInventoryBitcoinCollect(ctx, owned, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, source.block, yield)
	})
	if err != nil {
		return nativeOrdSameTransactionResult{}, err
	}
	envelopes := []ordEnvelope{}
	for _, occurrence := range inventory.Occurrences {
		if occurrence.TxIndex == txIndex {
			if occurrence.Index != uint32(len(envelopes)) {
				return nativeOrdSameTransactionResult{}, fmt.Errorf("private relationship inventory order changed")
			}
			envelopes = append(envelopes, occurrence.Envelope)
		}
	}
	return nativeOrdSameTransactionEvaluate(ctx, nativeOrdSameTransactionFacts(child, owned.Transactions[txIndex], parentID, envelopes))
}
