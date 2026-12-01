package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func recipeSameTransactionFlowProgram(t *testing.T) *recipeProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-same-transaction-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal("public relationship compilation", err)
	}
	document, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
	if err != nil || len(request) > recipeRegistryMaxRequest || d.Source != recipeBitcoinEventsSource || d.Storage != recipeTablesStorage || d.History != "ordered" || d.ExecutionProfile != recipeOrderedStreamingProfile || d.Flow == nil || len(d.Dependencies) != 0 || len(d.Lookups) != 0 || len(d.Tables) != 5 {
		t.Fatal("public relationship contract or admission changed", len(request), err)
	}
	return p
}

// This oracle comparison only covers authenticated canonical declarations.
// External query identifier normalization and absent-query behavior remain a
// separate compatibility codec; this public graph does not accept query facts.
func recipeSameTransactionFlowCompare(t *testing.T, block blockView, state *recipeCollectionsV2TestState) int {
	t.Helper()
	inventory, err := extractInscriptionOccurrences(block) // frozen policy oracle
	if err != nil {
		t.Fatal(err)
	}
	want := map[recipeStateKey]recipeOrderedValue{}
	policyCache := map[string]nativeOrdSameTransactionResult{}
	for _, occurrence := range inventory.Occurrences {
		tx := block.Transactions[occurrence.TxIndex]
		child := ordRecord{ID: occurrence.ID, TxID: occurrence.TxID, Index: int(occurrence.Index), Height: block.Height}
		ref := inscriptionCoordinate(uint32(occurrence.TxIndex), occurrence.Index, block.Height)
		for declarationIndex, rawParent := range occurrence.Envelope.Fields["03"] {
			decoded, err := hex.DecodeString(rawParent)
			if err != nil {
				t.Fatal(err)
			}
			parentID := decodeInscriptionReference(decoded)
			if parentID == "" {
				continue
			}
			_, parentIndex, err := inscriptionParts(parentID)
			if err != nil {
				t.Fatal(err)
			}
			cacheKey := occurrence.ID + ":" + parentID
			decision, present := policyCache[cacheKey]
			if !present {
				decision.State, decision.Reason = ordSameTransactionRelation079(child, tx, parentID)
				decision.Reference = ordParentReference
				policyCache[cacheKey] = decision
			}
			want[recipeStateKey{"relationships", ref + ":" + strconv.Itoa(declarationIndex)}] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
				"ref": rovText(ref), "id": rovText(occurrence.ID), "parent_id": rovText(parentID), "parent_index": rovUint(uint64(parentIndex)), "declaration_index": rovUint(uint64(declarationIndex)),
				"block": rovText(block.Hash), "height": rovUint(uint64(block.Height)), "txid": rovText(tx.TxID), "tx_index": rovUint(uint64(occurrence.TxIndex)), "reveal_index": rovUint(uint64(occurrence.Index)),
				"state": rovText(decision.State), "reason": rovText(decision.Reason), "reference": rovText(decision.Reference),
			}}
		}
	}
	got, diagnostics := map[recipeStateKey]recipeOrderedValue{}, map[string]recipeOrderedValue{}
	for key, row := range state.values {
		switch key.Table {
		case "relationships":
			got[key] = row
		case "diagnostics":
			diagnostics[key.Key] = row
		default:
			t.Fatal("transaction-local relationship staging survived", key)
		}
	}
	if !reflect.DeepEqual(got, want) {
		for key, row := range want {
			if !reflect.DeepEqual(got[key], row) {
				t.Fatalf("relationship %v differs: got=%+v want=%+v; total=%d/%d", key, got[key], row, len(got), len(want))
			}
		}
		t.Fatalf("relationship output set differs: got=%d want=%d", len(got), len(want))
	}
	if len(diagnostics) != len(inventory.Diagnostics) {
		t.Fatalf("diagnostic count changed: got=%d want=%d", len(diagnostics), len(inventory.Diagnostics))
	}
	for i, diagnostic := range inventory.Diagnostics {
		got := diagnostics[block.Hash+":"+strconv.Itoa(i)].Object
		if got["code"].Text != diagnostic.Code || got["tx_index"].Uint != uint64(diagnostic.TxIndex) || got["input_index"].Uint != uint64(diagnostic.InputIndex) || got["has_offset"].Bool != (diagnostic.ScriptOffset >= 0) || diagnostic.ScriptOffset >= 0 && got["offset"].Uint != uint64(diagnostic.ScriptOffset) {
			t.Fatalf("diagnostic %d differs: got=%+v want=%+v", i, got, diagnostic)
		}
	}
	return len(got)
}

func recipeSameTransactionParent(index uint32) []byte {
	raw := bytes.Repeat([]byte{0x22}, 32)
	if index == 0 {
		return raw
	}
	var suffix [4]byte
	binary.LittleEndian.PutUint32(suffix[:], index)
	n := len(suffix)
	for n > 1 && suffix[n-1] == 0 {
		n--
	}
	return append(raw, suffix[:n]...)
}

func TestRecipeOrdSameTransactionFlowCanonicalDifferential(t *testing.T) {
	p := recipeSameTransactionFlowProgram(t)
	plain := inscriptionTestScript(nil, []byte("body"))
	envelope := func(parent uint32, pointer bool) []byte {
		parts := [][]byte{{3}, recipeSameTransactionParent(parent)}
		if pointer {
			parts = append(parts, []byte{2}, []byte{0})
		}
		return inscriptionTestScript(parts...)
	}
	join := func(a, b []byte) []byte { return append(append([]byte{}, a...), b...) }
	for _, test := range []struct {
		name   string
		tx     transactionView
		height int64
	}{
		{"earlier", inscriptionTestTx(join(plain, envelope(0, false))), 792435},
		{"self", inscriptionTestTx(envelope(0, false)), 792435},
		{"later", inscriptionTestTx(join(envelope(1, false), plain)), 792435},
		{"parent_absent", inscriptionTestTx(envelope(3, false)), 792435},
		{"before_activation", inscriptionTestTx(join(plain, envelope(0, false))), firstMainnetInscriptionHeight - 1},
		{"activation", inscriptionTestTx(join(plain, envelope(0, false))), firstMainnetInscriptionHeight},
		{"different_inputs", inscriptionTestTx(plain, envelope(0, false)), 792435},
		{"parent_pointer", inscriptionTestTx(join(envelope(1, true), envelope(0, false))), 792435},
		{"child_pointer", inscriptionTestTx(join(plain, envelope(0, true))), 792435},
		{"later_input", inscriptionTestTx([]byte{0x51}, join(plain, envelope(0, false))), 792435},
		{"other_transaction", inscriptionTestTx(inscriptionTestScript([]byte{3}, bytes.Repeat([]byte{0x44}, 32))), 792435},
		{"duplicate_invalid_and_nonminimal", inscriptionTestTx(join(plain, inscriptionTestScript([]byte{3}, []byte{1}, []byte{3}, recipeSameTransactionParent(0), []byte{3}, append(recipeSameTransactionParent(0), 0), []byte{3}, recipeSameTransactionParent(0), []byte{3}, append(recipeSameTransactionParent(0), 0, 0, 0, 0)))), 792435},
		{"malformed_suffix", inscriptionTestTx(append(join(plain, envelope(0, false)), 0x4c)), 792435},
		{"aborted_then_valid", inscriptionTestTx(join([]byte{0, 99, 3, 'o', 'r', 'd', 0xac}, envelope(0, false))), 792435},
		{"unterminated", inscriptionTestTx(join(plain, []byte{0, 99, 3, 'o', 'r', 'd'})), 792435},
	} {
		t.Run(test.name, func(t *testing.T) {
			block := inscriptionTestBlock(test.tx)
			block.Height = test.height
			state := &recipeCollectionsV2TestState{}
			err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			recipeSameTransactionFlowCompare(t, block, state)
		})
	}
}

func TestRecipeOrdSameTransactionFlowChunkBoundariesAndReset(t *testing.T) {
	p := recipeSameTransactionFlowProgram(t)
	plain := inscriptionTestScript()
	manyEnvelopes := bytes.Repeat(plain, 4097)
	manyEnvelopes = append(manyEnvelopes, inscriptionTestScript([]byte{3}, recipeSameTransactionParent(4096))...)
	manyParents := make([][]byte, 0, 4097*2)
	for i := 0; i < 4097; i++ {
		manyParents = append(manyParents, []byte{3}, recipeSameTransactionParent(0))
	}
	first := inscriptionTestTx(manyEnvelopes)
	empty := inscriptionTestTx([]byte{0x51})
	empty.TxID = strings.Repeat("4", 64)
	last := inscriptionTestTx(inscriptionTestScript(manyParents...))
	block := inscriptionTestBlock(first, empty, last)
	state := &recipeCollectionsV2TestState{}
	if err := recipeOrderedExecuteStateStream(context.Background(), *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipePlacementFlowControlledEvents(block, yield)
	}, nil); err != nil {
		t.Fatal(err)
	}
	if rows := recipeSameTransactionFlowCompare(t, block, state); rows != 4098 {
		t.Fatal("chunk boundary output changed", rows)
	}
}

func TestRecipeOrdSameTransactionFlowFailureAbortsStagedRows(t *testing.T) {
	p := recipeSameTransactionFlowProgram(t)
	first := inscriptionTestTx(inscriptionTestScript([]byte{3}, recipeSameTransactionParent(0)))
	for _, name := range []string{"canceled_after_prior_result", "late_source_failure", "witness_limit"} {
		t.Run(name, func(t *testing.T) {
			second := inscriptionTestTx(inscriptionTestScript([]byte{3}, recipeSameTransactionParent(0)))
			second.TxID = strings.Repeat("5", 64)
			if name == "witness_limit" {
				second.Inputs[0].Witness = []string{strings.Repeat("00", 4_000_001)}
			}
			block := inscriptionTestBlock(first, second)
			state := &recipeCollectionsV2TestState{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			late := errors.New("late source failure")
			err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, func(event map[string]recipeOrderedValue) error {
					if event["tx_index"].Uint == 2 && event["kind"].Text == "tx_end" {
						if name == "late_source_failure" {
							return late
						}
						if name == "canceled_after_prior_result" {
							cancel()
						}
					}
					return yield(event)
				})
			}, nil)
			if err == nil || !state.aborted || len(state.values) != 0 {
				t.Fatal("failed block retained relationship authority", err, state.aborted, len(state.values))
			}
			if name == "witness_limit" && !strings.Contains(err.Error(), "inventory_witness_bytes_limit") || name == "late_source_failure" && !errors.Is(err, late) || name == "canceled_after_prior_result" && !errors.Is(err, context.Canceled) {
				t.Fatal("unexpected failure", err)
			}
		})
	}
}

func TestRecipeOrdSameTransactionFlowOwnedMainnetDeclarations(t *testing.T) {
	p := recipeSameTransactionFlowProgram(t)
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	blocks := []blockView{block}
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	raw, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest parcelMainnetEvidence
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, ref := range manifest.Sources {
		if ref.Height != 843701 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if err != nil || len(raw) != ref.Bytes || recipeStoreHash(raw) != ref.SHA256 {
			t.Fatal("bounded raw source changed", err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "ordinary same-transaction declarations", false)
		if err != nil || !integrityVerified(block) {
			t.Fatal("bounded raw block integrity", err)
		}
		blocks = append(blocks, block)
	}
	if len(blocks) != 2 {
		t.Fatal("positive mainnet declaration fixture missing")
	}
	rows := 0
	for _, block := range blocks {
		state := &recipeCollectionsV2TestState{}
		if err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsFromBlock(ctx, block, yield)
		}, nil); err != nil {
			t.Fatal(err)
		}
		count := recipeSameTransactionFlowCompare(t, block, state)
		rows += count
		t.Logf("height=%d canonical declarations=%d; exact statuses/reasons/reference, raw ownership, no full-chain proof", block.Height, count)
		if block.Height == 843701 {
			// Admit this exact authentic block as a bounded local selection. This
			// exercises native table publication, not historical consensus replay.
			block.Verification.HeaderChainMatch = true
			d := p.definition
			d.Origin = block.Height
			persisted, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			generation, err := openRecipeTablesGeneration(t.TempDir(), persisted)
			if err != nil {
				t.Fatal(err)
			}
			if err = generation.create(ctx); err != nil {
				t.Fatal(err)
			}
			denied := errors.New("publication refused")
			if err = generation.apply(ctx, block, func(func() error) error { return denied }); !errors.Is(err, denied) {
				t.Fatal("publication guard ignored", err)
			}
			if _, point, err := generation.snapshot(ctx); err != nil || point.Commitment != "" {
				t.Fatal("denied run published relationship rows", point, err)
			}
			if err = generation.apply(ctx, block, orderedGenerationTestGuard); err != nil {
				t.Fatal(err)
			}
			_, before, err := generation.snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			generation, err = openRecipeTablesGeneration(generation.root, persisted)
			if err != nil {
				t.Fatal(err)
			}
			_, reopened, err := generation.snapshot(ctx)
			if err != nil || reopened.Root != before.Root || reopened.Commitment != before.Commitment || reopened.Entries != uint64(len(state.values)) {
				t.Fatal("relationship reopen changed checkpoint", reopened, before, err)
			}
			read := newRecipeTablesEdit(ctx, generation.profileRoot, reopened.Root, d.Tables)
			for key, want := range state.values {
				got, err := read.ReadOrdered(ctx, key)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("persisted relationship/diagnostic changed", key, got, want, err)
				}
			}
			read.AbortOrdered()
			if err = generation.reconcile(ctx, block.Height-1, func(context.Context, int64) (string, error) { return "", nil }, orderedGenerationTestGuard); err != nil {
				t.Fatal(err)
			}
			if _, point, err := generation.snapshot(ctx); err != nil || point.Commitment != "" || point.Entries != 0 {
				t.Fatal("disconnected relationship checkpoint remained active", point, err)
			}
		}
	}
	if rows == 0 {
		t.Fatal("real fixture comparison was vacuous")
	}
	missing := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript()))
	state := &recipeCollectionsV2TestState{}
	if err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsFromBlock(ctx, missing, yield)
	}, nil); err == nil || !state.aborted {
		t.Fatal("decoded-only data supplied raw ownership", err)
	}
	t.Logf("public program=%s", p.semanticHash())
}

func TestRecipeOrdSameTransactionFlowAdmissionLimitsRemainOrdinary(t *testing.T) {
	p := recipeSameTransactionFlowProgram(t)
	encoded, err := json.Marshal(p.ordered)
	if err != nil {
		t.Fatal(err)
	}
	for _, bound := range []struct {
		name string
		max  int
	}{{"inventory_witness_bytes_limit", 4_000_000}, {"inventory_payload_items_limit", 250_000}, {"inventory_occurrence_limit", 100_000}} {
		if !bytes.Contains(encoded, []byte(bound.name)) || !bytes.Contains(encoded, []byte(fmt.Sprintf(`"uint":"%d"`, bound.max))) {
			t.Fatal("native inventory admission bound lost", bound)
		}
	}
}
