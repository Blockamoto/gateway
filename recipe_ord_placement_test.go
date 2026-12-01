package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOrdPlacementCandidateBindingAndPublicFence(t *testing.T) {
	if _, err := nativeOrdPlacementPolicy(); err != nil {
		t.Fatal(err)
	}
	var d nativeOrdSameTransactionDocument
	if err := json.Unmarshal(nativeOrdPlacementJSON, &d); err != nil {
		t.Fatal(err)
	}
	if _, err := compileRecipe(d.Definition); err == nil {
		t.Fatal("private placement fact source became publicly executable")
	}
	if d.Definition.Flow == nil || len(d.Definition.Flow.Nodes) == 0 {
		t.Fatal("missing pinned placement graph")
	}
}

func TestOrdPlacementCandidateDifferentialAndLazyAmounts(t *testing.T) {
	pointer := func(n uint64) *uint64 { return &n }
	base := transactionView{Index: 1, Inputs: []inputView{{N: 0}, {N: 1}, {N: 2}}, Outputs: []outputView{{N: 0, ValueSats: 40}, {N: 1, ValueSats: 60}}}
	priorCoinbase, ownCoinbase := base, base
	priorCoinbase.Inputs = append([]inputView(nil), base.Inputs...)
	priorCoinbase.Inputs[0].Coinbase = true
	ownCoinbase.Inputs = append([]inputView(nil), base.Inputs...)
	ownCoinbase.Inputs[2].Coinbase = true
	noOutputs, zeroOutput, overflowing := base, base, base
	noOutputs.Outputs = nil
	zeroOutput.Outputs = []outputView{{N: 9}, {N: 5, ValueSats: 100}}
	overflowing.Outputs = []outputView{{ValueSats: math.MaxUint64}, {ValueSats: 1}}
	missing := errors.New("checked amount unavailable")
	for _, test := range []struct {
		name   string
		tx     transactionView
		env    ordEnvelope
		values []uint64
		failAt int
	}{
		{"default_first", base, ordEnvelope{Input: 0}, []uint64{30, 20, 50}, -1},
		{"default_later", base, ordEnvelope{Input: 2}, []uint64{30, 20, 50}, -1},
		{"output_boundary", base, ordEnvelope{Input: 2}, []uint64{20, 20, 60}, -1},
		{"fee_boundary", base, ordEnvelope{Input: 2}, []uint64{60, 40, 10}, -1},
		{"fee_after_outputs", base, ordEnvelope{Input: 2}, []uint64{60, 50, 10}, -1},
		{"no_outputs", noOutputs, ordEnvelope{Input: 0}, []uint64{30, 20, 50}, -1},
		{"zero_output_ordinal", zeroOutput, ordEnvelope{Input: 0}, []uint64{30, 20, 50}, -1},
		{"unrecognized_even", base, ordEnvelope{Input: 2, Unbound: true}, nil, 2},
		{"unbound_before_bad_input", base, ordEnvelope{Input: -1, Unbound: true}, nil, -1},
		{"own_zero", base, ordEnvelope{Input: 2}, []uint64{30, 20, 0}, -1},
		{"historical_flags_ignored", base, ordEnvelope{Input: 2, Offset: 9, Duplicate: true, Incomplete: true, Pushnum: true, Stutter: true}, []uint64{30, 20, 50}, -1},
		{"pointer_zero", base, ordEnvelope{Input: 2, Pointer: pointer(0)}, []uint64{30, 20, 50}, 0},
		{"pointer_boundary", base, ordEnvelope{Input: 2, Pointer: pointer(40)}, []uint64{30, 20, 50}, 0},
		{"pointer_last_sat", base, ordEnvelope{Input: 2, Pointer: pointer(99)}, []uint64{30, 20, 50}, 0},
		{"pointer_equal_total_falls_back", base, ordEnvelope{Input: 2, Pointer: pointer(100)}, []uint64{30, 20, 50}, -1},
		{"pointer_past_total_falls_back", base, ordEnvelope{Input: 2, Pointer: pointer(math.MaxUint64)}, []uint64{30, 20, 50}, -1},
		{"pointer_ignores_prior_coinbase", priorCoinbase, ordEnvelope{Input: 2, Pointer: pointer(1)}, []uint64{30, 20, 50}, 0},
		{"prior_coinbase", priorCoinbase, ordEnvelope{Input: 2}, []uint64{30, 20, 50}, -1},
		{"own_coinbase", ownCoinbase, ordEnvelope{Input: 2}, nil, -1},
		{"negative_input", base, ordEnvelope{Input: -1}, nil, -1},
		{"input_out_of_range", base, ordEnvelope{Input: 3}, nil, -1},
		{"own_missing", base, ordEnvelope{Input: 2}, []uint64{30, 20, 50}, 2},
		{"earlier_missing_after_partial_position", base, ordEnvelope{Input: 2}, []uint64{30, 20, 50}, 1},
		{"output_sum_overflow", overflowing, ordEnvelope{Input: 2}, []uint64{30, 20, 50}, -1},
		{"input_sum_overflow_resets_position", base, ordEnvelope{Input: 2}, []uint64{math.MaxUint64, 1, 50}, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var oldReads, newReads []int
			provider := func(reads *[]int) func(int) (uint64, error) {
				return func(i int) (uint64, error) {
					*reads = append(*reads, i)
					if i == test.failAt {
						return 0, missing
					}
					if i < 0 || i >= len(test.values) {
						t.Fatalf("unexpected amount read %d", i)
					}
					return test.values[i], nil
				}
			}
			want, oldErr := deriveOrdProvenancePlacement(context.Background(), test.tx, test.env, provider(&oldReads))
			got, newErr := nativeOrdPlacementEvaluate(context.Background(), test.tx, firstMainnetInscriptionHeight, test.env, provider(&newReads))
			oldText, newText := "", ""
			if oldErr != nil {
				oldText = oldErr.Error()
			}
			if newErr != nil {
				newText = newErr.Error()
			}
			if got != want || oldText != newText || !reflect.DeepEqual(newReads, oldReads) || errors.Is(oldErr, missing) != errors.Is(newErr, missing) {
				t.Fatalf("candidate=%+v err=%v reads=%v; frozen=%+v err=%v reads=%v", got, newErr, newReads, want, oldErr, oldReads)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := nativeOrdPlacementEvaluate(ctx, base, 792435, ordEnvelope{Input: 0}, func(int) (uint64, error) { t.Fatal("canceled execution read an amount"); return 0, nil })
	if !errors.Is(err, context.Canceled) || got != (inscriptionInitialPlacement{OutputIndex: -1}) {
		t.Fatal("initial cancellation contract", got, err)
	}
}

func TestOrdPlacementCandidateBoundedMainnetFacts(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	rawManifest, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest parcelMainnetEvidence
	if err = json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	blocks := map[int64]blockView{}
	for _, ref := range manifest.Sources {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if err != nil || len(raw) != ref.Bytes || recipeStoreHash(raw) != ref.SHA256 {
			t.Fatal("bounded raw source changed", ref.Height, err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "bounded initial-placement candidate", false)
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
		id     string
	}{{792435, 953, parcelMainnetParent}, {843701, 1362, parcelMainnetChild}} {
		block := blocks[selected.height]
		tx := block.Transactions[selected.tx]
		inventory, err := extractInscriptionOccurrences(block) // frozen oracle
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
			t.Fatal("bounded occurrence changed", selected.id)
		}
		value := func(i int) (uint64, error) {
			in := tx.Inputs[i]
			return resolver.prevoutValue(in.PrevTxID, in.PrevVout, block.Height)
		}
		want, oldErr := deriveOrdProvenancePlacement(ctx, tx, envelope, value)
		got, err := nativeOrdPlacementCandidate(ctx, block, selected.tx, 0, value)
		if oldErr != nil || err != nil || got != want || got.State != "verified_reveal_output" {
			t.Fatal("bounded mainnet placement", selected.id, got, err, want, oldErr)
		}
		t.Logf("%s: position=%d output=%d offset=%d (bounded raw amount evidence; no production-prefix admission)", selected.id, got.Position, got.OutputIndex, got.Offset)
	}
}
