package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// One operation is a complete serial TXID search, as issued by the Collections
// browser. No browser, HTTP or Python start-up is timed. The one-height
// synthetic pack deliberately repeats the same 64 source transactions across
// every vial to isolate the cost of opening a recipe and decoding sibling rows.
// The header is only an offline storage anchor, not evidence for those rows.
// Run with go test -run '^$' -bench '^BenchmarkBCollectionSearch$' -benchmem -benchtime=3x -count=3 .
func BenchmarkBCollectionSearch(b *testing.B) {
	for _, shape := range []struct{ recipes, vials int }{{1, 1}, {1, 12}, {12, 1}} {
		b.Run(fmt.Sprintf("%dx%d", shape.recipes, shape.vials), func(b *testing.B) {
			a, queries, paths, hit := bCollectionSearchFixture(b, shape.recipes, shape.vials)
			miss := indexDigest("absent")
			ctx := context.Background()
			for _, mode := range []string{"build-miss", "warm-miss", "warm-hit"} {
				b.Run(mode, func(b *testing.B) {
					cold := mode == "build-miss"
					term, want := miss, 0
					if mode == "warm-hit" {
						term, want = hit, 1
					}
					if !cold {
						for _, q := range queries {
							q.Value = miss
							if _, err := a.lookupBTrack(ctx, q); err != nil {
								b.Fatal(err)
							}
						}
					}
					b.ReportAllocs()
					b.ResetTimer()
					for n := 0; n < b.N; n++ {
						if cold {
							b.StopTimer()
							for _, path := range paths {
								// Only disposable lookup files from this benchmark's temp store.
								if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
									b.Fatal(err)
								}
							}
							b.StartTimer()
						}
						for _, q := range queries {
							q.Value = term
							got, err := a.lookupBTrack(ctx, q)
							if err != nil || got.Total != want || len(got.Matches) != want || got.Covered != 1 || got.Missing != 0 || !got.FieldPresent || got.Built != btoiBenchSearch(cold) || !recipeStoreHashValid(got.Snapshot) {
								b.Fatalf("%s: %v, %+v", q.Bottle, err, got)
							}
							if want == 1 && (got.Matches[0].TxID != term || got.Matches[0].TxIndex == nil || *got.Matches[0].TxIndex != 63) {
								b.Fatal("wrong source position")
							}
						}
					}
					b.StopTimer()
					b.ReportMetric(float64(len(queries)), "vials/op")
					b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(queries)), "ns/vial")
				})
			}
		})
	}
}

func btoiBenchSearch(v bool) int {
	if v {
		return 1
	}
	return 0
}

func bCollectionSearchFixture(b *testing.B, recipes, vials int) (*app, []bLookupQuery, []string, string) {
	b.Helper()
	a := offlineGenesisHeaderApp(b)
	var queries []bLookupQuery
	var paths []string
	txs := make([]bTrackTransaction, 64)
	for i := range txs {
		txs[i] = bTrackTransaction{Index: i, ID: indexDigest(i), Inputs: 1, Outputs: 1}
	}
	for k := 0; k < recipes; k++ {
		id := fmt.Sprintf("search-bench-%d", k)
		var recipe strings.Builder
		recipe.WriteString("blocks")
		for i := 0; i < vials; i++ {
			fmt.Fprintf(&recipe, "\ningredient txid\ncollect ids_%d", i)
		}
		schema := map[string]string{"bottle": "text", "height": "uint", "block_hash": "text", "value": "text", "txid": "text", "tx_index": "uint", "input_index": "uint", "output_index": "uint", "item_index": "uint"}
		e := bTrackEntry{ID: id, Title: id, Recipe: recipe.String(), Kind: "alchemy", Schema: schema, Runnable: true, Interpreter: bTrackInterpreter(), SemanticHash: indexDigest(recipe.String())}
		e.Revision = bTrackRevision(e)
		dir := bTrackDefinitionDir(a.dataDir, id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			b.Fatal(err)
		}
		for _, name := range []string{"head", e.Revision} {
			if err := atomicWriteJSON(filepath.Join(dir, name+".json"), e); err != nil {
				b.Fatal(err)
			}
		}
		s, err := openBTrackStore(a.dataDir, id, e.Revision)
		if err != nil {
			b.Fatal(err)
		}
		result := bTrackResult{Hash: genesisHashDisplay, Index: id, Revision: e.Revision, Kind: e.Kind, Schema: e.Schema, Transactions: txs, TransactionCount: len(txs)}
		for i := 0; i < vials; i++ {
			name := fmt.Sprintf("ids_%d", i)
			q := bLookupQuery{Index: id, Revision: e.Revision, Bottle: name, Field: bSourceTxID, Distinct: bDistinctTransaction, From: -1, To: -1, Limit: 200}
			queries = append(queries, q)
			paths = append(paths, lookupIndexPath(s, q, 0))
			for j, tx := range txs {
				index := j
				fields := map[string]json.RawMessage{
					"bottle": []byte(strconv.Quote(name)), "height": []byte("0"), "block_hash": []byte(strconv.Quote(result.Hash)),
					"value": []byte(strconv.Quote(tx.ID)), "txid": []byte(strconv.Quote(tx.ID)), "tx_index": []byte(strconv.Itoa(j)),
					"input_index": []byte("null"), "output_index": []byte("null"), "item_index": []byte("null"),
				}
				result.Rows = append(result.Rows, bTrackRow{Tx: &index, Fields: fields})
			}
		}
		raw, err := json.Marshal(result)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = s.Publish(context.Background(), 0, genesisHashDisplay, raw, bStoreTestGuard); err != nil {
			b.Fatal(err)
		}
	}
	return a, queries, paths, txs[63].ID
}

// BenchmarkBCollectionSearchGroup compares the same twelve collections and
// the same pinned revision in both paths. Match row numbers differ by vial,
// so a swapped response is detectable even though all vials share a TXID.
func BenchmarkBCollectionSearchGroup(b *testing.B) {
	a, queries, paths, hit := bCollectionSearchFixture(b, 1, 12)
	ctx := context.Background()
	bottles := make([]string, len(queries))
	for i, q := range queries {
		bottles[i] = q.Bottle
	}
	for _, mode := range []string{"build-miss", "warm-miss", "warm-hit"} {
		b.Run("1x12/"+mode, func(b *testing.B) {
			q := queries[0]
			q.Bottle = ""
			q.Value = indexDigest("absent")
			want := 0
			if mode == "warm-hit" {
				q.Value = hit
				want = 1
			}
			// Capture the expected per-vial snapshot independently. Also primes the
			// disposable indexes when running only the grouped sub-benchmark.
			baseline := make([]bLookupResult, len(bottles))
			for i, name := range bottles {
				single := q
				single.Bottle = name
				v, err := a.lookupBTrack(ctx, single)
				if err != nil || v.Total != want || len(v.Matches) != want || !recipeStoreHashValid(v.Snapshot) {
					b.Fatalf("baseline %s: %v %+v", name, err, v)
				}
				baseline[i] = v
			}
			for _, method := range []string{"serial", "grouped"} {
				b.Run(method, func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for n := 0; n < b.N; n++ {
						if mode == "build-miss" {
							b.StopTimer()
							for _, path := range paths {
								if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
									b.Fatal(err)
								}
							}
							b.StartTimer()
						}
						var results []bLookupResult
						var err error
						if method == "grouped" {
							results, err = a.lookupBTransactionGroup(ctx, q, bottles)
						} else {
							results = make([]bLookupResult, len(bottles))
							for i, name := range bottles {
								single := q
								single.Bottle = name
								results[i], err = a.lookupBTrack(ctx, single)
								if err != nil {
									break
								}
							}
						}
						if err != nil || len(results) != len(bottles) {
							b.Fatalf("%d responses: %v", len(results), err)
						}
						for i, v := range results {
							ref := baseline[i]
							if v.Snapshot != ref.Snapshot || v.Distinct != q.Distinct || v.Total != want || len(v.Matches) != want || v.Covered != 1 || v.Missing != 0 || !v.FieldPresent {
								b.Fatalf("result differs for %s: %+v", bottles[i], v)
							}
							if want == 1 {
								m := v.Matches[0]
								if m.TxID != hit || m.TxIndex == nil || *m.TxIndex != 63 || m.Row != ref.Matches[0].Row || m.Unit != ref.Matches[0].Unit {
									b.Fatalf("source differs for %s", bottles[i])
								}
							}
						}
					}
					b.StopTimer()
					b.ReportMetric(float64(len(bottles)), "vials/op")
					b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(bottles)), "ns/vial")
				})
			}
		})
	}
}
