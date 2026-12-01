package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestOrdSameTransactionCandidateBindingAndPublicFence(t *testing.T) {
	if _, err := nativeOrdSameTransactionPolicy(); err != nil {
		t.Fatal(err)
	}
	var d nativeOrdSameTransactionDocument
	if err := json.Unmarshal(nativeOrdSameTransactionJSON, &d); err != nil {
		t.Fatal(err)
	}
	if _, err := compileRecipe(d.Definition); err == nil {
		t.Fatal("private fact source unexpectedly became publicly executable")
	}
	if d.Definition.Flow == nil || len(d.Definition.Flow.Nodes) == 0 || d.Activation != "inactive" {
		t.Fatal("candidate omitted the pinned graph or its activation boundary")
	}
}

func TestOrdSameTransactionCandidateDifferential(t *testing.T) {
	baseID := strings.Repeat("2", 64)
	id := func(index byte) []byte {
		b := bytes.Repeat([]byte{0x22}, 32)
		if index != 0 {
			b = append(b, index)
		}
		return b
	}
	envelope := func(parent byte, pointer bool) []byte {
		parts := [][]byte{{3}, id(parent)}
		if pointer {
			parts = append(parts, []byte{2}, []byte{0})
		}
		parts = append(parts, nil, []byte("body"))
		return inscriptionTestScript(parts...)
	}
	one, two := envelope(1, false), envelope(0, false)
	baseTx := inscriptionTestTx(append(append([]byte{}, one...), two...))
	baseChild := ordRecord{ID: baseID + "i1", TxID: baseID, Index: 1, Height: 792435}
	for _, test := range []struct {
		name, parent string
		child        ordRecord
		tx           transactionView
	}{
		{"earlier", baseID + "i0", baseChild, baseTx},
		{"self", baseID + "i1", baseChild, inscriptionTestTx(append(append([]byte{}, one...), envelope(1, false)...))},
		{"later", baseID + "i1", ordRecord{ID: baseID + "i0", TxID: baseID, Index: 0, Height: 792435}, baseTx},
		{"undeclared", baseID + "i2", baseChild, baseTx},
		{"declared_parent_absent", baseID + "i2", baseChild, inscriptionTestTx(append(append([]byte{}, one...), envelope(2, false)...))},
		{"child_absent", baseID + "i0", ordRecord{ID: baseID + "i3", TxID: baseID, Index: 3, Height: 792435}, baseTx},
		{"before_activation", baseID + "i0", ordRecord{ID: baseID + "i1", TxID: baseID, Index: 1, Height: firstMainnetInscriptionHeight - 1}, baseTx},
		{"negative_height", baseID + "i0", ordRecord{ID: baseID + "i1", TxID: baseID, Index: 1, Height: -1}, baseTx},
		{"negative_child_index", baseID + "i0", ordRecord{ID: baseID + "i1", TxID: baseID, Index: -1, Height: 792435}, baseTx},
		{"different_inputs", baseID + "i0", baseChild, inscriptionTestTx(one, two)},
		{"parent_pointer", baseID + "i0", baseChild, inscriptionTestTx(append(append([]byte{}, envelope(1, true)...), two...))},
		{"child_pointer", baseID + "i0", baseChild, inscriptionTestTx(append(append([]byte{}, one...), envelope(0, true)...))},
		{"later_input_same_offset", baseID + "i0", baseChild, inscriptionTestTx([]byte{81}, append(append([]byte{}, one...), two...))},
		{"uppercase_parent", strings.ToUpper(baseID + "i0"), baseChild, baseTx},
		{"parent_whitespace_codec_only", "\u2003" + baseID + "i0 ", baseChild, baseTx},
		{"parent_leading_zero_codec_only", baseID + "i00", baseChild, baseTx},
		{"child_whitespace_and_leading_zero", baseID + "i0", ordRecord{ID: "\u2003" + baseID + "I01 ", TxID: baseID, Index: 1, Height: 792435}, baseTx},
		{"parent_index_overflow", baseID + "i4294967296", baseChild, baseTx},
		{"different_parent_transaction", strings.Repeat("4", 64) + "i0", baseChild, baseTx},
		{"different_child_record_transaction", baseID + "i0", ordRecord{ID: baseID + "i1", TxID: strings.Repeat("4", 64), Index: 1, Height: 792435}, baseTx},
		{"child_index_mismatch", baseID + "i0", ordRecord{ID: baseID + "i1", TxID: baseID, Index: 0, Height: 792435}, baseTx},
		{"malformed_late_script", baseID + "i0", baseChild, inscriptionTestTx(append(append(append([]byte{}, one...), two...), 0x4c))},
	} {
		t.Run(test.name, func(t *testing.T) {
			wantState, wantReason := ordSameTransactionRelation079(test.child, test.tx, test.parent)
			block := inscriptionTestBlock(test.tx)
			// Controlled decoded source tests only policy/parser parity. It does
			// not claim raw-block authentication or native receipt authority.
			inventory, err := nativeInventoryBitcoinCollect(context.Background(), block, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipeFlowControlledEvents(block, yield)
			})
			if err != nil {
				t.Fatal("ordinary inventory", err)
			}
			envelopes := []ordEnvelope{}
			for _, occurrence := range inventory.Occurrences {
				envelopes = append(envelopes, occurrence.Envelope)
			}
			got, err := nativeOrdSameTransactionEvaluate(context.Background(), nativeOrdSameTransactionFacts(test.child, test.tx, test.parent, envelopes))
			if err != nil || got.State != wantState || got.Reason != wantReason || got.Reference != ordParentReference {
				t.Fatalf("candidate=%+v error=%v; frozen=(%s,%s)", got, err, wantState, wantReason)
			}
		})
	}
	// Input nullness has higher priority than unavailable envelopes. Its facts
	// are Bitcoin input facts, and no legacy parser is needed by the candidate.
	coinbaseTx := baseTx
	coinbaseTx.Inputs = append([]inputView(nil), baseTx.Inputs...)
	coinbaseTx.Inputs[0].Coinbase = true
	wantState, wantReason := ordSameTransactionRelation079(baseChild, coinbaseTx, baseID+"i0")
	got, err := nativeOrdSameTransactionEvaluate(context.Background(), nativeOrdSameTransactionFacts(baseChild, coinbaseTx, baseID+"i0", nil))
	if err != nil || got.State != wantState || got.Reason != wantReason {
		t.Fatal("coinbase decision order changed", got, err)
	}
}

func TestOrdSameTransactionCandidateOwnedBitcoinBoundary(t *testing.T) {
	block, _ := recipeDependencyReferenceBlock(t)
	child := ordRecord{ID: block.Transactions[1].TxID + "i0", TxID: block.Transactions[1].TxID, Index: 0, Height: block.Height}
	parent := block.Transactions[1].TxID + "i1"
	wantState, wantReason := ordSameTransactionRelation079(child, block.Transactions[1], parent)
	got, err := nativeOrdSameTransactionCandidate(context.Background(), block, 1, child, parent)
	if err != nil || got.State != wantState || got.Reason != wantReason || got.Reference != ordParentReference {
		t.Fatal("owned raw source result", got, err, wantState, wantReason)
	}
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[1].TxID = strings.Repeat("f", 64)
	changed.Transactions[1].Inputs = append([]inputView(nil), block.Transactions[1].Inputs...)
	changed.Transactions[1].Inputs[0].Coinbase = true
	again, err := nativeOrdSameTransactionCandidate(context.Background(), changed, 1, child, parent)
	if err != nil || again != got {
		t.Fatal("mutable decoded transaction replaced owned Bitcoin facts", again, err)
	}
	missingRaw := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(nil, []byte("body"))))
	if _, err := nativeOrdSameTransactionCandidate(context.Background(), missingRaw, 1, child, parent); err == nil {
		t.Fatal("synthetic integrity flags supplied raw-source authority")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nativeOrdSameTransactionCandidate(ctx, block, 1, child, parent); !errors.Is(err, context.Canceled) {
		t.Fatal("candidate ignored cancellation", err)
	}
}
