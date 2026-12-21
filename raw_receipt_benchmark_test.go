package main

import (
	"context"
	"testing"
)

// Parse and proposal timings exclude peers and durable writes. The complete
// path also writes, syncs, verifies and publishes to one fresh root per block.
func BenchmarkRawVerifiedReceipt(b *testing.B) {
	base := recipeBuiltinBenchmarkBlock(b)
	raw := base.verifiedRaw
	target := blockTarget{Height: base.Height, HashDisplay: base.Hash, ExpectedHeader: raw[:80], LocalHeader: true}
	ctx := context.Background()
	view, err := parseBlockAtTarget(target, raw, "offline benchmark", false)
	if err != nil {
		b.Fatal(err)
	}
	for _, phase := range []string{"Parse", "Proposal", "ParseProposal", "ParseRetain"} {
		b.Run(phase, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			for i := 0; i < b.N; i++ {
				var root string
				if phase == "ParseRetain" {
					b.StopTimer()
					root = b.TempDir()
					b.StartTimer()
				}
				current := view
				if phase != "Proposal" {
					current, err = parseBlockAtTarget(target, raw, "offline benchmark", false)
					if err != nil {
						b.Fatal(err)
					}
				}
				switch phase {
				case "Proposal", "ParseProposal":
					if _, err := recipeNativeRawBytes(ctx, current); err != nil {
						b.Fatal(err)
					}
				case "ParseRetain":
					if _, err := retainVerifiedRawBlock(ctx, root, current, nil); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
