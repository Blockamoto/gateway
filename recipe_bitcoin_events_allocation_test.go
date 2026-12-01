package main

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestRecipeBitcoinEventsRetainedEventOwnership(t *testing.T) {
	ctx := context.Background()
	coinbase := utxoFixtureCoinbase(990001, 50)
	spend := utxoFixtureSpend(990002, []inputView{
		{PrevTxID: testID(990003), N: 0, Witness: []string{"abcd", "01ff"}, ScriptSig: "01ab", Sequence: 7},
		{PrevTxID: testID(990004), N: 1, Witness: []string{"abcd", "01ff"}, ScriptSig: "01ab", Sequence: 8},
	}, 20, 29)
	block := utxoFixtureBlock(1, testID(990000), coinbase, spend)
	var events []map[string]recipeOrderedValue
	var encoded [][]byte
	if err := recipeBitcoinEventsWalk(ctx, block, func(event map[string]recipeOrderedValue) error {
		raw, err := json.Marshal(event)
		events = append(events, event)
		encoded = append(encoded, raw)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{"tx_begin", "input", "outputs_begin", "output", "tx_end", "tx_begin", "input", "input", "outputs_begin", "output", "output", "tx_end"}
	if len(events) != len(wantKinds) {
		t.Fatal("event count", len(events))
	}
	for i, event := range events {
		raw, err := json.Marshal(event)
		if err != nil || event["kind"].Text != wantKinds[i] || !bytes.Equal(raw, encoded[i]) {
			t.Fatal("later events changed a retained event", i, err)
		}
	}
	// The existing ordered source keeps its fields and ordering. The only
	// extra event in the Bitcoin adapter is the explicit coinbase input.
	at := 0
	if err := recipeVerifiedWalk(ctx, block, func(event map[string]recipeOrderedValue) error {
		if at == 1 {
			at++
		}
		for name, value := range event {
			if !reflect.DeepEqual(events[at][name], value) {
				t.Fatalf("old source field changed: event %d %s", at, name)
			}
		}
		if _, ok := event["witness"]; ok {
			t.Fatal("new fields leaked to old source")
		}
		at++
		return nil
	}); err != nil || at != len(events) {
		t.Fatal("old source order", at, err)
	}
	events[0]["height"] = rovUint(999)
	events[6]["witness"].List[0].Bytes[0] = 0
	if events[1]["height"].Uint != 1 || events[7]["witness"].List[0].Bytes[0] != 0xab {
		t.Fatal("distinct events share mutable maps or witness bytes")
	}
	at = 0
	if err := recipeBitcoinEventsWalk(ctx, block, func(event map[string]recipeOrderedValue) error {
		raw, err := json.Marshal(event)
		if !bytes.Equal(raw, encoded[at]) {
			t.Fatal("retained event mutation changed source", at)
		}
		at++
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
