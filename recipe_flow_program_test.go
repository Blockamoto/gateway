package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRecipeFlowProgramBrowserParity(t *testing.T) {
	raw, err := os.ReadFile("recipes/flows/program-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		File       string          `json:"file"`
		Definition json.RawMessage `json:"definition"`
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 30 {
		t.Fatalf("expected all 27 native and 3 core recipes, got %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.File, func(t *testing.T) {
			raw, err := os.ReadFile(c.File)
			if err != nil {
				t.Fatal(err)
			}
			original, err := parseRecipe(raw)
			if err != nil {
				t.Fatal(err)
			}
			baseline, err := compileRecipe(original)
			if err != nil {
				t.Fatal(err)
			}
			definition, err := parseRecipe(c.Definition)
			if err != nil {
				t.Fatal(err)
			}
			graph, err := compileRecipe(definition)
			if err != nil {
				t.Fatal(err)
			}
			if baseline.semanticHash() != graph.semanticHash() {
				t.Fatal("graph adoption changed executable identity")
			}
			definition.Flow.Nodes[0].X += 17
			moved, err := compileRecipe(definition)
			if err != nil {
				t.Fatal(err)
			}
			if moved.semanticHash() != baseline.semanticHash() {
				t.Fatal("layout changed executable identity")
			}
			definition.Tables[0].Key += "changed"
			if _, err = compileRecipe(definition); err == nil {
				t.Fatal("graph/AST drift accepted")
			}
		})
	}
}

func TestRecipeFlowProgramRejectsKnownTypesAndStateSelection(t *testing.T) {
	raw, err := os.ReadFile("recipes/flows/program-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		File       string
		Definition json.RawMessage
	}
	_ = json.Unmarshal(raw, &cases)
	for _, c := range cases {
		definition, err := parseRecipe(c.Definition)
		if err != nil {
			t.Fatal(err)
		}
		if c.File == "recipes/core/bitcoin-script-tokens.json" {
			for _, n := range definition.Flow.Nodes {
				if n.Kind != "call" || n.Function != "script_tokens" {
					continue
				}
				for _, e := range definition.Flow.Edges {
					if e.To != n.ID || e.ToPort != "arg:0" {
						continue
					}
					for j, f := range definition.Flow.Nodes {
						if f.ID == e.From {
							definition.Flow.Nodes[j].Path = []string{"height"}
						}
					}
				}
			}
			if _, err := recipeFlowDerive(definition.ID, definition.Name, definition.Origin, definition.Flow); err == nil {
				t.Fatal("uint accepted as script bytes")
			}
		}
		if c.File == "recipes/core/bitcoin-input-state.json" {
			for i, n := range definition.Flow.Nodes {
				if n.Kind == "table" {
					definition.Flow.Nodes[i].Enabled = false
				}
			}
			if _, err := recipeFlowDerive(definition.ID, definition.Name, definition.Origin, definition.Flow); err == nil {
				t.Fatal("disabled state table accepted")
			}
		}
	}
}

// The server independently binds the editor's resource profile and builder
// wiring. A valid AST must not hide different behavior behind an old graph.
func TestRecipeFlowProgramStreamingAdmission(t *testing.T) {
	load := func(t *testing.T) recipeDefinition {
		t.Helper()
		d, err := parseRecipe(nativeInventoryBitcoinJSON)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := load(t)
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	d.Flow = nil
	plain, err := compileRecipe(d)
	if err != nil || plain.semanticHash() != p.semanticHash() {
		t.Fatal("authoring graph changed streaming executable identity", err)
	}
	for _, change := range []string{"definition-profile", "source-profile", "builder-kind", "freeze-result"} {
		t.Run(change, func(t *testing.T) {
			d := load(t)
			changed := false
			if change == "definition-profile" {
				d.ExecutionProfile = ""
				changed = true
			} else {
				for i := range d.Flow.Nodes {
					n := &d.Flow.Nodes[i]
					switch {
					case change == "source-profile" && n.Kind == "source":
						n.ExecutionProfile = ""
					case change == "builder-kind" && n.Op == "builder_begin":
						if n.BuilderKind == "list" {
							n.BuilderKind = "bytes"
						} else {
							n.BuilderKind = "list"
						}
					case change == "freeze-result" && n.Op == "builder_freeze":
						n.As += "_changed"
					default:
						continue
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("test did not modify its target")
			}
			if _, err := compileRecipe(d); err == nil {
				t.Fatal("streaming graph/AST drift accepted")
			}
		})
	}
	raw, err := os.ReadFile("recipes/core/bitcoin-input-state.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err = parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	d.Flow = nil
	old, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	d.ExecutionProfile = recipeOrderedStreamingProfile
	streaming, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	if old.semanticHash() == streaming.semanticHash() {
		t.Fatal("explicit resource profile reused the old executable identity")
	}
}
