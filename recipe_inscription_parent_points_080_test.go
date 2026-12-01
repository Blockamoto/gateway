package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRecipeInscriptionParentV4BindingsPreserveFrozenRecipes(t *testing.T) {
	old, current := recipeInscriptionParentLookupBindings(), recipeInscriptionParentLookupBindings080()
	if len(old) != 3 || len(current) != 3 {
		t.Fatal("versioned relationship bindings unavailable")
	}
	for i, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		encoded, err := json.Marshal(current[i])
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("ordinary_parent_v4_binding=%s", encoded)
		raw, err := os.ReadFile(filepath.Join("recipes", "protocols", "bitmap-parcels-from-bitcoin-"+provider+".json"))
		if err != nil {
			t.Fatal(err)
		}
		d, err := parseRecipe(raw)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, lookup := range d.Lookups {
			if lookup.Source != "bitcoin.inscription_parent" {
				continue
			}
			binding := old[i]
			binding.Name = lookup.Name
			if binding != lookup || recipeInscriptionParentLookupVersion(&lookup) != 3 {
				t.Fatal("frozen protocol binding changed", provider)
			}
			found = true
		}
		if !found {
			t.Fatal("frozen relationship binding missing", provider)
		}
		if current[i].Provider != provider || current[i].Revision == old[i].Revision || current[i].SemanticHash == old[i].SemanticHash || recipeInscriptionParentLookupVersion(&current[i]) != 4 {
			t.Fatal("v4 reused frozen authority", provider)
		}
		changed := current[i]
		changed.SemanticHash = old[i].SemanticHash
		if recipeInscriptionParentLookupVersion(&changed) != 0 {
			t.Fatal("mixed producer revision admitted")
		}
		if _, err = compileRecipe(d); err != nil {
			t.Fatal("frozen ordinary document no longer compiles", provider, err)
		}
	}
}
