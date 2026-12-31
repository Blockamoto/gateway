package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testChoiceDefinition() streamDefinition {
	return streamDefinition{Format: indexLanguage, Name: "Output totals with history", Storage: "keyed", Table: "inputs+outputs",
		Functions: []string{`OPTION_BOOL("prune", "Prune replaced totals?", false)`, `OPTION_BOOL("rewards", "Include coinbase outputs?", true)`, `INCLUDE(mined) = !mined || OPTION("rewards")`, `KEEP(on) = !on`},
		Fields:    map[string]string{"output_when": "height > 0 && INCLUDE(coinbase)", "output_key": "0", "output_action": "write", "output_value": "old_value + value_sats", "retain": `KEEP(OPTION("prune"))`}}
}
func TestRecipeOptionValidation(t *testing.T) {
	d := testChoiceDefinition()
	x, e := compileIndex(d)
	if e != nil {
		t.Fatal(e)
	}
	if len(x.options) != 2 || !x.definition.Answers["rewards"] || x.definition.Answers["prune"] || d.Answers != nil {
		t.Fatal(x.definition.Answers)
	}
	out, e := compileIndex(x.definition)
	if e != nil || out.hash != x.hash {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(publicRecipe(t, "options"), x.definition) {
		t.Fatal("example differs")
	}
	for j, change := range []func(*streamDefinition){
		func(d *streamDefinition) { d.Functions = append(d.Functions, d.Functions[0]) },
		func(d *streamDefinition) { d.Fields["retain"] = `OPTION("missing")` },
		func(d *streamDefinition) { d.Answers = optionAnswers{"rewards": true} },
		func(d *streamDefinition) { d.Answers = optionAnswers{"rewards": true, "other": true} },
		func(d *streamDefinition) { d.Functions[0] = `OPTION_BOOL("prune","label",1)` },
		func(d *streamDefinition) { d.Functions[0] = `OPTION_BOOL("prune","a\nb",false)` },
		func(d *streamDefinition) { d.Functions = append(d.Functions, `OPTION_BOOL("unused","A spare",false)`) },
		func(d *streamDefinition) { d.Fields["retain"] = "old_value+coinbase" },
		func(d *streamDefinition) { d.Functions[0] = `OPTION_BOOL("prune","Include coinbase outputs?",false)` },
		func(d *streamDefinition) { d.Fields["output_when"] = `XOPTION("rewards")` },
	} {
		bad := testChoiceDefinition()
		change(&bad)
		if _, err := compileIndex(bad); err == nil {
			t.Fatalf("accepted invalid option %d", j)
		}
	}
	var a optionAnswers
	if json.Unmarshal([]byte(`{"x":null}`), &a) == nil {
		t.Fatal("accepted non-Boolean")
	}
}
func TestRecipeOptionsHistoryUndo(t *testing.T) {
	a, _, raw := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, raw, -1)
	headers, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	d := testChoiceDefinition()
	full := streamSave(t, h, d)
	d.Answers = optionAnswers{"prune": true, "rewards": true}
	lean := streamSave(t, h, d)
	d.Answers["rewards"] = false
	plain := streamSave(t, h, d)
	if full.Revision == lean.Revision || plain.Revision == lean.Revision || full.Path != lean.Path {
		t.Fatal("expected distinct revisions in a single physical store")
	}
	streamCall(t, h, "", streamQuery{Action: "save", Definition: &d, ID: lean.ID, Revision: lean.Revision}, 409, nil)
	zero := "0"
	change := int64(170)
	before := keyedQuery{Number: &zero, Before: &change}
	for _, c := range []streamCard{full, lean, plain} {
		recipePlay(t, a, h, c, 170, false)
	}
	check := func() {
		if !reflect.DeepEqual(readKeyedRows(t, h, full), readKeyedRows(t, h, lean)) {
			t.Fatal("different live results")
		}
		for _, c := range []streamCard{full, lean, plain} {
			expected := "855000000000"
			if c.Revision == plain.Revision {
				expected = "5000000000"
			}
			if r := recipeStatus(t, h, c); r.Sum != expected || r.Rows != 1 || r.Depth != 170 {
				t.Fatal(r)
			}
			prior := recipeLookup(t, h, c, before)
			if c.Revision == full.Revision {
				if len(prior.Entries) != 1 || prior.Entries[0].Value != "845000000000" || prior.Entries[0].Height != 169 {
					t.Fatal(prior)
				}
			} else if len(prior.Entries) != 0 {
				t.Fatal("pruned entry visible")
			}
		}
	}
	check()
	source := filepath.Join(a.dataDir, "indexes", "sources")
	detached := filepath.Join(a.dataDir, "offline")
	if e = os.Rename(source, detached); e != nil {
		t.Fatal(e)
	}
	streamReopen(t, a)
	check()
	fieldHeaders(t, a, headers, 164)
	for _, c := range []streamCard{full, lean, plain} {
		recipePlay(t, a, h, c, 164, false)
		expected := "820000000000"
		if c.Revision == plain.Revision {
			expected = "0"
		}
		if r := recipeStatus(t, h, c); r.Sum != expected {
			t.Fatal(r)
		}
		if c.Revision == full.Revision {
			p := windowPin(t, a)
			if err := p.bindProgram(c.ID, c.Revision); err != nil {
				t.Fatal(err)
			}
			if err := p.readCoins(t.Context(), func(db *tableStateDB, _ stateHead) error {
				if ok, e := db.db.Has(priorEntryKey(numericStateKey(0), 170), nil); ok || e != nil {
					return fmt.Errorf("disconnected archive entry retained: %v", e)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	streamReopen(t, a)
	if e = os.Rename(detached, source); e != nil {
		t.Fatal(e)
	}
	fieldHeaders(t, a, headers, 170)
	for _, c := range []streamCard{full, lean, plain} {
		recipePlay(t, a, h, c, 170, false)
	}
	check()
}
func TestRecipeOptionUnspentSpend(t *testing.T) {
	a, _, raw := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, raw, -1)
	d := publicRecipe(t, "unspent")
	d.Functions = append(d.Functions, `OPTION_BOOL("prune_spent","Prune spent output history?",false)`, `KEEP_SPENT(prune, spent) = !prune || !spent`)
	d.Fields["retain"] = `KEEP_SPENT(OPTION("prune_spent"),removed)`
	full := streamSave(t, h, d)
	if !reflect.DeepEqual(publicRecipe(t, "history"), full.Definition) {
		t.Fatal("example differs")
	}
	d.Answers = optionAnswers{"prune_spent": true}
	lean := streamSave(t, h, d)
	change := int64(170)
	out := uint32(0)
	q := keyedQuery{TxID: "0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9", Vout: &out, Before: &change}
	for _, c := range []streamCard{full, lean} {
		recipePlay(t, a, h, c, 170, false)
		r := recipeLookup(t, h, c, q)
		if r.Rows != 171 || r.Sum != "850000000000" || r.Depth != 170 {
			t.Fatal(r)
		}
		if c.Revision == full.Revision {
			if len(r.Entries) != 1 || r.Entries[0].Value != "5000000000" || r.Entries[0].Data == "" {
				t.Fatal(r)
			}
		} else if len(r.Entries) != 0 {
			t.Fatal("pruned spend saved")
		}
	}
	if !reflect.DeepEqual(readKeyedRows(t, h, full), readKeyedRows(t, h, lean)) {
		t.Fatal("live rows differ")
	}
}
