package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func documentTestMixed() string {
	recipe := strings.Replace(registryRecipe, `"gateway":{`, `"gateway":{"future": {"exponent":1e+00,"escaped":"\u0061"},`, 1)
	return "\n {\n  \"foreign\" : { \"n\" : 1.00, \"escaped\" : \"\\u0061\", \"big\":18446744073709551616 },\n  \"id\": [true,null],\n  " + strings.TrimPrefix(strings.TrimSuffix(recipe, "}"), "{") + ",\n  \"tail\": -0\n }\n"
}

func TestRecipeDocumentOnlyCleanNamespaceAccepted(t *testing.T) {
	document, err := recipeReadDocument([]byte(documentTestMixed()))
	if err != nil || document.Definition.ID != "custom-one" || document.Definition.Format != "gateway-recipe" || document.Definition.Version != 1 {
		t.Fatal("valid independent namespaces rejected", err)
	}
	if string(document.JSON) != documentTestMixed() || !bytes.Contains(document.RecipeJSON, []byte(`"source":"bitcoin.reveal"`)) {
		t.Fatal("document spans changed")
	}
	flat, _ := json.Marshal(document.Definition)
	invalid := map[string]string{
		"flat":                  string(flat),
		"old JSON text wrapper": `{"gateway":{"recipe":{"version":1,"json":"{}"}}}`,
		"old typed wrapper":     `{"gateway":{"recipe":{"version":2,"definition":{},"json":"{}"}}}`,
		"second authority":      strings.Replace(registryRecipe, "{", `{"format":"gateway-recipe",`, 1),
		"inner format":          strings.Replace(registryRecipe, `"version":1`, `"format":"gateway-recipe","version":1`, 1),
		"inner case format":     strings.Replace(registryRecipe, `"version":1`, `"Format":"gateway-recipe","version":1`, 1),
		"no gateway":            `{}`,
		"no recipe":             `{"gateway":{}}`,
		"null gateway":          `{"gateway":null}`,
		"array recipe":          `{"gateway":{"recipe":[]}}`,
		"case gateway":          strings.Replace(registryRecipe, `"gateway"`, `"Gateway"`, 1),
		"case alias gateway":    strings.Replace(registryRecipe, "{", `{"Gateway":{},`, 1),
		"case recipe":           strings.Replace(registryRecipe, `"recipe"`, `"Recipe"`, 1),
		"case source":           strings.Replace(registryRecipe, `"source"`, `"Source"`, 1),
		"duplicate recipe":      strings.Replace(registryRecipe, `"recipe":`, `"recipe":{},"recipe":`, 1),
		"duplicate unknown":     strings.Replace(registryRecipe, "{", `{"foreign":1,"foreign":2,`, 1),
		"null version":          strings.Replace(registryRecipe, `"version":1`, `"version":null`, 1),
		"decimal version":       strings.Replace(registryRecipe, `"version":1`, `"version":1.0`, 1),
		"exponent version":      strings.Replace(registryRecipe, `"version":1`, `"version":1e0`, 1),
		"unknown version":       strings.Replace(registryRecipe, `"version":1`, `"version":2`, 1),
		"extra source":          registryRecipe + `{}`,
		"surrogate":             strings.Replace(registryRecipe, `"Custom"`, `"\ud800"`, 1),
	}
	for name, raw := range invalid {
		t.Run(name, func(t *testing.T) {
			if _, err := parseRecipe([]byte(raw)); err == nil {
				t.Fatal("invalid primary document accepted")
			}
		})
	}
	private, err := parseRecipeDefinition(flat)
	if err != nil || private.ID != document.Definition.ID {
		t.Fatal("internal AST decoder changed", err)
	}
	_, err = parseRecipe([]byte(strings.Replace(registryRecipe, `"source"`, `"Source"`, 1)))
	var diagnostic *recipeDiagnostic
	if !errors.As(err, &diagnostic) || diagnostic.Pointer != "/gateway/recipe/Source" {
		t.Fatal("diagnostic does not address the actual document", err)
	}
}

func TestRecipeDocumentMarshalAndCompilerIsolation(t *testing.T) {
	d, err := parseRecipe([]byte(registryRecipe))
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := recipeMarshalDocument(p.definition)
	if err != nil || bytes.Contains(raw, []byte(`"format"`)) {
		t.Fatal("public document has an internal format field", err)
	}
	document, err := recipeReadDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := compileRecipe(document.Definition)
	if err != nil || p.semanticHash() != again.semanticHash() {
		t.Fatal("document representation changed interpreter meaning", err)
	}
	bad := strings.Replace(registryRecipe, `"bitcoin.reveal"`, `"bitcoin.unsupported"`, 1)
	_, _, err = recipeRegistryCompile([]byte(bad))
	var diagnostic *recipeDiagnostic
	if !errors.As(err, &diagnostic) || !strings.HasPrefix(diagnostic.Pointer, "/gateway/recipe/") {
		t.Fatal("compiler diagnostic does not address primary JSON", err)
	}
}

func TestRecipeDocumentRegistryPreservesExactBytesAndNamespaces(t *testing.T) {
	raw := strings.Replace(documentTestMixed(), `"ref":{"field":["ref"]}`, `"ref":{"field":["ref"]},"value":{"literal":{"z":-0,"a":[1.00,1e0,9007199254740993,18446744073709551616]}}`, 1)
	first, stored, err := recipeRegistryCompile([]byte(raw))
	if err != nil || first.RecipeJSON != raw || string(stored) != raw || first.JSONSHA256 != recipeStoreHash([]byte(raw)) || first.Revision != recipeRegistryRevisionHash(first.SemanticHash, []byte(raw)) {
		t.Fatal("compile changed authoritative document bytes", err)
	}
	expectedDefinition, _ := json.Marshal(first.Recipe)
	first.Recipe.Tables[0].Name = "caller-mutation"
	stored[0] = '!'
	warm, restored, err := recipeRegistryCompile([]byte(raw))
	warmDefinition, _ := json.Marshal(warm.Recipe)
	if err != nil || string(restored) != raw || !bytes.Equal(warmDefinition, expectedDefinition) {
		t.Fatal("memo leaked mutation or changed compiler-normalized DTO", err)
	}
	root := t.TempDir()
	saved, err := recipeRegistrySave(context.Background(), root, warm, restored, "", "")
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := recipeRegistryDir(root, warm.Recipe.ID)
	disk, err := os.ReadFile(filepath.Join(dir, "revisions", saved.Revision+".json"))
	if err != nil || string(disk) != raw {
		t.Fatal("save rewrote document", err)
	}
	read, err := recipeRegistryRead(root, saved.Recipe.ID, saved.Revision)
	if err != nil || read.RecipeJSON != raw || read.Revision != saved.Revision || read.SemanticHash != saved.SemanticHash {
		t.Fatal("reopen changed document identity", err)
	}
	literal := read.Recipe.Steps[len(read.Recipe.Steps)-1].Row["value"].Literal
	if string(literal) != `{"z":-0,"a":[1.00,1e0,9007199254740993,18446744073709551616]}` {
		t.Fatal("compiler changed exact executable literal tokens", string(literal))
	}
	changedSpelling := strings.Replace(raw, `"a":[1.00`, `"a":[1.0`, 1)
	spellingView, _, err := recipeRegistryCompile([]byte(changedSpelling))
	if err != nil || spellingView.SemanticHash == saved.SemanticHash {
		t.Fatal("raw literal spelling is part of the current execution fingerprint", err)
	}
	program, err := compileRecipe(read.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := program.evaluate(map[string]any{"ref": "row-one", "content_type": "text/plain"})
	if err != nil || len(rows["items"]) != 1 {
		t.Fatal("saved nested recipe did not execute", err)
	}
	changed := strings.Replace(raw, `"n" : 1.00`, `"n" : 2.00`, 1)
	other, otherBytes, err := recipeRegistryCompile([]byte(changed))
	if err != nil || other.SemanticHash != saved.SemanticHash || other.Revision == saved.Revision || other.JSONSHA256 == saved.JSONSHA256 {
		t.Fatal("independent namespace affected execution or escaped revision binding", err)
	}
	if _, err = recipeRegistrySave(context.Background(), root, other, otherBytes, "", ""); err == nil {
		t.Fatal("namespace edit bypassed revision compare-and-swap")
	}
	if _, err = recipeRegistrySave(context.Background(), root, other, otherBytes, saved.SemanticHash, saved.Revision); err != nil {
		t.Fatal(err)
	}
	prior, err := recipeRegistryRead(root, saved.Recipe.ID, saved.Revision)
	if err != nil || prior.RecipeJSON != raw {
		t.Fatal("explicit edit changed previous immutable revision", err)
	}
	otherProgram, err := compileRecipe(other.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	otherRows, err := otherProgram.evaluate(map[string]any{"ref": "row-one", "content_type": "text/plain"})
	if err != nil || !reflect.DeepEqual(rows, otherRows) {
		t.Fatal("namespace changed executable literal values", err)
	}
}

func TestRecipeDocumentHTTPBudgetAndValidationDoNotStartWork(t *testing.T) {
	root := t.TempDir()
	a := &app{dataDir: root}
	h := indexInterfaceHandler(a)
	raw := strings.Replace(registryRecipe, "{", `{"foreign":"`+strings.Repeat("<", 220<<10)+`",`, 1)
	body, _ := json.Marshal(map[string]string{"recipe_json": raw})
	if len(raw) >= recipeRegistryMaxDocumentBytes || len(body) <= 1<<20 {
		t.Fatal("invalid escaped-request budget fixture")
	}
	response := indexInterfaceCall(h, "POST", "/api/v1/index/recipes/validate", string(body))
	if response.Code != http.StatusOK {
		t.Fatal("bounded exact document rejected due to quoting overhead", response.Code, response.Body.String())
	}
	var view recipeRegistryView
	if json.Unmarshal(response.Body.Bytes(), &view) != nil || view.RecipeJSON != raw || view.JSONSHA256 != recipeStoreHash([]byte(raw)) {
		t.Fatal("HTTP validation changed exact source")
	}
	for _, bad := range []string{
		`{"Recipe_json":` + string(body[len(`{"recipe_json":`):]),
		`{"recipe_json":null}`, `{"recipe_json":"{}","unexpected":true}`,
		`{"recipe_json":"{}","recipe_json":"{}"}`,
	} {
		if response = indexInterfaceCall(h, "POST", "/api/v1/index/recipes/validate", bad); response.Code != http.StatusBadRequest {
			t.Fatal("nonexact request accepted", response.Code)
		}
	}
	if response = indexInterfaceCall(h, "POST", "/api/v1/index/recipes/validate?unexpected=1", string(body)); response.Code != http.StatusBadRequest {
		t.Fatal("unexpected request query accepted", response.Code)
	}
	oversized := strings.Repeat(" ", recipeRegistryMaxDocumentBytes) + registryRecipe
	if _, _, err := recipeRegistryCompile([]byte(oversized)); err == nil {
		t.Fatal("document-size budget bypassed")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 || a.network != nil || a.indexRunLoaded || a.indexQueueLoaded {
		t.Fatal("validation started work or wrote profile state", err)
	}
}

func TestRecipeDocumentMemoCountsPrivateASTBytes(t *testing.T) {
	memo := newRecipeRegistryCompileMemo(2, 10)
	memo.putCompiled("a", "doc", "semantic", "ast")
	memo.putCompiled("b", "doc2", "semantic", "ast2")
	if _, _, _, ok := memo.getCompiled("a"); ok {
		t.Fatal("private AST escaped the retained-byte bound")
	}
	if memo.bytes != 8 {
		t.Fatal("wrong retained-byte accounting", memo.bytes)
	}
	memo.putCompiled("oversized", "doc", "semantic", strings.Repeat("x", 10))
	if _, _, _, ok := memo.getCompiled("oversized"); ok {
		t.Fatal("oversized combined entry retained")
	}
}

func TestRecipeDocumentPrettyProgramAndExecutableBudgetsAreSeparate(t *testing.T) {
	raw, err := os.ReadFile("recipes/protocols/ord-parent-satpoint-replay-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	d.ID = "document-pretty-program"
	compact, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, compact, "", "  "); err != nil {
		t.Fatal(err)
	}
	if pretty.Len() <= recipeRegistryMaxRequest || pretty.Len() > recipeRegistryMaxDocumentBytes {
		t.Fatal("public pretty-document fixture no longer exercises separate budgets", pretty.Len())
	}
	view, stored, err := recipeRegistryCompile(pretty.Bytes())
	if err != nil || !bytes.Equal(stored, pretty.Bytes()) {
		t.Fatal("valid formatted public program rejected or compacted", err)
	}
	root := t.TempDir()
	if _, err = recipeRegistrySave(context.Background(), root, view, stored, "", ""); err != nil {
		t.Fatal(err)
	}
	read, err := recipeRegistryRead(root, view.Recipe.ID, view.Revision)
	if err != nil || read.RecipeJSON != pretty.String() || read.SemanticHash != view.SemanticHash {
		t.Fatal("large exact document could not reopen", err)
	}
	tooLargeProgram := strings.Replace(registryRecipe, `"ref":{"field":["ref"]}`, `"ref":{"field":["ref"]},"value":{"literal":"`+strings.Repeat("x", recipeRegistryMaxRequest)+`"}`, 1)
	if len(tooLargeProgram) >= recipeRegistryMaxDocumentBytes {
		t.Fatal("bad executable-budget fixture")
	}
	if _, _, err = recipeRegistryCompile([]byte(tooLargeProgram)); err == nil || !strings.Contains(err.Error(), "compiled recipe exceeds size limit") {
		t.Fatal("larger document budget widened executable admission", err)
	}
}

func TestRecipeDocumentPublicCatalogueUsesPrimaryNamespace(t *testing.T) {
	count := 0
	err := filepath.WalkDir("recipes", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "candidates" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".json" || entry.Name() == "program-cases.json" {
			return nil
		}
		count++
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			document, err := recipeReadDocument(raw)
			if err != nil || !bytes.Equal(document.JSON, raw) {
				t.Fatal("public recipe is not a clean primary document", err)
			}
			program, err := compileRecipe(document.Definition)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := recipeMarshalDocument(program.definition)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parseRecipe(encoded)
			if err != nil {
				t.Fatal(err)
			}
			again, err := compileRecipe(parsed)
			if err != nil || again.semanticHash() != program.semanticHash() {
				t.Fatal("public export changed interpreter meaning", err)
			}
		})
		return nil
	})
	if err != nil || count < 55 {
		t.Fatal("public catalogue inventory incomplete", count, err)
	}
	t.Logf("Compiled all %d public namespaced recipe documents", count)
}

func TestRecipeDocumentBuiltinResolutionRetainsReservedIDFence(t *testing.T) {
	for _, id := range []string{"utxo-state", bitmapStandardDistrictID} {
		t.Run(id, func(t *testing.T) {
			var revision, semantic string
			var err error
			if id == "utxo-state" {
				revision, semantic, err = recipeNativeUTXORevision()
			} else {
				revision, semantic, err = recipeNativeBitmapDistrictRevision()
			}
			if err != nil {
				t.Fatal(err)
			}
			dep := recipeDependency{Scope: "builtin", Instance: id, Revision: revision, SemanticHash: semantic}
			resolved, err := recipeResolveBuiltinDefinition(dep)
			if err != nil || resolved.ID != id || resolved.Revision != revision || resolved.SemanticHash != semantic {
				t.Fatal("approved installed dependency failed resolution", err)
			}
			if _, err = recipeReadDocument([]byte(resolved.DefinitionJSON)); err != nil {
				t.Fatal("builtin description does not use the primary namespace", err)
			}
			if _, _, err = recipeRegistryCompile([]byte(resolved.DefinitionJSON)); err == nil {
				t.Fatal("builtin resolver weakened public reserved-ID admission")
			}
			for _, field := range []string{"scope", "revision", "semantic"} {
				invalid := dep
				switch field {
				case "scope":
					invalid.Scope = "saved"
				case "revision":
					invalid.Revision = strings.Repeat("a", 64)
				case "semantic":
					invalid.SemanticHash = strings.Repeat("a", 64)
				}
				if _, err = recipeResolveBuiltinDefinition(invalid); err == nil {
					t.Fatal("mismatched builtin pin accepted", field)
				}
			}
			original, _ := json.Marshal(resolved.Definition)
			resolved.Definition.Tables[0].Name = "caller-mutation"
			if len(resolved.Definition.Ordered) != 0 {
				resolved.Definition.Ordered[0] = '!'
			}
			again, err := recipeResolveBuiltinDefinition(dep)
			reloaded, _ := json.Marshal(again.Definition)
			if err != nil || !bytes.Equal(original, reloaded) {
				t.Fatal("resolved DTO aliases the installed builtin", err)
			}
		})
	}
}
