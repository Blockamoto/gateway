package main

import (
	"context"
	"encoding/hex"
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

// The public definition is compiled normally. This state is a test injection
// of Bitcoin amount facts, not a substitute for the production point lookup's
// selected-header, creation-anchor and imported-evidence admission checks.
type recipePlacementFlowState struct {
	recipeCollectionsV2TestState
	value func(string) (uint64, error)
	reads []string
}

func (s *recipePlacementFlowState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if key.Table != "input_values" {
		return s.recipeCollectionsV2TestState.ReadOrdered(ctx, key)
	}
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	s.reads = append(s.reads, key.Key)
	v, err := s.value(key.Key)
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"value": rovUint(v)}}, err
}

func recipePlacementFlowProgram(t *testing.T) *recipeProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-provenance-placement-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]json.RawMessage{"recipe": raw})
	if err != nil || len(request) >= 262144 {
		t.Fatal("structured public placement save exceeds existing request limit", len(request), err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal("public placement definition failed ordinary compilation", err)
	}
	lookup := recipeInputValueLookupBinding()
	lookup.Name = "input_values"
	if d.Source != recipeBitcoinEventsSource || d.Storage != recipeTablesStorage || d.History != "ordered" || d.ExecutionProfile != recipeOrderedStreamingProfile || d.Flow == nil || len(d.Lookups) != 1 || d.Lookups[0] != lookup {
		t.Fatal("public placement source/state/lookup contract changed")
	}
	return p
}

// Deliberately controlled source events isolate policy and transaction-local
// storage; they do not establish raw ownership or Bitcoin consensus validity.
func recipePlacementFlowControlledEvents(block blockView, sink func(map[string]recipeOrderedValue) error) error {
	for ti, tx := range block.Transactions {
		event := map[string]recipeOrderedValue{
			"kind": rovText("tx_begin"), "block": rovText(block.Hash), "height": rovUint(uint64(block.Height)),
			"txid": rovText(tx.TxID), "wtxid": rovText(tx.WTxID), "tx_index": rovUint(uint64(ti)), "coinbase": rovBool(tx.Coinbase),
			"input_count": rovUint(uint64(len(tx.Inputs))), "output_count": rovUint(uint64(len(tx.Outputs))),
		}
		if err := sink(event); err != nil {
			return err
		}
		for vin, input := range tx.Inputs {
			items := []recipeOrderedValue{}
			for _, item := range input.Witness {
				raw, err := hex.DecodeString(item)
				if err != nil {
					return err
				}
				items = append(items, rovBytes(raw))
			}
			event["kind"], event["input_index"], event["witness"] = rovText("input"), rovUint(uint64(vin)), recipeOrderedValue{Kind: "list", List: items}
			if err := sink(event); err != nil {
				return err
			}
		}
		event["kind"] = rovText("outputs_begin")
		if err := sink(event); err != nil {
			return err
		}
		for vout, output := range tx.Outputs {
			event["kind"], event["vout"], event["value"] = rovText("output"), rovUint(uint64(vout)), rovUint(output.ValueSats)
			if err := sink(event); err != nil {
				return err
			}
		}
		event["kind"] = rovText("tx_end")
		if err := sink(event); err != nil {
			return err
		}
	}
	return nil
}

func recipePlacementFlowCompare(t *testing.T, block blockView, state *recipePlacementFlowState, selected map[int]bool) {
	t.Helper()
	inventory, err := extractInscriptionOccurrences(block) // frozen policy oracle
	if err != nil {
		t.Fatal(err)
	}
	wantRows := map[recipeStateKey]recipeOrderedValue{}
	var wantReads []string
	for _, occurrence := range inventory.Occurrences {
		if selected != nil && !selected[occurrence.TxIndex] {
			continue
		}
		tx := block.Transactions[occurrence.TxIndex]
		want, err := deriveOrdProvenancePlacement(context.Background(), tx, occurrence.Envelope, func(i int) (uint64, error) {
			key := inputCoordinate(i, tx.Index, block.Height)
			wantReads = append(wantReads, key)
			return state.value(key)
		})
		if err != nil {
			t.Fatal("frozen placement failed", err)
		}
		ref := inscriptionCoordinate(uint32(occurrence.TxIndex), occurrence.Index, block.Height)
		out := uint64(0)
		if want.OutputIndex >= 0 {
			out = uint64(want.OutputIndex)
		}
		wantRows[recipeStateKey{"placements", ref}] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
			"ref": rovText(ref), "id": rovText(occurrence.ID), "block": rovText(block.Hash), "height": rovUint(uint64(block.Height)),
			"txid": rovText(tx.TxID), "tx_index": rovUint(uint64(tx.Index)), "reveal_index": rovUint(uint64(occurrence.Index)), "input_index": rovUint(uint64(occurrence.InputIndex)),
			"state": rovText(want.State), "note": rovText(want.Note), "position": rovUint(want.Position), "has_output": rovBool(want.OutputIndex >= 0), "output_index": rovUint(out), "offset": rovUint(want.Offset),
		}}
	}
	gotRows := map[recipeStateKey]recipeOrderedValue{}
	for key, value := range state.values {
		switch key.Table {
		case "placements":
			gotRows[key] = value
		case "diagnostics":
		default:
			t.Fatal("transaction-local staging row survived", key)
		}
	}
	if !reflect.DeepEqual(gotRows, wantRows) || !reflect.DeepEqual(state.reads, wantReads) {
		t.Fatalf("public placement differs: rows=%+v want=%+v reads=%v want=%v", gotRows, wantRows, state.reads, wantReads)
	}
}

func TestRecipeOrdPlacementFlowPublicDifferentialAndLazyReads(t *testing.T) {
	p := recipePlacementFlowProgram(t)
	plain := inscriptionTestScript(nil, []byte("body"))
	pointer := func(n byte) []byte { return inscriptionTestScript([]byte{2}, []byte{n}, nil, []byte("body")) }
	for _, test := range []struct {
		name    string
		script  []byte
		values  []uint64
		outputs []uint64
		failAt  int
	}{
		{"default_later", plain, []uint64{30, 20, 50}, []uint64{40, 60}, -1},
		{"boundary", plain, []uint64{20, 20, 60}, []uint64{40, 60}, -1},
		{"fee_boundary", plain, []uint64{60, 40, 10}, []uint64{40, 60}, -1},
		{"fee_after", plain, []uint64{60, 50, 10}, []uint64{40, 60}, -1},
		{"no_outputs", plain, []uint64{1, 1, 10}, nil, -1},
		{"zero_outputs", pointer(0), []uint64{30, 20, 50}, []uint64{0, 100}, 0},
		{"own_zero", plain, []uint64{30, 20, 0}, []uint64{40, 60}, 0},
		{"unrecognized_even", inscriptionTestScript([]byte{4}, []byte{1}, nil), nil, []uint64{100}, 2},
		{"pointer_zero", pointer(0), []uint64{30, 20, 50}, []uint64{40, 60}, 0},
		{"pointer_boundary", pointer(40), []uint64{30, 20, 50}, []uint64{40, 60}, 0},
		{"pointer_last", pointer(99), []uint64{30, 20, 50}, []uint64{40, 60}, 0},
		{"pointer_at_total_fallback", pointer(100), []uint64{30, 20, 50}, []uint64{40, 60}, -1},
		{"pointer_past_total_fallback", pointer(255), []uint64{30, 20, 50}, []uint64{40, 60}, -1},
		{"duplicate_and_incomplete", inscriptionTestScript([]byte{1}, []byte("a"), []byte{1}, []byte("b"), []byte{3}), []uint64{30, 20, 50}, []uint64{40, 60}, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx := inscriptionTestTx(nil, nil, test.script)
			for i, value := range test.outputs {
				tx.Outputs = append(tx.Outputs, outputView{N: i, ValueSats: value})
			}
			block := inscriptionTestBlock(tx)
			state := &recipePlacementFlowState{value: func(key string) (uint64, error) {
				position, err := parseTXIOPosition("input", key)
				if err != nil || position.Height != block.Height || position.TxIndex != 1 || position.IOIndex == test.failAt || position.IOIndex >= len(test.values) {
					return 0, fmt.Errorf("unexpected amount read %s", key)
				}
				return test.values[position.IOIndex], nil
			}}
			err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			recipePlacementFlowCompare(t, block, state, nil)
		})
	}
}

func TestRecipeOrdPlacementFlowTransactionResetAndChunkBoundaries(t *testing.T) {
	p := recipePlacementFlowProgram(t)
	plain := inscriptionTestScript(nil, []byte("body"))
	first := inscriptionTestTx(append(append([]byte{}, plain...), plain...))
	first.Outputs = []outputView{{N: 0, ValueSats: 10}}
	empty := inscriptionTestTx([]byte{0x51})
	empty.TxID, empty.Outputs = strings.Repeat("4", 64), []outputView{{N: 0, ValueSats: 20}}
	last := inscriptionTestTx()
	last.TxID = strings.Repeat("5", 64)
	for i := 0; i <= 4096; i++ {
		last.Inputs = append(last.Inputs, inputView{N: i})
		last.Outputs = append(last.Outputs, outputView{N: i, ValueSats: 1})
	}
	last.Inputs[4096].Witness = ordWitness050(plain)
	block := inscriptionTestBlock(first, empty, last)
	state := &recipePlacementFlowState{value: func(string) (uint64, error) { return 1, nil }}
	if err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipePlacementFlowControlledEvents(block, yield)
	}, nil); err != nil {
		t.Fatal(err)
	}
	recipePlacementFlowCompare(t, block, state, nil)
}

func TestRecipeOrdPlacementFlowFailureAbortsStagedRows(t *testing.T) {
	p := recipePlacementFlowProgram(t)
	missing := errors.New("checked amount evidence unavailable")
	plain := inscriptionTestScript(nil, []byte("body"))
	for _, name := range []string{"missing_amount", "output_overflow", "input_overflow", "cancel"} {
		t.Run(name, func(t *testing.T) {
			tx := inscriptionTestTx(nil, nil, plain)
			tx.Outputs = []outputView{{N: 0, ValueSats: 100}}
			if name == "output_overflow" {
				tx.Outputs = []outputView{{N: 0, ValueSats: math.MaxUint64}, {N: 1, ValueSats: 1}}
			}
			first := inscriptionTestTx(plain)
			first.TxID, first.Outputs = strings.Repeat("4", 64), []outputView{{N: 0, ValueSats: 10}}
			block := inscriptionTestBlock(first, tx)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			state := &recipePlacementFlowState{value: func(key string) (uint64, error) {
				position, _ := parseTXIOPosition("input", key)
				if name == "missing_amount" && position.IOIndex == 1 {
					return 0, missing
				}
				if name == "input_overflow" && position.IOIndex == 0 {
					return math.MaxUint64, nil
				}
				return 1, nil
			}}
			err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, func(event map[string]recipeOrderedValue) error {
					if name == "cancel" && event["kind"].Text == "tx_end" && event["tx_index"].Uint == 2 {
						cancel()
					}
					return yield(event)
				})
			}, nil)
			if err == nil || !state.aborted || len(state.values) != 0 {
				t.Fatal("failed block retained staged/public rows", err, state.aborted, len(state.values))
			}
		})
	}
}

func TestRecipeOrdPlacementFlowBoundedMainnetFacts(t *testing.T) {
	p := recipePlacementFlowProgram(t)
	ctx := context.Background()
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	raw, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest parcelMainnetEvidence
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	blocks := map[int64]blockView{}
	for _, ref := range manifest.Sources {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if err != nil || len(raw) != ref.Bytes || recipeStoreHash(raw) != ref.SHA256 {
			t.Fatal("bounded raw source changed", ref.Height, err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "bounded public placement evidence", false)
		if err != nil || !integrityVerified(block) {
			t.Fatal("bounded block integrity", ref.Height, err)
		}
		blocks[ref.Height] = block
	}
	resolver := newSatlineResolver(&parcelReplayBackend079{blocks: blocks, through: 843701})
	resolver.ctx = ctx
	for _, selected := range []struct {
		height int64
		tx     int
	}{{792435, 953}, {843701, 1362}} {
		block := blocks[selected.height]
		source, err := recipeOrderedSourceFromBlock(ctx, block)
		if err != nil {
			t.Fatal(err)
		}
		state := &recipePlacementFlowState{value: func(key string) (uint64, error) {
			position, err := parseTXIOPosition("input", key)
			if err != nil || position.Height != block.Height || position.TxIndex != selected.tx || position.IOIndex >= len(block.Transactions[selected.tx].Inputs) {
				return 0, fmt.Errorf("amount outside bounded selection: %s", key)
			}
			input := block.Transactions[selected.tx].Inputs[position.IOIndex]
			return resolver.prevoutValue(input.PrevTxID, input.PrevVout, block.Height)
		}}
		// Authenticated raw Bitcoin events only: no host inventory is injected.
		// All tx_begin controls remain, while other events are deliberately scoped
		// to the selected transaction. This is not a full-block/prefix receipt.
		err = recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalk(ctx, source.block, func(event map[string]recipeOrderedValue) error {
				if event["kind"].Text == "tx_begin" || int(event["tx_index"].Uint) == selected.tx {
					return yield(event)
				}
				return nil
			})
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		recipePlacementFlowCompare(t, block, state, map[int]bool{selected.tx: true})
		t.Logf("public Bitcoin-source placement matched bounded mainnet %d/%d, %d lazy amount reads; no full-prefix publication", selected.height, selected.tx, len(state.reads))
	}
}
