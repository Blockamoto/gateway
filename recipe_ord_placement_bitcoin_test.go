package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativeOrdPlacementBitcoinBindingAndNormalization(t *testing.T) {
	if nativeOrdPlacementBitcoinActive {
		t.Fatal("placement activated before coordinated receipt migration")
	}
	if err := nativeOrdPlacementBitcoinTemplate(); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 64) + "i2"
	p, canonical, err := nativeOrdPlacementBitcoinSpecialize(id, 792435, strings.Repeat("b", 64), 4)
	if err != nil {
		t.Fatal(err)
	}
	_, normalized, err := nativeOrdPlacementBitcoinSpecialize("\u2003 "+strings.Repeat("A", 64)+"I0002\t", 792435, strings.Repeat("b", 64), 4)
	if err != nil || normalized != canonical || normalized.digest() != canonical.digest() {
		t.Fatal("explicit legacy identity codec did not canonicalize request", canonical, normalized, err)
	}
	for _, bad := range []string{"", strings.Repeat("a", 64) + "i-1", strings.Repeat("a", 64) + "i4294967296", strings.Repeat("g", 64) + "i2"} {
		if _, _, err := nativeOrdPlacementBitcoinSpecialize(bad, 792435, strings.Repeat("b", 64), 4); err == nil {
			t.Fatal("invalid identity accepted", bad)
		}
	}
	changed := canonical
	changed.CanonicalID = strings.Repeat("a", 64) + "i3"
	if changed.digest() == canonical.digest() {
		t.Fatal("target change did not change request digest")
	}
	called := false
	_, err = nativeOrdPlacementBitcoinRun(context.Background(), p, changed, 1, func(int) (uint64, error) { called = true; return 1, nil }, func(func(map[string]recipeOrderedValue) error) error { called = true; return nil })
	if err == nil || called {
		t.Fatal("specialized program accepted a different caller identity", err, called)
	}
	changed = canonical
	changed.BlockHash = strings.Repeat("c", 64)
	if changed.digest() == canonical.digest() {
		t.Fatal("selected block change did not change request digest")
	}
	leaf, uses := 0, 0
	for _, node := range p.definition.Flow.Nodes {
		if node.ID == "placement_target_literal" {
			leaf++
			var literal recipeOrderedValue
			if json.Unmarshal(node.Literal, &literal) != nil || literal.Kind != "text" || literal.Text != id {
				t.Fatal("specialized graph target not visible", node)
			}
		}
	}
	for _, edge := range p.definition.Flow.Edges {
		if edge.From == "placement_target_literal" {
			uses++
		}
	}
	if leaf != 1 || uses != 1 {
		t.Fatal("selector was shared with unrelated literals", leaf, uses)
	}
	// Changing the AST alone still fails the normal public graph/AST check.
	d := p.definition
	program, _ := parseOrderedRecipeProgram(d.Ordered, false, d.ExecutionProfile)
	program.Steps[0].Body[0].Expr.Literal.Text = ""
	d.Ordered, _ = recipeOrderedProgramJSON(program)
	if _, err := compileRecipe(d); err == nil {
		t.Fatal("selection AST drift bypassed ordinary graph verification")
	}
}

func TestNativeOrdPlacementBitcoinRequestedOccurrenceIsLazy(t *testing.T) {
	plain := inscriptionTestScript(nil, []byte("unrelated"))
	for _, script := range [][]byte{
		inscriptionTestScript([]byte{2}, []byte{1}, nil, []byte("selected")),
		inscriptionTestScript([]byte{4}, []byte{1}, nil, []byte("selected-unbound")),
	} {
		tx := inscriptionTestTx(append(append([]byte{}, plain...), plain...), nil, script, plain)
		tx.Outputs = []outputView{{N: 0, ValueSats: 100}}
		block := inscriptionTestBlock(tx)
		p, request, err := nativeOrdPlacementBitcoinSpecialize(tx.TxID+"i2", block.Height, block.Hash, 1)
		if err != nil {
			t.Fatal(err)
		}
		var reads []int
		value := func(i int) (uint64, error) {
			reads = append(reads, i)
			if i != 2 {
				return 0, errors.New("unrelated input unavailable")
			}
			return 20, nil
		}
		got, err := nativeOrdPlacementBitcoinRun(context.Background(), p, request, len(tx.Inputs), value, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipePlacementFlowControlledEvents(block, yield)
		})
		inventory, oldErr := extractInscriptionOccurrences(block)
		if oldErr != nil || len(inventory.Occurrences) != 4 {
			t.Fatal(oldErr, len(inventory.Occurrences))
		}
		gotReads := append([]int(nil), reads...)
		reads = nil
		want, oldErr := deriveOrdProvenancePlacement(context.Background(), block.Transactions[1], inventory.Occurrences[2].Envelope, value)
		if err != nil || oldErr != nil || got != want || !reflect.DeepEqual(gotReads, reads) {
			t.Fatal("requested-only placement differs", got, err, gotReads, want, oldErr, reads)
		}
		// Default public behavior still sees all occurrences, including the
		// unavailable unrelated amount. Only the explicit selector is different.
		all := recipePlacementFlowProgram(t)
		state := &recipePlacementFlowState{value: func(key string) (uint64, error) {
			position, _ := parseTXIOPosition("input", key)
			return value(position.IOIndex)
		}}
		if err := recipeOrderedExecuteStateStream(context.Background(), *all.ordered, state, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipePlacementFlowControlledEvents(block, yield)
		}, nil); err == nil || !state.aborted {
			t.Fatal("default all-occurrence behavior silently became requested-only", err)
		}
		missingProgram, missingRequest, err := nativeOrdPlacementBitcoinSpecialize(tx.TxID+"i9", block.Height, block.Hash, 1)
		if err != nil {
			t.Fatal(err)
		}
		reads = nil
		_, err = nativeOrdPlacementBitcoinRun(context.Background(), missingProgram, missingRequest, len(tx.Inputs), value, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipePlacementFlowControlledEvents(block, yield)
		})
		if err == nil || len(reads) != 0 {
			t.Fatal("missing requested occurrence read unrelated amounts", err, reads)
		}
	}
}

func TestNativeOrdPlacementBitcoinRejectsSelfConsistentForgedPolicy(t *testing.T) {
	ctx := context.Background()
	id, hash := strings.Repeat("a", 64)+"i0", strings.Repeat("b", 64)
	for _, mode := range []string{"definition_and_recomputed_hashes", "runtime_ordered_only"} {
		t.Run(mode, func(t *testing.T) {
			p, request, err := nativeOrdPlacementBitcoinSpecialize(id, 792435, hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "definition_and_recomputed_hashes" {
				// Keep graph and AST internally consistent, retain the exact caller
				// selector, and recompute every caller-supplied identity field.
				raw, _ := recipeMarshalDocument(p.definition)
				raw = []byte(strings.ReplaceAll(string(raw), "add_uint", "sub_uint"))
				d, err := parseRecipe(raw)
				if err != nil {
					t.Fatal(err)
				}
				p, err = compileRecipe(d)
				if err != nil {
					t.Fatal("forged graph must remain valid ordinary code", err)
				}
				raw, _ = json.Marshal(p.definition)
				request.SpecializedSemanticHash, request.SpecializedJSONSHA256 = p.semanticHash(), recipeStoreHash(raw)
			} else {
				p.ordered.Steps[0].Body = append(p.ordered.Steps[0].Body, recipeOrderedInstruction{Op: "let", Name: "unreviewed_runtime_policy", Expr: recipeOrderedExpr{Literal: func() *recipeOrderedValue { v := rovUint(1); return &v }()}})
			}
			called := false
			_, err = nativeOrdPlacementBitcoinRun(ctx, p, request, 1, func(int) (uint64, error) { called = true; return 1, nil }, func(func(map[string]recipeOrderedValue) error) error { called = true; return nil })
			if err == nil || called {
				t.Fatal("unreviewed policy reached source/lookup", err, called)
			}
		})
	}
}

func TestNativeOrdPlacementBitcoinExactErrorsAndPartialPosition(t *testing.T) {
	plain := inscriptionTestScript(nil, []byte("body"))
	missing := errors.New("original checked amount error")
	for _, name := range []string{"default", "fee", "own_zero", "own_missing", "prior_missing", "input_overflow", "output_overflow", "callback_canceled"} {
		t.Run(name, func(t *testing.T) {
			tx := inscriptionTestTx(nil, nil, plain)
			tx.Outputs = []outputView{{N: 0, ValueSats: 40}, {N: 1, ValueSats: 60}}
			values := []uint64{30, 20, 50}
			if name == "fee" {
				values = []uint64{60, 50, 10}
			}
			if name == "own_zero" {
				values[2] = 0
			}
			if name == "input_overflow" {
				values[0] = math.MaxUint64
			}
			if name == "output_overflow" {
				tx.Outputs = []outputView{{N: 0, ValueSats: math.MaxUint64}, {N: 1, ValueSats: 1}}
			}
			block := inscriptionTestBlock(tx)
			p, request, err := nativeOrdPlacementBitcoinSpecialize(tx.TxID+"i0", block.Height, block.Hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			var reads []int
			value := func(i int) (uint64, error) {
				reads = append(reads, i)
				if name == "own_missing" && i == 2 || name == "prior_missing" && i == 1 {
					return 0, missing
				}
				if name == "callback_canceled" && i == 1 {
					return 0, context.Canceled
				}
				return values[i], nil
			}
			got, err := nativeOrdPlacementBitcoinRun(context.Background(), p, request, len(tx.Inputs), value, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			})
			gotReads := append([]int(nil), reads...)
			reads = nil
			want, oldErr := deriveOrdProvenancePlacement(context.Background(), block.Transactions[1], ordEnvelope{Input: 2}, value)
			text := func(err error) string {
				if err == nil {
					return ""
				}
				return err.Error()
			}
			if got != want || text(err) != text(oldErr) || !reflect.DeepEqual(gotReads, reads) || errors.Is(err, missing) != errors.Is(oldErr, missing) || errors.Is(err, context.Canceled) != errors.Is(oldErr, context.Canceled) {
				t.Fatal("selected native compatibility", got, err, gotReads, want, oldErr, reads)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := nativeOrdPlacementBitcoinCandidate(ctx, blockView{}, 0, "bad", func(int) (uint64, error) { t.Fatal("canceled candidate read amount"); return 0, nil })
	if !errors.Is(err, context.Canceled) || got != (inscriptionInitialPlacement{OutputIndex: -1}) {
		t.Fatal("entry cancellation changed", got, err)
	}
}

func TestNativeOrdPlacementBitcoinBoundedMainnetOwnedSource(t *testing.T) {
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
			t.Fatal("bounded raw evidence changed", ref.Height, err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "selected placement candidate", false)
		if err != nil || !integrityVerified(block) {
			t.Fatal("bounded raw integrity", ref.Height, err)
		}
		blocks[ref.Height] = block
	}
	resolver := newSatlineResolver(&parcelReplayBackend079{blocks: blocks, through: 843701})
	resolver.ctx = ctx
	for _, selected := range []struct {
		height int64
		tx     int
		id     string
	}{{792435, 953, parcelMainnetParent}, {843701, 1362, parcelMainnetChild}} {
		block := blocks[selected.height]
		tx := block.Transactions[selected.tx]
		inventory, err := extractInscriptionOccurrences(block)
		if err != nil {
			t.Fatal(err)
		}
		var envelope ordEnvelope
		found := false
		for _, occurrence := range inventory.Occurrences {
			if occurrence.ID == selected.id {
				envelope, found = occurrence.Envelope, true
			}
		}
		if !found {
			t.Fatal("selected authentic occurrence missing")
		}
		var reads []int
		value := func(i int) (uint64, error) {
			reads = append(reads, i)
			input := tx.Inputs[i]
			return resolver.prevoutValue(input.PrevTxID, input.PrevVout, block.Height)
		}
		want, oldErr := deriveOrdProvenancePlacement(ctx, tx, envelope, value)
		wantReads := append([]int(nil), reads...)
		reads = nil
		// Mutable decoded transaction fields cannot replace the owned raw facts.
		mutated := block
		mutated.Transactions = append([]transactionView(nil), block.Transactions...)
		mutated.Transactions[selected.tx].Inputs = nil
		mutated.Transactions[selected.tx].Outputs = nil
		mutated.Transactions[selected.tx].TxID = strings.Repeat("0", 64)
		got, err := nativeOrdPlacementBitcoinCandidate(ctx, mutated, selected.tx, " \u2003"+strings.ToUpper(selected.id[:64])+"I0000\t", value)
		if oldErr != nil || err != nil || got != want || !reflect.DeepEqual(reads, wantReads) {
			t.Fatal("owned selected mainnet placement differs", got, err, reads, want, oldErr, wantReads)
		}
		reads = nil
		if _, err := nativeOrdPlacementBitcoinCandidate(ctx, block, selected.tx+1, selected.id, value); err == nil || len(reads) != 0 {
			t.Fatal("mismatched selected transaction identity reached lookup", err, reads)
		}
		t.Logf("inactive selected native adapter matches %s at %d/%d with lazy reads %v; bounded checked evidence only", selected.id, selected.height, selected.tx, wantReads)
	}
	rawless := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(nil)))
	if _, err := nativeOrdPlacementBitcoinCandidate(ctx, rawless, 1, rawless.Transactions[1].TxID+"i0", func(int) (uint64, error) { t.Fatal("rawless source read amount"); return 0, nil }); err == nil {
		t.Fatal("candidate trusted synthetic integrity without owned raw bytes")
	}
}
