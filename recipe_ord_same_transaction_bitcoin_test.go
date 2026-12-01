package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestOrdSameTransactionBitcoinSpecializationAndBinding(t *testing.T) {
	if nativeOrdSameTransactionBitcoinActive {
		t.Fatal("live and detached policy activation has not been reviewed")
	}
	if err := nativeOrdSameTransactionBitcoinTemplate(); err != nil {
		t.Fatal(err)
	}
	base := strings.Repeat("2", 64)
	child := ordRecord{ID: base + "i1", TxID: base, Index: 1, Height: 792435}
	block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript()))
	p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, base+"i0", block.Height, block.Hash, 1)
	if err != nil {
		t.Fatal(err)
	}
	document, err := recipeMarshalDocument(p.definition)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
	if len(encoded) > recipeRegistryMaxRequest || request.digest() == "" || request.SourceProfile != recipeBitcoinEventsProfile || request.IdentityCodec != nativeOrdSameTransactionIdentityCodec || request.TemplateJSONSHA256 != nativeOrdSameTransactionBitcoinTemplateSHA256 {
		t.Fatal("specialized public request/binding", len(encoded), request)
	}
	for _, change := range []string{"request", "source", "template", "arbitrary_definition", "runtime_ast"} {
		t.Run(change, func(t *testing.T) {
			p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, base+"i0", block.Height, block.Hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "request":
				request.ParentID = base + "i1"
			case "source":
				request.SourceProfile = "unreviewed-source"
			case "template":
				request.TemplateJSONSHA256 = strings.Repeat("0", 64)
			case "arbitrary_definition":
				p.definition.Name = "unreviewed policy wrapper"
				encoded, _ := json.Marshal(p.definition)
				request.SpecializedSemanticHash = p.semanticHash()
				request.SpecializedJSONSHA256 = recipeStoreHash(encoded)
			case "runtime_ast":
				p.ordered.Steps[0].Body = p.ordered.Steps[0].Body[:1]
			}
			sourceCalls := 0
			got, err := nativeOrdSameTransactionBitcoinRun(context.Background(), p, request, func(func(map[string]recipeOrderedValue) error) error { sourceCalls++; return nil })
			if err == nil || got != (nativeOrdSameTransactionResult{}) || sourceCalls != 0 {
				t.Fatal("unbound specialization reached execution", got, err, sourceCalls)
			}
		})
	}
}

func TestOrdSameTransactionBitcoinExactExternalQueryPolicy(t *testing.T) {
	base := strings.Repeat("2", 64)
	envelope := func(parent uint32, pointer bool) []byte {
		parts := [][]byte{{3}, recipeSameTransactionParent(parent)}
		if pointer {
			parts = append(parts, []byte{2}, []byte{0})
		}
		return inscriptionTestScript(parts...)
	}
	join := func(a, b []byte) []byte { return append(append([]byte{}, a...), b...) }
	first, second := envelope(1, false), envelope(0, false)
	tx := inscriptionTestTx(join(first, second))
	child := ordRecord{ID: base + "i1", TxID: base, Index: 1, Height: 792435}
	for _, test := range []struct {
		name, parent string
		child        ordRecord
		tx           transactionView
	}{
		{"earlier", base + "i0", child, tx},
		{"self", base + "i1", child, inscriptionTestTx(join(first, envelope(1, false)))},
		{"later", base + "i1", ordRecord{ID: base + "i0", TxID: base, Index: 0, Height: 792435}, tx},
		{"undeclared", base + "i2", child, tx},
		{"declared_parent_absent", base + "i2", child, inscriptionTestTx(join(first, envelope(2, false)))},
		{"child_absent", base + "i0", ordRecord{ID: base + "i3", TxID: base, Index: 3, Height: 792435}, tx},
		{"before_activation", base + "i0", ordRecord{ID: base + "i1", TxID: base, Index: 1, Height: firstMainnetInscriptionHeight - 1}, tx},
		{"negative_height", base + "i0", ordRecord{ID: base + "i1", TxID: base, Index: 1, Height: -1}, tx},
		{"negative_record_index", base + "i0", ordRecord{ID: base + "i1", TxID: base, Index: -1, Height: 792435}, tx},
		{"different_inputs", base + "i0", child, inscriptionTestTx(first, second)},
		{"parent_pointer", base + "i0", child, inscriptionTestTx(join(envelope(1, true), second))},
		{"child_pointer", base + "i0", child, inscriptionTestTx(join(first, envelope(0, true)))},
		{"later_input", base + "i0", child, inscriptionTestTx([]byte{81}, join(first, second))},
		{"uppercase_parent", strings.ToUpper(base + "i0"), child, tx},
		{"parent_whitespace", "\u2003" + base + "i0 ", child, tx},
		{"parent_leading_zero", base + "i00", child, tx},
		{"child_whitespace_leading_zero", base + "i0", ordRecord{ID: "\u2003" + base + "I01 ", TxID: base, Index: 1, Height: 792435}, tx},
		{"parent_overflow", base + "i4294967296", child, tx},
		{"parent_empty", "", child, tx},
		{"child_empty", base + "i0", ordRecord{ID: "", TxID: base, Index: 1, Height: 792435}, tx},
		{"different_parent_tx", strings.Repeat("4", 64) + "i0", child, tx},
		{"different_record_tx", base + "i0", ordRecord{ID: base + "i1", TxID: strings.Repeat("4", 64), Index: 1, Height: 792435}, tx},
		{"record_index_mismatch", base + "i0", ordRecord{ID: base + "i1", TxID: base, Index: 0, Height: 792435}, tx},
		{"malformed_script", base + "i0", child, inscriptionTestTx(append(join(first, second), 0x4c))},
	} {
		t.Run(test.name, func(t *testing.T) {
			wantState, wantReason := ordSameTransactionRelation079(test.child, test.tx, test.parent)
			block := inscriptionTestBlock(test.tx)
			p, request, err := nativeOrdSameTransactionBitcoinSpecialize(test.child, test.parent, block.Height, block.Hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			got, err := nativeOrdSameTransactionBitcoinRun(context.Background(), p, request, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			})
			if err != nil || got.State != wantState || got.Reason != wantReason || got.Reference != ordParentReference {
				t.Fatalf("ordinary=%+v error=%v; frozen=(%s,%s)", got, err, wantState, wantReason)
			}
		})
	}
}

func TestOrdSameTransactionBitcoinCompletesSourceBeforeResult(t *testing.T) {
	base := strings.Repeat("2", 64)
	tx := inscriptionTestTx(inscriptionTestScript([]byte{3}, recipeSameTransactionParent(0)))
	child := ordRecord{ID: base + "i0", TxID: base, Index: 0, Height: 792435}
	for _, name := range []string{"late_failure", "late_cancel", "other_transaction_native_limit"} {
		t.Run(name, func(t *testing.T) {
			other := inscriptionTestTx(inscriptionTestScript())
			other.TxID = strings.Repeat("5", 64)
			if name == "other_transaction_native_limit" {
				other.Inputs[0].Witness = []string{strings.Repeat("00", 4_000_001)}
			}
			block := inscriptionTestBlock(tx, other)
			p, request, err := nativeOrdSameTransactionBitcoinSpecialize(child, base+"i0", block.Height, block.Hash, 1)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			late := errors.New("after selected transaction")
			got, err := nativeOrdSameTransactionBitcoinRun(ctx, p, request, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, func(event map[string]recipeOrderedValue) error {
					if event["tx_index"].Uint == 2 && event["kind"].Text == "tx_end" {
						if name == "late_failure" {
							return late
						}
						if name == "late_cancel" {
							cancel()
						}
					}
					return yield(event)
				})
			})
			if err == nil || got != (nativeOrdSameTransactionResult{}) {
				t.Fatal("partial source issued relationship result", got, err)
			}
			if name == "late_failure" && !errors.Is(err, late) || name == "late_cancel" && !errors.Is(err, context.Canceled) || name == "other_transaction_native_limit" && !strings.Contains(err.Error(), "inventory_witness_bytes_limit") {
				t.Fatal("unexpected source failure", err)
			}
		})
	}
}

func TestOrdSameTransactionBitcoinOwnedSourceAndCancellation(t *testing.T) {
	block, _ := recipeDependencyReferenceBlock(t)
	child := ordRecord{ID: block.Transactions[1].TxID + "i0", TxID: block.Transactions[1].TxID, Index: 0, Height: block.Height}
	parent := block.Transactions[1].TxID + "i1"
	wantState, wantReason := ordSameTransactionRelation079(child, block.Transactions[1], parent)
	got, err := nativeOrdSameTransactionBitcoinCandidate(context.Background(), block, 1, child, parent)
	if err != nil || got.State != wantState || got.Reason != wantReason || got.Reference != ordParentReference {
		t.Fatal("owned ordinary relationship", got, err, wantState, wantReason)
	}
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[1].TxID = strings.Repeat("f", 64)
	changed.Transactions[1].Inputs = nil
	again, err := nativeOrdSameTransactionBitcoinCandidate(context.Background(), changed, 1, child, parent)
	if err != nil || again != got {
		t.Fatal("mutable decoded facts replaced owned raw source", again, got, err)
	}
	missing := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(nil, bytes.Repeat([]byte{1}, 5))))
	if got, err := nativeOrdSameTransactionBitcoinCandidate(context.Background(), missing, 1, child, parent); err == nil || got != (nativeOrdSameTransactionResult{}) {
		t.Fatal("rawless flags supplied authority", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nativeOrdSameTransactionBitcoinCandidate(ctx, block, 1, child, parent); !errors.Is(err, context.Canceled) {
		t.Fatal("owned candidate ignored cancellation", err)
	}
}
