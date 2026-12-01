package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type ordFeeOriginValueBackend struct {
	*memorySatlineBackend
	refs  map[string][2]int
	value func(int, int) (uint64, error)
}

func (b *ordFeeOriginValueBackend) Transaction(txid string, before int64) (satlineTxEvidence, error) {
	ref, ok := b.refs[txid]
	if !ok {
		return satlineTxEvidence{}, fmt.Errorf("controlled amount absent")
	}
	amount, err := b.value(ref[0], ref[1])
	return satlineTxEvidence{Tx: transactionView{TxID: txid, Outputs: []outputView{{N: 0, ValueSats: amount}}}, Height: before - 1}, err
}

// Frozen origin composition calls the existing fee/subsidy/FIFO helpers. The
// test backend only injects individual Bitcoin amounts, never a derived fee.
func ordFeeOriginFrozen(ctx context.Context, block blockView, txIndex int, placement inscriptionInitialPlacement, value func(int, int) (uint64, error)) (nativeOrdFeeOriginBitcoinResult, error) {
	var result nativeOrdFeeOriginBitcoinResult
	if placement.State != "verified_reveal_output" && placement.State != "fee_to_coinbase" {
		return result, fmt.Errorf("parent placement unresolved: %s", placement.Note)
	}
	if txIndex < 0 || txIndex >= len(block.Transactions) {
		return result, fmt.Errorf("transaction index %d outside block", txIndex)
	}
	refs := map[string][2]int{}
	for ti, tx := range block.Transactions {
		for vi, input := range tx.Inputs {
			refs[input.PrevTxID] = [2]int{ti, vi}
		}
	}
	backend := &ordFeeOriginValueBackend{memorySatlineBackend: &memorySatlineBackend{blocks: map[int64]blockView{block.Height: block}, tip: block.Height}, refs: refs, value: value}
	resolver := newSatlineResolver(backend)
	resolver.ctx = ctx
	dest := block.Transactions[txIndex]
	result.Position = placement.Position
	if placement.State == "fee_to_coinbase" {
		outputs, err := sumOutputs(dest)
		if err != nil {
			return nativeOrdFeeOriginBitcoinResult{}, err
		}
		prior, err := resolver.priorBlockFees(block, txIndex)
		if err != nil {
			return nativeOrdFeeOriginBitcoinResult{}, err
		}
		result.FeeOffset, result.PriorFees, result.Subsidy = result.Position-outputs, prior, subsidyAtHeight(block.Height)
		result.Position, err = addUint64(result.FeeOffset, prior)
		if err == nil {
			result.Position, err = addUint64(result.Position, result.Subsidy)
		}
		if err != nil {
			return nativeOrdFeeOriginBitcoinResult{}, err
		}
		dest = block.Transactions[0]
	}
	vout, offset, ok := mapStreamPosition(result.Position, dest.Outputs)
	if !ok {
		return nativeOrdFeeOriginBitcoinResult{}, fmt.Errorf("parent placement is outside claimed outputs")
	}
	result.Point = satlinePoint{TxID: dest.TxID, Vout: vout, Offset: offset, Height: block.Height, BlockHash: block.Hash, TxIndex: dest.Index}
	return result, nil
}

func ordFeeOriginControlledEvents(block blockView, yield func(map[string]recipeOrderedValue) error) error {
	return recipePlacementFlowControlledEvents(block, func(event map[string]recipeOrderedValue) error {
		if event["kind"].Text == "input" {
			input := block.Transactions[event["tx_index"].Uint].Inputs[event["input_index"].Uint]
			event["prev_txid"], event["prev_vout"] = rovText(input.PrevTxID), rovUint(uint64(input.PrevVout))
		}
		return yield(event)
	})
}

func ordFeeOriginFixture() blockView {
	first, second, target := inscriptionTestTx(nil, nil), inscriptionTestTx(nil), inscriptionTestTx(nil)
	first.Outputs, second.Outputs, target.Outputs = []outputView{{N: 0, ValueSats: 90}}, []outputView{{N: 0, ValueSats: 50}}, []outputView{{N: 0, ValueSats: 100}}
	block := inscriptionTestBlock(first, second, target)
	block.Transactions[0].Inputs = []inputView{{N: 0, Coinbase: true}}
	block.Transactions[0].Outputs = []outputView{{N: 0}, {N: 1, ValueSats: subsidyAtHeight(block.Height) + 15}, {N: 2, ValueSats: 10}}
	for ti := range block.Transactions {
		block.Transactions[ti].TxID = fmt.Sprintf("%064x", ti+1000)
		for vi := range block.Transactions[ti].Inputs {
			block.Transactions[ti].Inputs[vi].PrevTxID = fmt.Sprintf("%064x", ti*100+vi+1)
		}
	}
	return block
}

func TestNativeOrdFeeOriginBitcoinPublicBindingAndDisabledDefault(t *testing.T) {
	if nativeOrdFeeOriginBitcoinActive {
		t.Fatal("fee origin activated before coordinated receipt migration")
	}
	if err := nativeOrdFeeOriginBitcoinTemplate(); err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(nativeOrdFeeOriginBitcoinJSON)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil || d.Source != recipeBitcoinEventsSource || d.Storage != recipeTablesStorage || len(d.Lookups) != 1 || d.Lookups[0].Source != "bitcoin.input_value" {
		t.Fatal("public fee-origin source contract", err)
	}
	raw, _ := json.Marshal(map[string]json.RawMessage{"recipe": nativeOrdFeeOriginBitcoinJSON})
	if len(raw) >= 262144 {
		t.Fatal("fee-origin structured save exceeds existing limit", len(raw))
	}
	state := &recipePlacementFlowState{value: func(string) (uint64, error) { t.Fatal("disabled request read amounts"); return 0, nil }}
	if err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return ordFeeOriginControlledEvents(ordFeeOriginFixture(), yield)
	}, nil); err != nil || len(state.values) != 0 {
		t.Fatal("disabled public request produced state", err, len(state.values))
	}
}

func TestNativeOrdFeeOriginBitcoinFrozenDifferentialAndLazyErrors(t *testing.T) {
	missing := errors.New("original prevout unavailable")
	names := []string{"verified_no_reads", "fee", "fee_first", "unresolved_no_reads", "target_output_overflow", "prior_input_overflow", "prior_output_overflow", "missing_before_output_overflow", "outputs_exceed_inputs", "missing_later", "prefix_overflow", "origin_add_overflow", "subsidy_overflow", "empty_coinbase", "unclaimed_coinbase", "zero_subsidy", "halving_before", "halving_at", "wrapped_fee_offset", "callback_canceled", "target_out_of_range"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			block, target := ordFeeOriginFixture(), 3
			placement := inscriptionInitialPlacement{State: "fee_to_coinbase", Position: 105, OutputIndex: -1}
			amounts := map[[2]int]uint64{{1, 0}: 70, {1, 1}: 30, {2, 0}: 55}
			switch name {
			case "verified_no_reads":
				placement.State, placement.Position = "verified_reveal_output", 5
			case "fee_first":
				target, placement.Position = 1, 95
			case "unresolved_no_reads":
				placement.State, placement.Note = "unbound", "zero-value input"
			case "target_output_overflow":
				block.Transactions[3].Outputs = []outputView{{N: 0, ValueSats: math.MaxUint64}, {N: 1, ValueSats: 1}}
			case "prior_input_overflow":
				amounts[[2]int{1, 0}], amounts[[2]int{1, 1}] = math.MaxUint64, 1
			case "prior_output_overflow", "missing_before_output_overflow":
				block.Transactions[1].Outputs = []outputView{{N: 0, ValueSats: math.MaxUint64}, {N: 1, ValueSats: 1}}
			case "outputs_exceed_inputs":
				block.Transactions[1].Outputs[0].ValueSats = 101
			case "prefix_overflow":
				amounts[[2]int{1, 0}], amounts[[2]int{1, 1}], amounts[[2]int{2, 0}] = math.MaxUint64, 0, 51
				block.Transactions[1].Outputs[0].ValueSats = 0
			case "origin_add_overflow":
				placement.Position = math.MaxUint64
				amounts[[2]int{1, 0}] = 300
			case "subsidy_overflow":
				placement.Position = math.MaxUint64
				block.Transactions[3].Outputs[0].ValueSats = 0
				amounts[[2]int{1, 0}], amounts[[2]int{2, 0}] = 60, 50
			case "empty_coinbase":
				block.Transactions[0].Outputs = nil
			case "unclaimed_coinbase":
				block.Transactions[0].Outputs = []outputView{{N: 0, ValueSats: 1}}
			case "zero_subsidy":
				block.Height = 33 * 210000
				block.Transactions[0].Outputs = []outputView{{N: 0, ValueSats: 21}}
			case "halving_before":
				block.Height = 209999
				block.Transactions[0].Outputs = []outputView{{N: 0, ValueSats: subsidyAtHeight(block.Height) + 21}}
			case "halving_at":
				block.Height = 210000
				block.Transactions[0].Outputs = []outputView{{N: 0, ValueSats: subsidyAtHeight(block.Height) + 21}}
			case "wrapped_fee_offset":
				placement.Position = 0
			case "target_out_of_range":
				target = len(block.Transactions)
			}
			var reads []string
			value := func(tx, vin int) (uint64, error) {
				reads = append(reads, fmt.Sprintf("%d/%d", tx, vin))
				if name == "missing_before_output_overflow" && tx == 1 && vin == 0 || name == "missing_later" && tx == 2 {
					return 0, missing
				}
				if name == "callback_canceled" && tx == 2 {
					return 0, context.Canceled
				}
				v, ok := amounts[[2]int{tx, vin}]
				if !ok {
					return 0, fmt.Errorf("unrelated/target amount requested")
				}
				return v, nil
			}
			txid := strings.Repeat("a", 64)
			if target < len(block.Transactions) {
				txid = block.Transactions[target].TxID
			}
			p, request, err := nativeOrdFeeOriginBitcoinSpecialize(block.Height, block.Hash, len(block.Transactions), target, txid, placement)
			if err != nil {
				t.Fatal(err)
			}
			got, err := nativeOrdFeeOriginBitcoinRun(context.Background(), p, request, block, value, func(yield func(map[string]recipeOrderedValue) error) error {
				return ordFeeOriginControlledEvents(block, yield)
			})
			gotReads := append([]string(nil), reads...)
			reads = nil
			want, oldErr := ordFeeOriginFrozen(context.Background(), block, target, placement, value)
			text := func(e error) string {
				if e == nil {
					return ""
				}
				return e.Error()
			}
			if got != want || text(err) != text(oldErr) || !reflect.DeepEqual(gotReads, reads) || errors.Is(err, missing) != errors.Is(oldErr, missing) || errors.Is(err, context.Canceled) != errors.Is(oldErr, context.Canceled) {
				t.Fatalf("ordinary=%+v err=%v reads=%v; frozen=%+v err=%v reads=%v", got, err, gotReads, want, oldErr, reads)
			}
		})
	}
}

func TestNativeOrdFeeOriginBitcoinBindingCancellationAndOwnedRaw(t *testing.T) {
	ctx := context.Background()
	block := ordFeeOriginFixture()
	placement := inscriptionInitialPlacement{State: "verified_reveal_output", Position: 0, OutputIndex: 0}
	p, request, err := nativeOrdFeeOriginBitcoinSpecialize(block.Height, block.Hash, len(block.Transactions), 3, block.Transactions[3].TxID, placement)
	if err != nil {
		t.Fatal(err)
	}
	one := rovUint(1)
	p.ordered.Steps[0].Body = append(p.ordered.Steps[0].Body, recipeOrderedInstruction{Op: "let", Name: "unreviewed", Expr: recipeOrderedExpr{Literal: &one}})
	called := false
	if _, err := nativeOrdFeeOriginBitcoinRun(ctx, p, request, block, func(int, int) (uint64, error) { called = true; return 0, nil }, func(func(map[string]recipeOrderedValue) error) error { called = true; return nil }); err == nil || called {
		t.Fatal("mutated runtime reached source", err, called)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := nativeOrdFeeOriginBitcoinCandidate(canceled, block, 3, placement, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation priority", err)
	}
	if _, err := nativeOrdFeeOriginBitcoinCandidate(ctx, block, 3, placement, nil); err == nil {
		t.Fatal("rawless controlled facts accepted by native source")
	}
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	rawManifest, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest parcelMainnetEvidence
	if json.Unmarshal(rawManifest, &manifest) != nil {
		t.Fatal("manifest")
	}
	blocks := map[int64]blockView{}
	for _, ref := range manifest.Sources {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if err != nil || len(raw) != ref.Bytes || recipeStoreHash(raw) != ref.SHA256 {
			t.Fatal("raw fixture", err)
		}
		checked, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "bounded fee-origin transport", false)
		if err != nil || !integrityVerified(checked) {
			t.Fatal("raw integrity", err)
		}
		blocks[ref.Height] = checked
	}
	resolver := newSatlineResolver(&parcelReplayBackend079{blocks: blocks, through: 843701})
	resolver.ctx = ctx
	for _, selected := range []struct {
		height   int64
		tx       int
		position uint64
	}{{792435, 953, 0}, {843701, 1362, 546}} {
		rawBlock := blocks[selected.height]
		selectedTx := rawBlock.Transactions[selected.tx]
		placement, err := nativeOrdPlacementBitcoinCandidate(ctx, rawBlock, selected.tx, selectedTx.TxID+"i0", func(i int) (uint64, error) {
			input := selectedTx.Inputs[i]
			return resolver.prevoutValue(input.PrevTxID, input.PrevVout, rawBlock.Height)
		})
		if err != nil || placement.State != "verified_reveal_output" || placement.Position != selected.position {
			t.Fatal("upstream ordinary placement changed", placement, err)
		}
		want, oldErr := ordFeeOriginFrozen(ctx, rawBlock, selected.tx, placement, func(int, int) (uint64, error) { t.Fatal("verified branch read amount"); return 0, nil })
		mutated := rawBlock
		mutated.Transactions = append([]transactionView(nil), rawBlock.Transactions...)
		mutated.Transactions[0].Coinbase = false
		mutated.Transactions[0].Outputs = nil
		mutated.Transactions[selected.tx].Outputs = nil
		mutated.Transactions[selected.tx].TxID = strings.Repeat("0", 64)
		got, err := nativeOrdFeeOriginBitcoinCandidate(ctx, mutated, selected.tx, placement, func(int, int) (uint64, error) { t.Fatal("ordinary verified branch read amount"); return 0, nil })
		if err != nil || oldErr != nil || got != want {
			t.Fatal("owned raw initial origin", got, err, want, oldErr)
		}
		if _, err := nativeOrdFeeOriginBitcoinCandidate(ctx, rawBlock, len(rawBlock.Transactions), placement, nil); err == nil {
			t.Fatal("out-of-range raw target accepted")
		}
	}
}

func TestNativeOrdFeeOriginBitcoinPublicCleanupAndInputChunks(t *testing.T) {
	block := ordFeeOriginFixture()
	block.Transactions[1].Inputs = make([]inputView, 4097)
	for i := range block.Transactions[1].Inputs {
		block.Transactions[1].Inputs[i] = inputView{N: i, PrevTxID: fmt.Sprintf("%064x", 1000000+i)}
	}
	block.Transactions[1].Outputs[0].ValueSats = 4096
	placement := inscriptionInitialPlacement{State: "fee_to_coinbase", Position: 105, OutputIndex: -1}
	p, _, err := nativeOrdFeeOriginBitcoinSpecialize(block.Height, block.Hash, len(block.Transactions), 3, block.Transactions[3].TxID, placement)
	if err != nil {
		t.Fatal(err)
	}
	state := &recipePlacementFlowState{value: func(key string) (uint64, error) {
		position, err := parseTXIOPosition("input", key)
		if err != nil {
			return 0, err
		}
		if position.TxIndex == 1 {
			return 1, nil
		}
		if position.TxIndex == 2 && position.IOIndex == 0 {
			return 55, nil
		}
		return 0, fmt.Errorf("unexpected amount %s", key)
	}}
	if err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return ordFeeOriginControlledEvents(block, yield)
	}, nil); err != nil {
		t.Fatal(err)
	}
	if len(state.reads) != 4098 || len(state.values) != 1 {
		t.Fatal("chunked fee reads or temporary cleanup", len(state.reads), len(state.values))
	}
	row := state.values[recipeStateKey{"origins", outputCoordinate(0, 3, block.Height)}]
	if row.Kind != "object" || row.Object["prior_fees"].Uint != 6 || row.Object["position"].Uint != subsidyAtHeight(block.Height)+11 {
		t.Fatal("chunked ordinary fee result", row)
	}
}
