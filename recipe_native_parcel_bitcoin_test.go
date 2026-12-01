package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativeParcelBitcoinLookupSnapshot(t *testing.T) {
	bindings := recipeInscriptionParentLookupBindings080()
	if len(bindings) != 3 {
		t.Fatal("ordinary lookup bindings unavailable")
	}
	raw, err := json.Marshal(bindings)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("PARCEL_V4_LOOKUPS=" + string(raw))
}

func TestNativeParcelBitcoinBinding(t *testing.T) {
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		p, err := nativeParcelBitcoinRecipe(provider)
		if err != nil {
			t.Fatal(provider, err)
		}
		t.Log("V4 producer", provider, "JSON", recipeStoreHash(nativeParcelBitcoinRecipeBytes(provider)), "program", p.semanticHash())
		legacy, err := builtinParcelRecipe(provider)
		if err != nil {
			t.Fatal(err)
		}
		if p.semanticHash() == legacy.semanticHash() || p.definition.Source != recipeBitcoinEventsSource || p.definition.ExecutionProfile != recipeOrderedStreamingProfile || recipeInscriptionParentLookupVersion(&p.definition.Lookups[2]) != 4 {
			t.Fatal("current and frozen program contracts conflated")
		}
	}
	t.Log("V4 producer bundle", nativeParcelBitcoinSemantic)
	if err := nativeParcelBitcoinCheckEquivalence(); err != nil {
		t.Fatal(err)
	}
	if err := recipeParcelCheckEquivalence(builtinParcelSemantic); err != nil {
		t.Fatal("frozen V3 composition changed", err)
	}
}

func TestNativeParcelBitcoinOrdinarySelectionDifferential(t *testing.T) {
	ctx := context.Background()
	claims := []string{"0.0.bitmap", "0.0.bitmap", "1.0.bitmap", "2.0.bitmap", "3.0.bitmap", "0.1.bitmap", "0.2.bitmap", "01.0.bitmap", "0.0.BITMAP", "0.792441.bitmap", ".0.bitmap", "0.0.bitmap\n", "unrelated"}
	block := bitmapDevelopmentFixtureBlock(792440, "", claims...)
	parentID, parentRef := strings.Repeat("2", 64)+"i0", "1i0.792435"
	for i, claim := range claims {
		block.Transactions[i+1].Inputs[0].Witness = ordWitness050(inscriptionTestScript([]byte{1}, []byte("text/plain"), []byte{3}, bytes.Repeat([]byte{0x22}, 32), nil, []byte(claim)))
	}
	inventory, err := extractInscriptionOccurrences(block)
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		t.Run(provider, func(t *testing.T) {
			current, err := nativeParcelBitcoinRecipe(provider)
			if err != nil {
				t.Fatal(err)
			}
			old, err := builtinParcelRecipe(provider)
			if err != nil {
				t.Fatal(err)
			}
			states := []*recipeParcelPolicyState{}
			traces := [][]string{}
			for _, p := range []*recipeProgram{old, current} {
				trace := []string{}
				state := &recipeParcelPolicyState{values: map[recipeStateKey]recipeOrderedValue{}}
				state.read = func(key recipeStateKey) (recipeOrderedValue, error) {
					trace = append(trace, key.Table+":"+key.Key)
					switch key.Table {
					case "districts":
						if key.Key == "1" {
							return recipeOrderedValue{Kind: "missing"}, nil
						}
						h, tx := uint64(792435), uint64(1)
						if key.Key == "2" {
							h, tx = uint64(block.Height), 999
						}
						return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"ref": rovText(parentRef), "height": rovUint(h), "tx_index": rovUint(tx)}}, nil
					case "block_context":
						return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"transaction_count": rovUint(3)}}, nil
					case "inscription_identity":
						return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"id": rovText(parentID)}}, nil
					case "parent_replay":
						child, _, ok := recipeInscriptionParentKey(key.Key, block.Height)
						if !ok {
							return recipeOrderedValue{}, fmt.Errorf("bad point")
						}
						status := "verified"
						if child.TxIndex == 4 {
							status = "rejected"
						}
						return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"state": rovText(status), "proof": rovBytes([]byte("controlled checked proof"))}}, nil
					}
					return recipeOrderedValue{}, fmt.Errorf("unexpected policy lookup")
				}
				source := func(sink func(map[string]recipeOrderedValue) error) error {
					if p == old {
						return recipeRevealInventoryWalk(ctx, block, &inventory, sink)
					}
					return recipeFlowControlledEvents(block, sink)
				}
				if err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, source, nil); err != nil {
					t.Fatal(err)
				}
				states, traces = append(states, state), append(traces, trace)
			}
			if !reflect.DeepEqual(states[0].values, states[1].values) || !reflect.DeepEqual(traces[0], traces[1]) {
				t.Fatal("ordinary selection or lazy lookup order changed")
			}
			if got := states[1].values[recipeStateKey{Table: "candidates", Key: "4i0.792440"}].Object["reason"].Text; got != "parent_not_consumed_by_reveal" {
				t.Fatal("positive/rejected fixture did not reach parent policy", got)
			}
		})
	}
}

func applyNativeParcelControlledEvents(t *testing.T, s *bitmapRunConsumer, ctx context.Context, block blockView) error {
	t.Helper()
	h := bitmapDevelopmentHead{Schema: 1, Index: s.id, Profile: s.instance.Profile, ProfileHash: s.instance.ProfileHash, Height: block.Height, BlockHash: block.Hash, SegmentStart: s.instance.StartHeight, PreviousBlockHash: block.PreviousBlockHash, DistrictInstance: s.instance.DistrictInstance}
	if s.head != nil {
		h = *s.head
		h.Height, h.BlockHash, h.Previous, h.PreviousBlockHash = block.Height, block.Hash, s.head.Commitment, block.PreviousBlockHash
	}
	row := bitmapDevelopmentBlock{Height: block.Height, BlockHash: block.Hash, BlockEvaluated: true, OrderedWinnerIDs: []string{}, WinnerBlocators: []string{}, CompleteScope: true, PreviousCommitment: h.Previous}
	if district, err := bitmapHeadAt(ctx, s.root, s.instance.DistrictInstance, block.Height); err == nil && district != nil {
		h.DependencyCommitment, row.DependencyCommitment = district.Commitment, district.Commitment
	}
	tree := func(root string) *ordinalTree {
		return newOrdinalTree(filepath.Join(s.dir, "pages"), root).withContext(ctx)
	}
	return s.applyParcelBitcoinEvents(ctx, block, h, row, tree(h.WinnerRoot), tree(h.CandidateRoot), tree(h.TargetRoot), tree(h.BlockRoot), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	})
}

func TestNativeParcelBitcoinPhysicalRowsAndLegacyIsolation(t *testing.T) {
	ctx := context.Background()
	block := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap", "0.0.bitmap", "1.0.bitmap", "01.0.bitmap", "0.792436.bitmap", "0.0.BITMAP", "\xff.0.bitmap", "not a claim")
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		t.Run(provider, func(t *testing.T) {
			root := t.TempDir()
			district := bitmapTestConsumer(t, root, bitmapStandardDistrictID)
			if err := district.Apply(ctx, block, nil); err != nil {
				t.Fatal(err)
			}
			old, current := bitmapTestConsumer(t, root, bitmapReplayParcelLegacyID), bitmapTestConsumer(t, root, bitmapReplayParcelID)
			for _, s := range []*bitmapRunConsumer{old, current} {
				s.parcelRecipeProvider = provider
				s.SetBlockSource(func(_ context.Context, height int64) (blockView, error) {
					return utxoFixtureBlock(height, "", utxoFixtureCoinbase(uint64(99000+height), subsidyAtHeight(height))), nil
				})
			}
			if err := old.Apply(ctx, block, nil); err != nil {
				t.Fatal(err)
			}
			before := recipeDependencyFiles(t, old.dir)
			if err := applyNativeParcelControlledEvents(t, current, ctx, block); err != nil {
				t.Fatal(err)
			}
			if current.head.CandidateCount == 0 || current.head.CandidateCount != old.head.CandidateCount || current.head.CandidateRoot != old.head.CandidateRoot || current.head.WinnerRoot != old.head.WinnerRoot || current.head.TargetRoot != old.head.TargetRoot || current.head.BlockRoot != old.head.BlockRoot {
				t.Fatal("native row codec changed frozen policy outputs", current.head, old.head)
			}
			if !reflect.DeepEqual(before, recipeDependencyFiles(t, old.dir)) {
				t.Fatal("V4 publication rewrote V3 files")
			}
			reopened, err := readBitmapDevelopmentHead(ctx, root, bitmapReplayParcelID)
			if err != nil || reopened == nil || reopened.Commitment != current.head.Commitment {
				t.Fatal("V4 reopen", err)
			}
		})
	}
}

func TestNativeParcelBitcoinRawBoundaryCancellationAndPending(t *testing.T) {
	ctx := context.Background()
	block := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.0.bitmap")
	s := bitmapTestConsumer(t, t.TempDir(), bitmapReplayParcelID)
	if err := applyNativeParcelControlledEvents(t, s, ctx, block); !errors.Is(err, ErrBitmapEvidenceRequired) {
		t.Fatal("missing District must remain pending", err)
	}
	for _, name := range []string{"head.json", "pending.json"} {
		if _, err := os.Stat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
			t.Fatal("unresolved proposal published", name, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := applyNativeParcelControlledEvents(t, s, canceled, block); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
	district := bitmapTestConsumer(t, s.root, bitmapStandardDistrictID)
	if err := district.Apply(ctx, block, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(ctx, block, nil); err == nil || errors.Is(err, ErrBitmapEvidenceRequired) {
		t.Fatal("unauthenticated synthetic raw source was not rejected at raw boundary", err)
	}
}

func TestNativeParcelBitcoinRealRawOwnershipAndReopen(t *testing.T) {
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	block.Verification.HeaderChainMatch = true
	root := t.TempDir()
	district := bitmapTestConsumer(t, root, bitmapStandardDistrictID)
	if err := district.Apply(ctx, block, nil); err != nil {
		t.Fatal(err)
	}
	current := bitmapTestConsumer(t, root, bitmapReplayParcelID)
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[1].TxID = strings.Repeat("f", 64)
	changed.inscriptionExtraction = &inscriptionBlockResult{}
	if err := current.Apply(ctx, changed, &inscriptionBlockResult{}); err != nil {
		t.Fatal("current source trusted caller inventory/decoded fields", err)
	}
	if current.head == nil || !current.head.LastBlock.CompleteScope {
		t.Fatal("real source did not commit its completed boundary")
	}
	before := recipeDependencyFiles(t, current.dir)
	if got, err := readBitmapDevelopmentHead(ctx, root, bitmapReplayParcelID); err != nil || got == nil || got.Commitment != current.head.Commitment {
		t.Fatal("real native reopen", err)
	}
	if !reflect.DeepEqual(before, recipeDependencyFiles(t, current.dir)) {
		t.Fatal("reopen mutated current generation")
	}
}
