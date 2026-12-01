package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// These documents are generated and checked by test-recipe-flow.js. This tests
// the exact browser-generated AST through the production Go compiler/executor.
func flowFixture(t *testing.T, name string) recipeDefinition {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("recipes", "flows", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRecipeFlowRealBlockParity(t *testing.T) {
	ctx := context.Background()
	blocks := recipeCoordinatorSource(t)
	reference, _ := recipeDependencyReferenceBlock(t) // Authenticated real block 792435.
	blocks[reference.Height] = reference
	outputs, err := builtinOutputFactRecipes()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"transaction", "values", "scripts", "both", "fanout"} {
		t.Run(name, func(t *testing.T) {
			d := flowFixture(t, name)
			d.Origin = 0 // Include genesis in the differential fixture set.
			p, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			for _, block := range blocks {
				if name == "transaction" {
					checkLocatorRows(t, p, block, transactionLocatorFromBlock(block))
					continue
				}
				owned, err := recipeOrderedSourceFromBlock(ctx, block)
				if err != nil {
					t.Fatal(err)
				}
				rows := func(program *recipeProgram) []recipeRowProposal {
					var result []recipeRowProposal
					if err := program.evaluateOrderedSparseInto(ctx, owned.block, func(row recipeRowProposal) error { result = append(result, row); return nil }); err != nil {
						t.Fatal(err)
					}
					return result
				}
				actual := rows(p)
				if name == "fanout" {
					values, scripts := rows(outputs[0]), rows(outputs[1])
					if len(actual) != len(values)+len(scripts) {
						t.Fatal("fan-out count", len(actual))
					}
					for i, row := range actual {
						want := values[i/2]
						want.Table = "values"
						if i%2 != 0 {
							want = scripts[i/2]
							want.Table = "scripts"
						}
						if !reflect.DeepEqual(row, want) {
							t.Fatalf("fan-out mismatch: %v / %v", row, want)
						}
					}
				} else {
					i := map[string]int{"values": 0, "scripts": 1, "both": 2}[name]
					if !reflect.DeepEqual(actual, rows(outputs[i])) {
						t.Fatalf("output parity mismatch at %d", block.Height)
					}
				}
			}
		})
	}
}

func TestRecipeFlowBindingAndIdentity(t *testing.T) {
	d := flowFixture(t, "both")
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	without := d
	without.Flow = nil
	plain, err := compileRecipe(without)
	if err != nil || p.semanticHash() != plain.semanticHash() {
		t.Fatal("authoring metadata changed execution identity", err)
	}
	raw, _ := recipeMarshalDocument(d)
	before, _, err := recipeRegistryCompile(raw)
	if err != nil {
		t.Fatal(err)
	}
	d.Flow.Nodes[0].X += 30
	d.Flow.Nodes = append(d.Flow.Nodes, recipeFlowNode{ID: "unused", Kind: "retain", Table: "unused", Key: "ref"})
	raw, _ = recipeMarshalDocument(d)
	after, _, err := recipeRegistryCompile(raw)
	if err != nil || before.SemanticHash != after.SemanticHash || before.Revision == after.Revision {
		t.Fatal("layout/draft change must alter revision only", err)
	}
	for name, mutate := range map[string]func(*recipeDefinition){
		"AST drift":         func(d *recipeDefinition) { d.Tables[0].Name = "drift" },
		"source drift":      func(d *recipeDefinition) { d.Source = "bitcoin.transaction" },
		"version":           func(d *recipeDefinition) { d.Flow.Version = 2 },
		"unknown operation": func(d *recipeDefinition) { d.Flow.Nodes[1].Kind = "ord" },
		"type":              func(d *recipeDefinition) { d.Flow.Nodes[0].Source = "bitcoin.transaction" },
		"missing input":     func(d *recipeDefinition) { d.Flow.Edges = d.Flow.Edges[:1] },
		"cycle": func(d *recipeDefinition) {
			d.Flow.Edges = append(d.Flow.Edges, recipeFlowEdge{From: "fields", To: "source"})
		},
		"fields":             func(d *recipeDefinition) { d.Flow.Nodes[2].Fields = []string{"script"} },
		"no selected output": func(d *recipeDefinition) { d.Flow.Nodes[3].Enabled = false },
		"foreign config":     func(d *recipeDefinition) { d.Flow.Nodes[0].Table = "hidden" },
	} {
		t.Run(name, func(t *testing.T) {
			d := flowFixture(t, "both")
			mutate(&d)
			if _, err := compileRecipe(d); err == nil {
				t.Fatal("invalid graph accepted")
			}
		})
	}
}

func TestRecipeFlowPublicReviewedRun(t *testing.T) {
	ctx := context.Background()
	a := runTestApp(t)
	blocks := recipeCoordinatorSource(t)
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	var views []recipeRegistryView
	var choices []indexRunSelection
	for _, name := range []string{"transaction", "values", "scripts", "both", "fanout"} {
		d := flowFixture(t, name)
		raw, _ := recipeMarshalDocument(d)
		v := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", registryPayload(string(raw), "")))
		if !v.Runnable || v.Recipe.Flow == nil {
			t.Fatal("flow did not persist as runnable recipe", v)
		}
		views = append(views, v)
		choices = append(choices, indexRunSelection{Index: v.Recipe.ID, Armed: true})
	}
	one := int64(1)
	req := indexRunRequest{In: &one, Out: &one, Consumers: choices}
	for iteration := 0; iteration < 2; iteration++ {
		plan, err := a.planIndexRun(ctx, req)
		if err != nil || !plan.Ready || plan.RequiresGenesis {
			t.Fatal(plan, err)
		}
		if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
			t.Fatal(err)
		}
		done := waitRun(t, a)
		if done.Run.State != "complete" {
			t.Fatal(done.Run)
		}
		if iteration == 0 && done.Run.Counts.SourceReads != 1 {
			t.Fatal("shared acquisition", done.Run.Counts)
		}
		if iteration == 1 && done.Run.Counts.SourceReads != 0 {
			t.Fatal("saved coverage not reused", done.Run.Counts)
		}
	}
	for _, v := range views {
		out, _, err := a.readRecipeOutput(ctx, v.Recipe.ID, v.Revision, v.SemanticHash, 1, 0, 20, "")
		if err != nil || out["state"] != "covered" {
			t.Fatal(out, err)
		}
		want := 1
		if v.Recipe.ID == "flow-fanout" {
			want = 2
		}
		if len(out["rows"].([]recipeStoreRow)) != want {
			t.Fatal("retained rows", out)
		}
	}
}
