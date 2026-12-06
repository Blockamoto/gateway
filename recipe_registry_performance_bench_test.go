package main

import (
	"context"
	"os"
	"testing"
)

// These bounded measurements separate recipe compilation from authenticated
// registry I/O and public resolution. They never read an installed profile.
func BenchmarkRecipeRegistryReadiness080(b *testing.B) {
	for _, fixture := range []struct{ name, path string }{
		{"core", "recipes/core/bitcoin-input-state.json"},
		{"inventory", "recipes/protocols/ord-inventory-from-bitcoin.json"},
		{"parcel", "recipes/protocols/bitmap-parcels-from-bitcoin-v4-retained-raw.json"},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			raw, err := os.ReadFile(fixture.path)
			if err != nil {
				b.Fatal(err)
			}
			d, err := parseRecipe(raw)
			if err != nil {
				b.Fatal(err)
			}
			d.ID = "bench-readiness-" + fixture.name
			raw, err = recipeMarshalDocument(d)
			if err != nil {
				b.Fatal(err)
			}
			view, canonical, err := recipeRegistryCompile(raw)
			if err != nil {
				b.Fatal(err)
			}
			root := b.TempDir()
			if _, err = recipeRegistrySave(context.Background(), root, view, canonical, "", ""); err != nil {
				b.Fatal(err)
			}
			b.Run("compile", func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					got, _, err := recipeRegistryCompile(raw)
					if err != nil || got.SemanticHash != view.SemanticHash {
						b.Fatal(got.SemanticHash, err)
					}
				}
			})
			b.Run("read", func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					got, err := recipeRegistryRead(root, view.Recipe.ID, view.Revision)
					if err != nil || !got.Validated || got.SemanticHash != view.SemanticHash {
						b.Fatal(got.SemanticHash, err)
					}
				}
			})
			for _, mode := range []string{"resolve", "resolve-cold"} {
				b.Run(mode, func(b *testing.B) {
					a := &app{dataDir: root}
					// Cold refers to the in-process compile memo. The filesystem
					// cache stays warm in both cases. Run these serially.
					original := registryCompileMemo
					defer func() { registryCompileMemo = original }()
					b.ReportAllocs()
					for n := 0; n < b.N; n++ {
						if mode == "resolve-cold" {
							registryCompileMemo = newRecipeRegistryCompileMemo(recipeRegistryCompileMemoEntries, recipeRegistryCompileMemoBytes)
						}
						got, err := a.ResolveSavedRecipe(context.Background(), view.Recipe.ID, view.Revision, view.SemanticHash)
						if err != nil || got.SemanticHash != view.SemanticHash || got.DefinitionJSON != view.RecipeJSON {
							b.Fatal(got.SemanticHash, err)
						}
					}
				})
			}
		})
	}
	b.Run("unknown-native-id", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if _, err := findIndexDefinition("bench-definitely-not-native"); err == nil {
				b.Fatal("unexpected native identity")
			}
		}
	})
}
