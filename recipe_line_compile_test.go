package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecipeLineSatBuiltinsMatchFrozenPrograms(t *testing.T) {
	native, err := builtinSatRecipes()
	if err != nil {
		t.Fatal(err)
	}
	for index, tc := range []struct {
		lines    string
		document []byte
	}{{builtinSatStateLines, builtinSatStateJSON}, {builtinSatRangesLines, builtinSatRangesJSON}} {
		d, err := parseRecipe(tc.document)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := compileRecipe(d)
		if err != nil {
			t.Fatal(err)
		}
		shown, err := formatRecipeLines(d)
		if err != nil || shown != strings.ReplaceAll(tc.lines, "\r\n", "\n") {
			t.Fatalf("%s line text diverges: %v", d.ID, err)
		}
		if native[index].semanticHash() != ref.semanticHash() {
			t.Fatalf("%s native semantics changed", d.ID)
		}
		doc, err := recipeLinesDocument(tc.lines)
		if err != nil {
			t.Fatal(err)
		}
		imported, err := parseRecipe(doc)
		if err != nil {
			t.Fatal(err)
		}
		p, err := compileRecipe(imported)
		if err != nil || p.semanticHash() != ref.semanticHash() {
			t.Fatalf("%s public round trip: %v", d.ID, err)
		}
	}
}

func TestRecipeLineSatEditChangesExecutedAllocation(t *testing.T) {
	for _, tc := range []struct {
		source string
		first  uint64
	}{
		{builtinSatStateLines, 0},
		{strings.Replace(builtinSatStateLines, "range_subsidy(.height)", "range_subsidy(add_uint(.height, 1))", 1), firstSatAtHeight(1)},
	} {
		p, err := compileRecipeLines(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		s, err := openIndexStore(t.TempDir(), "sat-state")
		if err != nil {
			t.Fatal(err)
		}
		s.recipeSatPrivate, s.satRecipe = true, p
		block := utxoFixtureBlock(0, "", utxoFixtureCoinbase(861234, subsidyAtHeight(0)))
		inventory, err := extractInscriptionOccurrences(block)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := s.deriveSat077Block(block, &inventory)
		if err != nil {
			t.Fatal(err)
		}
		editor := newSatEditor077(context.Background(), s, *snapshot)
		o, found, err := editor.output(outputCoordinate(0, 0, 0))
		if err != nil || !found || len(o.Ranges) != 1 || o.Ranges[0].Start != tc.first || o.Ranges[0].End != tc.first+subsidyAtHeight(0) {
			t.Fatalf("wrong computed allocation for first sat %d: %+v, %v", tc.first, o.Ranges, err)
		}
	}
}

func TestRecipeLineCompilerRejectsInvalidEdits(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"  if eq(.kind", "   if eq(.kind"},
		{"for events", "for nonsense"},
		{"range_subsidy(.height)", "range_subsidy(.unknown)"},
		{"range_subsidy(.height)", "range_subsidy(.height, .height)"},
		{"range_subsidy(.height)", "range_subsidy(18446744073709551616)"},
		{"{height: .height}", "{height: .height, height: 1}"},
		{"table outputs by outpoint", "table outputs"},
		{"origin 0", "origin 0\norigin 1"},
		{"origin 0", "origin 3"},
		{"range_subsidy(.height)", "range_subsidy(.height) oh"},
	} {
		_, err := compileRecipeLines(strings.Replace(builtinSatStateLines, tc.before, tc.after, 1))
		if err == nil {
			t.Errorf("accepted %q", tc.after)
		}
	}
}

func TestRecipeLineOrderedCatalogueSemantics(t *testing.T) {
	for _, dir := range []string{"builtins", "protocols", "core"} {
		files, err := filepath.Glob(filepath.Join("recipes", dir, "*.json"))
		if err != nil || len(files) == 0 {
			t.Fatal(dir, err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			d, err := parseRecipe(raw)
			if err != nil {
				t.Fatal(file, err)
			}
			t.Run(dir+"/"+filepath.Base(file), func(t *testing.T) {
				ref, err := compileRecipe(d)
				if err != nil {
					t.Fatal(err)
				}
				text, err := formatRecipeLines(d)
				if err != nil {
					t.Fatal(err)
				}
				got, err := compileRecipeLines(text)
				if err != nil {
					t.Fatal(err)
				}
				if got.semanticHash() != ref.semanticHash() {
					t.Fatalf("compiled fingerprint changed: %s vs %s", got.semanticHash(), ref.semanticHash())
				}
			})
		}
	}
}
