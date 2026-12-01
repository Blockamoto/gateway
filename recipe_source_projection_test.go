package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
)

func recipeProjectionFixture() blockView {
	coinbase := utxoFixtureCoinbase(990001, 50)
	spend := utxoFixtureSpend(990002, []inputView{
		{PrevTxID: testID(990003), N: 0, Witness: []string{"abcd", "01ff"}, ScriptSig: "01ab", Sequence: 7},
		{PrevTxID: testID(990004), N: 1, Witness: []string{"abcd", "01ff"}, ScriptSig: "01ab", Sequence: 8},
	}, 20, 29)
	return utxoFixtureBlock(1, testID(990000), coinbase, spend)
}

func TestRecipeSourceProjectionFieldsAndProgramIdentity(t *testing.T) {
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{
		{Op: "if", Expr: roCall("present", recipeOrderedExpr{Field: "witness"}), Body: []recipeOrderedInstruction{{Op: "let", Name: "x", Expr: recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"x": {Field: "height"}}}}}, Else: []recipeOrderedInstruction{{Op: "put", Key: recipeOrderedExpr{Field: "txid"}, Expr: recipeOrderedExpr{Field: "block"}}}},
	}}}}
	before, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	fields := recipeBitcoinEventsProjection(program, "kind", "sequence")
	want := recipeEventProjection{"witness": true, "height": true, "txid": true, "block": true, "kind": true, "sequence": true}
	if !reflect.DeepEqual(fields, want) {
		t.Fatal("static fields/adapter union lost a nested expression", fields)
	}
	after, err := json.Marshal(program)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("private projection changed admitted program identity", err)
	}
}

func TestRecipeSourceProjectionExactEventsAndRetainedOwnership(t *testing.T) {
	block := recipeProjectionFixture()
	ctx := context.Background()
	var full []map[string]recipeOrderedValue
	if err := recipeBitcoinEventsWalk(ctx, block, func(event map[string]recipeOrderedValue) error { full = append(full, event); return nil }); err != nil {
		t.Fatal(err)
	}
	for _, projection := range []recipeEventProjection{nil, {}, {"witness": true, "sequence": true}, {"kind": true, "txid": true, "tx_index": true, "script": true, "script_sig": true, "witness": true}} {
		var kept []map[string]recipeOrderedValue
		var snapshots [][]byte
		err := recipeBitcoinEventsWalkProjected(ctx, block, projection, func(event map[string]recipeOrderedValue) error {
			want := map[string]recipeOrderedValue{}
			for name, value := range full[len(kept)] {
				if projection.has(name) {
					want[name] = value
				}
			}
			if !reflect.DeepEqual(event, want) {
				t.Fatalf("projected event %d differs from full subset: %+v / %+v", len(kept), event, want)
			}
			raw, err := json.Marshal(event)
			kept, snapshots = append(kept, event), append(snapshots, raw)
			return err
		})
		if err != nil || len(kept) != len(full) {
			t.Fatal("projection changed event count/order", len(kept), len(full), err)
		}
		for i, event := range kept {
			raw, err := json.Marshal(event)
			if err != nil || !bytes.Equal(raw, snapshots[i]) {
				t.Fatal("later projected event mutated retained snapshot", i, err)
			}
		}
		if projection.has("witness") {
			kept[6]["witness"].List[0].Bytes[0] = 0
			if kept[7]["witness"].List[0].Bytes[0] != 0xab || full[6]["witness"].List[0].Bytes[0] != 0xab {
				t.Fatal("projected inputs share mutable witness backing")
			}
		}
		kept[0]["invented"] = rovBool(true)
		if _, found := kept[1]["invented"]; found {
			t.Fatal("projected events share mutable maps")
		}
	}
}

func TestRecipeSourceProjectionRetainsOmittedFieldValidation(t *testing.T) {
	for name, mutate := range map[string]func(*blockView){
		"script_sig":        func(b *blockView) { b.Transactions[1].Inputs[0].ScriptSig = "zz" },
		"witness":           func(b *blockView) { b.Transactions[1].Inputs[0].Witness[0] = "0" },
		"output_script":     func(b *blockView) { b.Transactions[1].Outputs[0].ScriptPubKey = "zz" },
		"input_order":       func(b *blockView) { b.Transactions[1].Inputs[0].N = 2 },
		"transaction_order": func(b *blockView) { b.Transactions[1].Index = 3 },
		"previous_identity": func(b *blockView) { b.Transactions[1].Inputs[0].PrevTxID = "invented" },
	} {
		t.Run(name, func(t *testing.T) {
			block := recipeProjectionFixture()
			mutate(&block)
			counts := [2]int{}
			errs := [2]error{}
			for i, projection := range []recipeEventProjection{nil, {}} {
				errs[i] = recipeBitcoinEventsWalkProjected(context.Background(), block, projection, func(map[string]recipeOrderedValue) error { counts[i]++; return nil })
			}
			if errs[0] == nil || errs[1] == nil || errs[0].Error() != errs[1].Error() || counts[0] != counts[1] {
				t.Fatal("omitting a field changed source validation/failure order", errs, counts)
			}
		})
	}
	stop := errors.New("sink stopped")
	for _, projection := range []recipeEventProjection{nil, {}} {
		count := 0
		err := recipeBitcoinEventsWalkProjected(context.Background(), recipeProjectionFixture(), projection, func(map[string]recipeOrderedValue) error { count++; return stop })
		if !errors.Is(err, stop) || count != 1 {
			t.Fatal("projection ignored sink failure", count, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		observed := &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 5}
		err = recipeBitcoinEventsWalkProjected(observed, recipeProjectionFixture(), projection, func(map[string]recipeOrderedValue) error { return nil })
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatal("projection ignored cancellation", err)
		}
	}
}

func TestRecipeSourceProjectionRealInventoryWorkAndIdentity(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("docs/bitmap-evidence/genesis-block.raw")
	if err != nil {
		t.Fatal(err)
	}
	block, err := recipeVerifiedParse(ctx, 792435, "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c", raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := nativeInventoryBitcoinRecipe()
	if err != nil {
		t.Fatal(err)
	}
	identity := p.semanticHash()
	projection := recipeBitcoinEventsProjection(*p.ordered, "kind", "coinbase", "tx_index", "input_index")
	full, fullStats, err := recipeInventoryMeasure(ctx, p, block)
	if err != nil {
		t.Fatal(err)
	}
	projected, projectedStats, err := recipeInventoryMeasure(ctx, p, block, projection)
	if err != nil || !reflect.DeepEqual(projectedStats, fullStats) || inscriptionInventoryDigest(projected) != inscriptionInventoryDigest(full) || p.semanticHash() != identity {
		t.Fatal("projection changed complete inventory, work, or admitted identity", projectedStats, fullStats, err)
	}
	if len(projection) != 9 || len(projected.Occurrences) != 877 || len(projected.Diagnostics) != 4016 {
		t.Fatal("real projection coverage changed", len(projection), len(projected.Occurrences), len(projected.Diagnostics))
	}
}
