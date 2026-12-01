package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeOrdParentControllerBindingAndForgery(t *testing.T) {
	start := satlinePoint{Height: 792435, BlockHash: testID(1600), TxID: testID(1601), TxIndex: 3, Vout: 2, Offset: 9}
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		p, request, err := nativeOrdParentControllerSpecialize(start, 843701, testID(1602), 5, testID(1603), provider)
		if err != nil {
			t.Fatal(provider, err)
		}
		if request.Provider != provider || p.definition.Lookups[0].Provider != provider || request.Start != start || p.definition.Source != recipeBitcoinEventsSource || nativeOrdParentControllerActive {
			t.Fatal("inactive public controller binding changed", request)
		}
		raw, _ := json.Marshal(p.definition)
		if len(raw) > 256<<10 {
			t.Fatal("specialization exceeded public document bound", len(raw))
		}
	}
	for _, mutation := range []string{"self_consistent_graph", "runtime_only", "request_only"} {
		t.Run(mutation, func(t *testing.T) {
			p, request, err := nativeOrdParentControllerSpecialize(start, 843701, testID(1602), 5, testID(1603), "retained-raw")
			if err != nil {
				t.Fatal(err)
			}
			switch mutation {
			case "self_consistent_graph":
				changed := false
				for i := range p.definition.Flow.Nodes {
					n := &p.definition.Flow.Nodes[i]
					var v recipeOrderedValue
					if n.Kind == "literal" && json.Unmarshal(n.Literal, &v) == nil && v.Kind == "text" && v.Text == "Parent movement exceeds the bounded 128-hop check." {
						n.Literal, _ = json.Marshal(rovText("forged ordinary policy"))
						changed = true
					}
				}
				if !changed {
					t.Fatal("policy mutation target missing")
				}
				d, err := recipeFlowProgramDerive(p.definition.ID, p.definition.Name, p.definition.Origin, p.definition.Flow)
				if err != nil {
					t.Fatal(err)
				}
				d.Flow = p.definition.Flow
				p, err = compileRecipe(d)
				if err != nil {
					t.Fatal(err)
				}
				raw, _ := json.Marshal(p.definition)
				request.SpecializedJSONSHA256, request.SpecializedSemanticHash = recipeStoreHash(raw), p.semanticHash()
			case "runtime_only":
				p.ordered.Steps[0].Body[0].Expr.Literal.Object["point_offset"] = rovUint(999)
			case "request_only":
				request.Start.Offset++
			}
			calls := 0
			_, err = nativeOrdParentControllerRun(context.Background(), p, request, func(func(map[string]recipeOrderedValue) error) error { calls++; return nil }, func(context.Context, string) (recipeOrderedValue, error) { calls++; return recipeOrderedValue{}, nil })
			if err == nil || calls != 0 {
				t.Fatal("forged controller reached source/evidence", err, calls)
			}
		})
	}
}

func TestNativeOrdParentControllerOwnedMainnetPair(t *testing.T) {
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
			t.Fatal("bounded replay raw changed", ref.Height, err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "ordinary parent controller candidate", false)
		if err != nil || !integrityVerified(block) {
			t.Fatal("bounded replay raw integrity", ref.Height, err)
		}
		blocks[ref.Height] = block
	}
	selected := func(height int64) (string, error) {
		block, ok := blocks[height]
		if !ok {
			return "", fmt.Errorf("bounded selected header unavailable at %d", height)
		}
		return block.Hash, nil
	}
	makeResolver := func() *satlineResolver {
		backend := &parcelReplayBackend079{blocks: blocks, through: 843701, ctx: ctx, hashAt: selected}
		r := newSatlineResolver(backend)
		r.ctx = ctx
		return r
	}
	parent, child := blocks[792435], blocks[843701]
	resolver := makeResolver()
	resolver.cacheBlock(parent)
	placement, err := nativeOrdPlacementBitcoinCandidate(ctx, parent, 953, parcelMainnetParent, func(vin int) (uint64, error) {
		input := parent.Transactions[953].Inputs[vin]
		return resolver.prevoutValue(input.PrevTxID, input.PrevVout, parent.Height)
	})
	if err != nil {
		t.Fatal(err)
	}
	start := satlinePoint{TxID: parent.Transactions[953].TxID, Height: parent.Height, BlockHash: parent.Hash, TxIndex: 953}
	switch placement.State {
	case "verified_reveal_output":
		start.Vout, start.Offset = uint32(placement.OutputIndex), placement.Offset
	case "fee_to_coinbase":
		origin, err := nativeOrdFeeOriginBitcoinCandidate(ctx, parent, 953, placement, func(txi, vin int) (uint64, error) {
			input := parent.Transactions[txi].Inputs[vin]
			return resolver.prevoutValue(input.PrevTxID, input.PrevVout, parent.Height)
		})
		if err != nil {
			t.Fatal(err)
		}
		start = origin.Point
	default:
		t.Fatal("bounded parent placement unavailable", placement)
	}
	old := makeResolver()
	old.cacheBlock(parent)
	wantState, wantReason, wantVin, wantPoint := ordParentAtReveal(old, start, child.Transactions[1362], child.Height, 1362, selected)
	// The source must ignore caller edits to decoded child fields and reparse
	// owned raw. The callback context and point originate in the ordinary stages.
	mutated := child
	mutated.Transactions = append([]transactionView(nil), child.Transactions...)
	mutated.Transactions[1362].Inputs = nil
	mutated.Transactions[1362].TxID = testID(1699)
	got, err := nativeOrdParentControllerBitcoinCandidate(ctx, mutated, 1362, start, "retained-raw", makeResolver(), selected)
	if err != nil || got.State != wantState || got.Reason != wantReason || got.Vin != wantVin || got.Point != wantPoint || got.State != "verified" {
		t.Fatalf("ordinary controller %+v err%v; frozen %s %q vin%d point%+v", got, err, wantState, wantReason, wantVin, wantPoint)
	}
	t.Logf("bounded owned mainnet %s -> %s: exact state/reason/vin/point parity; specialization %s; no receipt issued", parcelMainnetParent, parcelMainnetChild, got.Request.SpecializedSemanticHash)
	rawless := child
	rawless.verifiedRaw, rawless.verifiedRawProof = nil, nil
	reconstructed, err := nativeOrdParentControllerBitcoinCandidate(ctx, rawless, 1362, start, "retained-raw", makeResolver(), selected)
	if err != nil || reconstructed != got {
		t.Fatal("independently verified exact reconstruction changed", reconstructed, err)
	}
	forged := mutated
	forged.verifiedRaw, forged.verifiedRawProof = nil, nil
	if _, err := nativeOrdParentControllerBitcoinCandidate(ctx, forged, 1362, start, "retained-raw", makeResolver(), selected); err == nil {
		t.Fatal("unowned forged decoded child was admitted")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := nativeOrdParentControllerBitcoinCandidate(canceled, child, 1362, start, "retained-raw", makeResolver(), selected); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled controller did not preserve context cause", err)
	}
}
