package main

// Bounded, opt-in measurements on the authenticated 792435 fixture. These are
// per-block local execution costs, not acquisition or full-chain throughput.
import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"
)

type recipeProtocolMeasurement struct {
	events, rows, bytes, work, maximum int
	workByEvent                        []int
}

func recipeProtocolMeasureFlow(ctx context.Context, p *recipeProgram, block blockView, encode bool) (recipeProtocolMeasurement, error) {
	var stats recipeProtocolMeasurement
	m := recipeOrderedMachine{ctx: ctx, executionProfile: p.ordered.ExecutionProfile, orderedState: recipeOrderedNoState{}, vars: map[string]recipeOrderedValue{}, unboundedEmits: true}
	m.source = func(emit func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalk(ctx, block, func(event map[string]recipeOrderedValue) error {
			if err := emit(event); err != nil {
				return err
			}
			stats.events++
			stats.work += m.work
			if m.work > stats.maximum {
				stats.maximum = m.work
			}
			stats.workByEvent = append(stats.workByEvent, m.work)
			return nil
		})
	}
	m.emit = func(table, key string, value recipeOrderedValue) error {
		stats.rows++
		if !encode {
			return nil
		}
		plain, err := recipeOrderedRowValue(value)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(plain)
		stats.bytes += len(raw)
		return err
	}
	err := m.exec(p.ordered.Steps, 0)
	return stats, err
}

func BenchmarkRecipeProtocolRealBlock(b *testing.B) {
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
	inputs, outputs, witnessBytes := 0, 0, 0
	for _, tx := range block.Transactions {
		inputs += len(tx.Inputs)
		outputs += len(tx.Outputs)
		for _, in := range tx.Inputs {
			for _, item := range in.Witness {
				witnessBytes += len(item) / 2
			}
		}
	}
	b.Logf("height=%d hash=%s raw=%d txs=%d inputs=%d outputs=%d witness_bytes=%d", block.Height, block.Hash, len(raw), len(block.Transactions), inputs, outputs, witnessBytes)
	read := func(path string) *recipeProgram {
		data, e := os.ReadFile(path)
		if e != nil {
			b.Fatal(e)
		}
		d, e := parseRecipe(data)
		if e != nil {
			b.Fatal(e)
		}
		p, e := compileRecipe(d)
		if e != nil {
			b.Fatal(e)
		}
		return p
	}
	for _, mode := range []string{"native_extract", "bitcoin_events_prepared", "bitcoin_events_reparse", "native_reveal_reparse"} {
		b.Run("source/"+mode, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			var count int
			for n := 0; n < b.N; n++ {
				count = 0
				sink := func(map[string]recipeOrderedValue) error { count++; return nil }
				switch mode {
				case "native_extract":
					value, e := extractInscriptionOccurrences(block)
					err, count = e, len(value.Occurrences)
				case "bitcoin_events_prepared":
					err = recipeBitcoinEventsWalk(ctx, block, sink)
				case "bitcoin_events_reparse":
					err = recipeBitcoinEventsFromBlock(ctx, block, sink)
				case "native_reveal_reparse":
					err = recipeRevealTablesWalk(ctx, block, sink)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(count), "events/block")
		})
	}
	for _, name := range []string{"ord-reveals", "ord-metadata", "ord-properties"} {
		p := read("recipes/protocols/" + name + "-from-bitcoin.json")
		for _, encode := range []bool{false, true} {
			mode := "typed"
			if encode {
				mode = "json"
			}
			b.Run("flow/"+name+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(raw)))
				var stats recipeProtocolMeasurement
				for n := 0; n < b.N; n++ {
					stats, err = recipeProtocolMeasureFlow(ctx, p, block, encode)
					if err != nil {
						b.Fatal(err)
					}
					if stats.rows != 877 {
						b.Fatal("fixture row count", stats.rows)
					}
				}
				b.StopTimer()
				sort.Ints(stats.workByEvent)
				b.ReportMetric(float64(stats.events), "events/block")
				b.ReportMetric(float64(stats.rows), "rows/block")
				b.ReportMetric(float64(stats.bytes), "JSON-bytes/block")
				b.ReportMetric(float64(stats.work), "work/block")
				b.ReportMetric(float64(stats.maximum), "max-work/event")
				b.ReportMetric(float64(stats.workByEvent[(len(stats.workByEvent)-1)*95/100]), "p95-work/event")
			})
		}
	}
	for _, name := range []string{"bitmap-districts", "bitmap-parcel-claims"} {
		roots := map[string]string{}
		for _, source := range []string{"native", "bitcoin"} {
			path := "recipes/builtins/" + name + "-standard-v1.json"
			if source == "bitcoin" {
				path = "recipes/protocols/" + name + "-from-bitcoin.json"
			}
			p := read(path)
			b.Run("tables/"+name+"/"+source, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(raw)))
				for n := 0; n < b.N; n++ {
					b.StopTimer()
					g, e := openRecipeTablesGeneration(b.TempDir(), p)
					if e != nil {
						b.Fatal(e)
					}
					if e = g.create(ctx); e != nil {
						b.Fatal(e)
					}
					b.StartTimer()
					e = g.apply(ctx, block, orderedGenerationTestGuard)
					b.StopTimer()
					if e != nil {
						b.Fatal(e)
					}
					_, point, e := g.snapshot(ctx)
					if e != nil {
						b.Fatal(e)
					}
					roots[source] = point.Root
					b.ReportMetric(float64(point.Entries), "entries/block")
				}
				b.Logf("state_root=%s", roots[source])
			})
		}
		_, nativeRan := roots["native"]
		_, bitcoinRan := roots["bitcoin"]
		if nativeRan && bitcoinRan && roots["native"] != roots["bitcoin"] {
			b.Fatal(name, "native and ordinary roots differ")
		}
	}
}
