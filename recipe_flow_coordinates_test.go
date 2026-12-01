package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRecipeFlowSignedCoordinatesPreserveExecution(t *testing.T) {
	cases := []recipeDefinition{flowFixture(t, "both")}
	raw, err := os.ReadFile("recipes/flows/program-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var programs []struct {
		Definition json.RawMessage `json:"definition"`
	}
	if err = json.Unmarshal(raw, &programs); err != nil {
		t.Fatal(err)
	}
	for _, example := range programs {
		d, err := parseRecipe(example.Definition)
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, d)
	}
	for _, d := range cases {
		t.Run(d.ID, func(t *testing.T) {
			baseline, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			for i := range d.Flow.Nodes {
				d.Flow.Nodes[i].X = -9000000 + i*501
				d.Flow.Nodes[i].Y = 9000000 - i*1001
			}
			updated, err := compileRecipe(d)
			if err != nil || baseline.semanticHash() != updated.semanticHash() {
				t.Fatal("layout changed execution", err)
			}
			raw, err := recipeMarshalDocument(d)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := parseRecipe(raw)
			if err != nil || loaded.Flow.Nodes[0].X != -9000000 || loaded.Flow.Nodes[0].Y != 9000000 {
				t.Fatal("signed layout did not round trip", err)
			}
			for _, invalid := range []int{-recipeFlowCoordinateLimit - 1, recipeFlowCoordinateLimit + 1} {
				loaded.Flow.Nodes[0].X = invalid
				if _, err := compileRecipe(loaded); err == nil {
					t.Fatal("unsafe coordinate accepted", invalid)
				}
			}
		})
	}
}
