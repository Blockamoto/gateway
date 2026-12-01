package main

import (
	"context"
	"os"
	"testing"
)

type recipeInventoryMeasurement struct {
	work, maximumEventWork, events int
	owned, allocated               uint64
}

// Instrument the same machine/source/converter composition outside benchmark
// timing. The complete inventory digest must match the public candidate path.
func recipeInventoryMeasure(ctx context.Context, p *recipeProgram, block blockView, projections ...recipeEventProjection) (inscriptionBlockResult, recipeInventoryMeasurement, error) {
	var stats recipeInventoryMeasurement
	var projection recipeEventProjection
	if len(projections) != 0 {
		projection = projections[0]
	}
	collector := nativeInventoryBitcoinCollector{block: block, result: inscriptionBlockResult{BlockHeight: block.Height, BlockHash: block.Hash, ParserProfile: inscriptionParserProfile, ReferenceCommit: inscriptionReferenceCommit, Occurrences: []inscriptionOccurrence{}}}
	m := recipeOrderedMachine{ctx: ctx, executionProfile: p.ordered.ExecutionProfile, orderedState: recipeOrderedNoState{}, vars: map[string]recipeOrderedValue{}, unboundedEmits: true, emit: collector.emit}
	m.source = func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, block, projection, func(event map[string]recipeOrderedValue) error {
			before := m.work
			collector.event = event
			if err := yield(event); err != nil {
				return err
			}
			stats.events++
			if delta := m.work - before; delta > stats.maximumEventWork {
				stats.maximumEventWork = delta
			}
			return nil
		})
	}
	err := m.exec(p.ordered.Steps, 0)
	stats.work = m.work
	if m.streamState != nil {
		stats.owned, stats.allocated = m.streamState.ownedBytes, m.streamState.allocatedBytes
	}
	return collector.result, stats, err
}

func BenchmarkRecipeInventoryRealBlock(b *testing.B) {
	ctx := context.Background()
	raw, err := os.ReadFile("docs/bitmap-evidence/genesis-block.raw")
	if err != nil {
		b.Fatal(err)
	}
	block, err := recipeVerifiedParse(ctx, 792435, "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c", raw)
	if err != nil {
		b.Fatal(err)
	}
	block.Verification.HeaderChainMatch = true
	p, err := nativeInventoryBitcoinRecipe()
	if err != nil {
		b.Fatal(err)
	}
	oldJSON, err := os.ReadFile("recipes/protocols/ord-reveals-from-bitcoin.json")
	if err != nil {
		b.Fatal(err)
	}
	oldDefinition, err := parseRecipe(oldJSON)
	if err != nil {
		b.Fatal(err)
	}
	old, err := compileRecipe(oldDefinition)
	if err != nil {
		b.Fatal(err)
	}
	frozen, err := extractInscriptionOccurrences(block)
	if err != nil {
		b.Fatal(err)
	}
	wantDigest := inscriptionInventoryDigest(frozen)
	measured, counters, err := recipeInventoryMeasure(ctx, p, block)
	if err != nil || inscriptionInventoryDigest(measured) != wantDigest {
		b.Fatal("instrumented complete inventory differs", err)
	}
	b.Logf("height=%d raw=%d txs=%d occurrences=%d diagnostics=%d digest=%s work=%d max_event_work=%d owned_charge=%d allocation_charge=%d", block.Height, len(raw), len(block.Transactions), len(frozen.Occurrences), len(frozen.Diagnostics), wantDigest, counters.work, counters.maximumEventWork, counters.owned, counters.allocated)
	projection := recipeBitcoinEventsProjection(*p.ordered, "kind", "coinbase", "tx_index", "input_index")
	for _, name := range []string{"frozen_native_prepared", "previous_v1_ord_typed", "full_v2_prepared", "full_v2_projected", "full_v2_owned_reparse"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			var result inscriptionBlockResult
			var oldStats recipeProtocolMeasurement
			for i := 0; i < b.N; i++ {
				switch name {
				case "frozen_native_prepared":
					result, err = extractInscriptionOccurrences(block)
				case "previous_v1_ord_typed":
					oldStats, err = recipeProtocolMeasureFlow(ctx, old, block, false)
				case "full_v2_prepared":
					result, err = nativeInventoryBitcoinCollect(ctx, block, func(sink func(map[string]recipeOrderedValue) error) error {
						return recipeBitcoinEventsWalk(ctx, block, sink)
					})
				case "full_v2_projected":
					result, err = nativeInventoryBitcoinCollect(ctx, block, func(sink func(map[string]recipeOrderedValue) error) error {
						return recipeBitcoinEventsWalkProjected(ctx, block, projection, sink)
					})
				case "full_v2_owned_reparse":
					result, err = nativeInventoryBitcoinCandidate(ctx, block)
				}
				if err != nil {
					b.Fatal(err)
				}
				if name == "full_v2_prepared" || name == "full_v2_projected" || name == "full_v2_owned_reparse" {
					// Candidate helpers intentionally omit authority. Include the
					// exact receipt digest cost used by the current producer so
					// comparison with the frozen extractor covers equal outputs.
					result.inventoryReceipt = &inscriptionInventoryReceipt{TransactionCount: block.TransactionCount, OccurrenceCount: len(result.Occurrences), DiagnosticCount: len(result.Diagnostics), Digest: inscriptionInventoryDigest(result)}
				}
			}
			b.StopTimer()
			if name == "previous_v1_ord_typed" {
				if oldStats.rows != len(frozen.Occurrences) {
					b.Fatal("previous ordinary reveal count changed", oldStats.rows)
				}
				b.ReportMetric(float64(oldStats.rows), "rows/block")
				b.ReportMetric(float64(oldStats.work), "work/block")
				return
			}
			if inscriptionInventoryDigest(result) != wantDigest {
				b.Fatal("complete inventory digest changed")
			}
			b.ReportMetric(float64(len(result.Occurrences)), "rows/block")
			if name != "frozen_native_prepared" {
				b.ReportMetric(float64(counters.work), "work/block")
				b.ReportMetric(float64(counters.maximumEventWork), "max-work/event")
				b.ReportMetric(float64(counters.owned), "owned-charge/block")
				b.ReportMetric(float64(counters.allocated), "alloc-charge/block")
			}
		})
	}
}
