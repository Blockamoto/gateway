package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestOrdCurrentParent080OrdinaryHeightAdmission(t *testing.T) {
	base := strings.Repeat("2", 64)
	child := ordRecord{ID: base + "i0", TxID: base, Index: 0, Height: 792435}
	block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript([]byte{3}, recipeSameTransactionParent(0))))
	for _, test := range []struct {
		name          string
		height        int64
		present       bool
		state, reason string
	}{
		{"disabled", 0, false, "", ""},
		{"earlier", block.Height - 1, true, "", ""},
		{"same_height", block.Height, true, "", ""},
		{"future", block.Height + 1, true, "rejected", "Parent was revealed after the child."},
	} {
		t.Run(test.name, func(t *testing.T) {
			var height *int64
			if test.present {
				height = &test.height
			}
			p, request, err := nativeOrdSameTransactionBitcoinSpecializeAdmission(child, base+"i0", block.Height, block.Hash, 1, height)
			if err != nil {
				t.Fatal(err)
			}
			document, err := recipeMarshalDocument(p.definition)
			if err != nil {
				t.Fatal(err)
			}
			encoded, _ := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
			if len(encoded) > recipeRegistryMaxRequest || len(p.definition.Lookups) != 0 {
				t.Fatal("height admission acquired an amount source or exceeded public request admission", len(encoded))
			}
			decision, err := nativeOrdSameTransactionBitcoinRunDecision(context.Background(), p, request, func(yield func(map[string]recipeOrderedValue) error) error {
				return recipePlacementFlowControlledEvents(block, yield)
			})
			if err != nil || decision.AdmissionState != test.state || decision.AdmissionReason != test.reason || !decision.Declared {
				t.Fatal("ordinary parent-height admission", decision, err)
			}
			request.ParentHeight++
			sourceCalls := 0
			_, err = nativeOrdSameTransactionBitcoinRunDecision(context.Background(), p, request, func(func(map[string]recipeOrderedValue) error) error { sourceCalls++; return nil })
			if err == nil || sourceCalls != 0 {
				t.Fatal("changed parent-height request reached execution", err, sourceCalls)
			}
		})
	}
}

func TestOrdCurrentParent080OwnedBoundedMainnet(t *testing.T) {
	ctx := context.Background()
	a, blocks, _, _, parentRef, childRef, hashAt := parcelReplayV4MainnetFixture(t)
	parent, err := a.authenticatedOrdFromBlockContext(ctx, parentRef.ID, blocks[parentRef.Height])
	if err != nil {
		t.Fatal(err)
	}
	child, err := a.authenticatedOrdFromBlockContext(ctx, childRef.ID, blocks[childRef.Height])
	if err != nil {
		t.Fatal(err)
	}
	// Cached protocol flags and declarations are replaced by the owned source.
	child.Envelope.Parents = nil
	child.Envelope.Unbound = true
	child.Envelope.Pointer = nil
	backend := &parcelReplayBackend079{blocks: blocks, through: child.Height, ctx: ctx, hashAt: hashAt}
	resolves := 0
	resolve := func(_ context.Context, id string) (ordRecord, blockView, error) {
		resolves++
		if id != parent.ID {
			t.Fatal("unexpected parent acquisition", id)
		}
		return parent, blocks[parent.Height], nil
	}
	got := a.evaluateOrdParent080Using(ctx, child, blocks[child.Height], parent.ID, backend, hashAt, resolve)
	if got.State != "verified" || got.Reason != "The reveal spends the authenticated parent satpoint." || got.ParentID != parent.ID || got.ChildID != child.ID || got.Reference != ordParentReference || resolves != 1 {
		t.Fatal("current owned relationship", got, resolves)
	}
	// Current browsing issues no v4 receipt; it reports bounded checked source
	// knowledge under checked-demand, without claiming retained-prefix coverage.
	if got.ChildHeight != childRef.Height || got.ChildBlockHash != childRef.BlockHash {
		t.Fatal("current endpoint changed", got)
	}
	resolves = 0
	absentSameTxParent := child.TxID + "i1"
	got = a.evaluateOrdParent080Using(ctx, child, blocks[child.Height], absentSameTxParent, backend, hashAt, resolve)
	wantState, wantReason := ordSameTransactionRelation079(child, blocks[child.Height].Transactions[childRef.TxIndex], absentSameTxParent)
	if got.State != wantState || got.Reason != wantReason || got.State == "verified" || resolves != 0 {
		t.Fatal("same-transaction missing parent bypassed ordinary refusal or acquired a parent", got, wantState, wantReason, resolves)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	resolves = 0
	got = a.evaluateOrdParent080Using(canceled, child, blocks[child.Height], parent.ID, backend, hashAt, resolve)
	if got.State != "pending" || got.Reason != context.Canceled.Error() || resolves != 0 {
		t.Fatal("canceled browsing acquired evidence", got, resolves)
	}
	boom := errors.New("parent source unavailable")
	got = a.evaluateOrdParent080Using(ctx, child, blocks[child.Height], parent.ID, backend, hashAt, func(context.Context, string) (ordRecord, blockView, error) { return ordRecord{}, blockView{}, boom })
	if got.State != "pending" || got.Reason != "Parent reveal evidence unavailable: "+boom.Error() {
		t.Fatal("parent source error compatibility", got)
	}
	got = a.evaluateOrdParent080Using(ctx, child, blocks[child.Height], parent.ID, backend, hashAt, func(context.Context, string) (ordRecord, blockView, error) {
		return child, blocks[child.Height], nil
	})
	if got.State != "pending" || got.Reason != "Parent reveal evidence unavailable: requested parent identity or coordinates changed" {
		t.Fatal("faulty resolver substituted another authenticated identity", got)
	}
}
