package main

// This is a policy experiment over explicit, already checked Bitcoin amounts.
// It neither registers a public source nor supplies a receipt/selected authority.
// Lazy evidence acquisition and the parent relation state machine remain outside
// this candidate, so passing these tests does not authorize native activation.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
)

func ordMovementCandidateProgram(t *testing.T) recipeOrderedProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/candidates/ord-cross-transaction-movement.json")
	if err != nil {
		t.Fatal(err)
	}
	if recipeStoreHash(raw) != "734d4cc84a26202c10b7e0e19cf4c9d6a30e84a74e98f001721557f7e3db376b" {
		t.Fatal("private movement JSON/graph changed; review its complete binding")
	}
	var doc nativeOrdSameTransactionDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != "gateway-private-ordered-candidate-v1" || doc.Activation != "inactive" || doc.SourceProfile != "gateway-explicit-bitcoin-movement-facts-v1" || doc.Reference != ordParentReference || doc.Definition.Source != "candidate.bitcoin.movement_facts" || doc.Definition.ExecutionProfile != recipeOrderedStreamingProfile || doc.Definition.Flow == nil || doc.Definition.Flow.Version != 2 {
		t.Fatal("private candidate contract changed")
	}
	if _, err := compileRecipe(doc.Definition); err == nil {
		t.Fatal("private movement facts became a public source")
	}
	p, err := parseOrderedRecipeProgram(doc.Definition.Ordered, true, doc.Definition.ExecutionProfile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ordMovementCandidateFacts(tx transactionView, amounts []uint64, vin int, offset uint64, fees []uint64, block blockView) map[string]recipeOrderedValue {
	inputs := make([]recipeOrderedValue, len(tx.Inputs))
	for i, input := range tx.Inputs {
		inputs[i] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"coinbase": rovBool(input.Coinbase), "value": rovUint(amounts[i])}}
	}
	list := func(values []uint64) recipeOrderedValue {
		out := make([]recipeOrderedValue, len(values))
		for i, v := range values {
			out[i] = rovUint(v)
		}
		return recipeOrderedValue{Kind: "list", List: out}
	}
	outputs := func(tx transactionView) recipeOrderedValue {
		out := make([]uint64, len(tx.Outputs))
		for i, output := range tx.Outputs {
			out[i] = output.ValueSats
		}
		return list(out)
	}
	coinbase := transactionView{}
	hasCoinbase := len(block.Transactions) != 0 && block.Transactions[0].Coinbase
	if hasCoinbase {
		coinbase = block.Transactions[0]
	}
	index := uint64(0)
	if vin >= 0 {
		index = uint64(vin)
	}
	return map[string]recipeOrderedValue{
		"vin_present": rovBool(vin >= 0), "vin": rovUint(index), "vin_display": rovText(strconv.Itoa(vin)),
		"source_offset": rovUint(offset), "inputs": {Kind: "list", List: inputs}, "outputs": outputs(tx),
		"transaction_coinbase": rovBool(tx.Coinbase), "transaction_txid": rovText(tx.TxID),
		"preceding_fees": list(fees), "subsidy": rovUint(subsidyAtHeight(block.Height)),
		"has_coinbase": rovBool(hasCoinbase), "coinbase_outputs": outputs(coinbase),
	}
}

func ordMovementCandidateRun(ctx context.Context, program recipeOrderedProgram, facts map[string]recipeOrderedValue) (map[string]recipeOrderedValue, error) {
	state := &nativeOrdSameTransactionSink{}
	var result map[string]recipeOrderedValue
	err := recipeOrderedExecuteStateStream(ctx, program, state, func(yield func(map[string]recipeOrderedValue) error) error { return yield(facts) }, func(table, key string, value recipeOrderedValue) error {
		if table != "movement" || key != "result" || result != nil || value.Kind != "object" || len(value.Object) != 11 {
			return fmt.Errorf("private movement output schema changed")
		}
		result = value.Object
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil || state.aborted {
		return nil, fmt.Errorf("private movement output missing")
	}
	return result, nil
}

func TestOrdMovementCandidateFrozenTraversalDifferential(t *testing.T) {
	program := ordMovementCandidateProgram(t)
	for _, tc := range []struct {
		name                          string
		amounts, outputs, fees, claim []uint64
		vin                           int
		offset                        uint64
	}{
		{"first", []uint64{100}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 0},
		{"last_output_sat", []uint64{100}, []uint64{30, 60}, nil, []uint64{5_000_000_010}, 0, 89},
		{"output_boundary", []uint64{100}, []uint64{30, 60}, nil, []uint64{5_000_000_010}, 0, 30},
		{"later_input", []uint64{30, 20, 50}, []uint64{40, 50}, nil, []uint64{5_000_000_010}, 2, 0},
		{"zero_outputs", []uint64{100}, []uint64{0, 0, 90}, nil, []uint64{5_000_000_010}, 0, 0},
		{"first_fee", []uint64{100}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 90},
		{"last_fee", []uint64{100}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 99},
		{"prior_fees", []uint64{100}, []uint64{90}, []uint64{3, 0, 5}, []uint64{5_000_000_018}, 0, 95},
		{"coinbase_boundary", []uint64{100}, []uint64{90}, []uint64{3, 5}, []uint64{5_000_000_013, 5}, 0, 95},
		{"zero_coinbase_output", []uint64{100}, []uint64{90}, nil, []uint64{0, 5_000_000_010}, 0, 95},
		{"unclaimed_exact", []uint64{100}, []uint64{90}, nil, []uint64{5_000_000_005}, 0, 95},
		{"no_coinbase_outputs", []uint64{100}, []uint64{90}, nil, nil, 0, 95},
		{"no_transaction_outputs", []uint64{100}, nil, nil, []uint64{5_000_000_100}, 0, 95},
		{"offset_outside", []uint64{100}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 100},
		{"zero_input", []uint64{0}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 0},
		{"output_overflow", []uint64{100}, []uint64{math.MaxUint64, 1}, nil, []uint64{5_000_000_010}, 0, 0},
		{"prefix_overflow", []uint64{math.MaxUint64, 1, 5}, []uint64{1}, nil, []uint64{5_000_000_010}, 2, 0},
		{"position_overflow", []uint64{math.MaxUint64, 5}, []uint64{1}, nil, []uint64{5_000_000_010}, 1, 1},
		{"fee_input_total_overflow", []uint64{100, math.MaxUint64}, []uint64{90}, nil, []uint64{5_000_000_010}, 0, 95},
		{"prior_fees_overflow", []uint64{100}, []uint64{90}, []uint64{math.MaxUint64, 1}, []uint64{5_000_000_010}, 0, 95},
		{"coinbase_position_overflow", []uint64{100}, []uint64{90}, []uint64{math.MaxUint64}, []uint64{5_000_000_010}, 0, 95},
	} {
		t.Run(tc.name, func(t *testing.T) {
			coinID, targetID := testID(901), testID(902)
			funding := append(append([]uint64(nil), tc.amounts...), tc.fees...)
			before := testBlock(100, testCoinbase(coinID, funding...))
			transactions := []transactionView{testCoinbase(testID(903), tc.claim...)}
			for i := range tc.fees {
				transactions = append(transactions, testTx(testID(uint64(910+i)), []inputView{{PrevTxID: coinID, PrevVout: uint32(len(tc.amounts) + i)}}, 0))
			}
			inputs := make([]inputView, len(tc.amounts))
			for i := range inputs {
				inputs[i] = inputView{PrevTxID: coinID, PrevVout: uint32(i)}
			}
			tx := testTx(targetID, inputs, tc.outputs...)
			transactions = append(transactions, tx)
			block := testBlock(101, transactions...)
			backend := &memorySatlineBackend{blocks: map[int64]blockView{100: before, 101: block}, tip: 101}
			point := satlinePoint{TxID: coinID, Vout: uint32(tc.vin), Offset: tc.offset, Height: 100, BlockHash: before.Hash, TxIndex: 0}
			want := newSatlineResolver(backend).traverse(point, 1)
			got, err := ordMovementCandidateRun(context.Background(), program, ordMovementCandidateFacts(tx, tc.amounts, tc.vin, tc.offset, tc.fees, block))
			if err != nil {
				t.Fatal(err)
			}
			if got["state"].Text != want.State || got["note"].Text != want.Note {
				t.Fatalf("candidate state=%q note=%q; frozen=%q %q", got["state"].Text, got["note"].Text, want.State, want.Note)
			}
			if len(want.Hops) == 0 {
				return
			}
			h := want.Hops[0]
			if got["type"].Text != h.Type || got["has_destination"].Bool != (h.Destination.TxID != "") {
				t.Fatalf("candidate type/destination differs: %v %+v", got, h)
			}
			for key, value := range map[string]uint64{"position": h.InputStreamPosition, "vout": uint64(h.Destination.Vout), "offset": h.Destination.Offset, "transaction_fee": h.TransactionFeeSats, "fee_offset": h.FeeOffset, "prior_fees": h.PriorBlockFeesSats, "coinbase_position": h.CoinbaseStreamOffset} {
				if got[key].Kind != "uint" || got[key].Uint != value {
					t.Fatalf("%s candidate=%+v frozen=%d", key, got[key], value)
				}
			}
		})
	}
}

func TestOrdMovementCandidateInputBoundsAndCancellation(t *testing.T) {
	program := ordMovementCandidateProgram(t)
	tx := testTx(testID(920), []inputView{{PrevTxID: testID(921)}}, 90)
	block := testBlock(101, testCoinbase(testID(922), 5_000_000_010), tx)
	for _, vin := range []int{-1, 1} {
		got, err := ordMovementCandidateRun(context.Background(), program, ordMovementCandidateFacts(tx, []uint64{100}, vin, 0, nil, block))
		if err != nil || got["state"].Text != "UNRESOLVED" || got["note"].Text != fmt.Sprintf("spending vin %d is outside transaction inputs", vin) {
			t.Fatal("vin bound changed", got, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := ordMovementCandidateRun(ctx, program, ordMovementCandidateFacts(tx, []uint64{100}, 0, 0, nil, block))
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("canceled candidate produced a result", got, err)
	}
}
