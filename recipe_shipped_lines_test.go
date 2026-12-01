package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShippedLineRecipesMatchFrozenCatalogue(t *testing.T) {
	for _, family := range []string{"builtins", "protocols"} {
		members, err := filepath.Glob(filepath.Join("recipes", family, "*.json"))
		if err != nil || len(members) == 0 {
			t.Fatalf("missing %s recipe catalogue: %v", family, err)
		}
		for _, path := range members {
			t.Run(family+"/"+filepath.Base(path), func(t *testing.T) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				definition, err := parseRecipe(raw)
				if err != nil {
					t.Fatal(err)
				}
				original, err := compileRecipe(definition)
				if err != nil {
					t.Fatal(err)
				}
				source, err := readShippedRecipeLines(definition.ID)
				if err != nil {
					t.Fatal(err)
				}
				shipped, err := compileRecipeLines(source)
				if err != nil {
					t.Fatal(err)
				}
				if shipped.definition.ID != definition.ID || shipped.semanticHash() != original.semanticHash() {
					t.Fatalf("shipped text changed the identity or executable rules for %s", definition.ID)
				}
			})
		}
	}
}
