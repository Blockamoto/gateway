package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const workbenchRegisteredPath = "/api/v1/index/recipes/text/registered"

func workbenchTestEntry(t *testing.T, h http.Handler, method, query, body string) workbenchRegisteredRecipe {
	t.Helper()
	w := indexInterfaceCall(h, method, workbenchRegisteredPath+query, body)
	var response struct {
		Entry workbenchRegisteredRecipe `json:"entry"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Entry.Recipe == "" || response.Entry.Note == "" {
		t.Fatalf("%s %s: HTTP %d %s", method, query, w.Code, w.Body)
	}
	return response.Entry
}

func workbenchSaveBody(source string, parent workbenchRegisteredRecipe) string {
	body, _ := json.Marshal(workbenchRegisterRequest{Recipe: source, PreviousRevision: parent.Revision, PreviousSemanticHash: parent.SemanticHash})
	return string(body)
}

func TestWorkbenchRegisteredRecipeLifecycle(t *testing.T) {
	profile := t.TempDir()
	a := &app{dataDir: profile}
	h := indexInterfaceHandler(a)
	inventory := indexInterfaceCall(h, "GET", workbenchRegisteredPath, "")
	if inventory.Code != 200 || strings.TrimSpace(inventory.Body.String()) != `{"recipes":[]}` {
		t.Fatalf("empty picker: %d %s", inventory.Code, inventory.Body)
	}
	source := strings.Replace(builtinSatStateLines, "recipe sat-state", "recipe saved-sat-state", 1)
	source = "# exact CRLF comment · local trial  \r\n" + source + "\n\n"
	empty := workbenchRegisteredRecipe{}
	saved := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(source, empty))
	if saved.ID != "saved-sat-state" || saved.Recipe != source || !recipeStoreHashValid(saved.SemanticHash) || !recipeStoreHashValid(saved.Revision) {
		t.Fatalf("bad register result: %+v", saved)
	}
	// A freshly constructed app must reopen the committed definition.
	h = indexInterfaceHandler(&app{dataDir: profile})
	opened := workbenchTestEntry(t, h, "GET", "?id=saved-sat-state", "")
	if opened != saved {
		t.Fatalf("fresh app returned a different entry: %+v", opened)
	}
	list := indexInterfaceCall(h, "GET", workbenchRegisteredPath, "")
	var result struct{ Recipes []map[string]any }
	if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &result) != nil || len(result.Recipes) != 1 || len(result.Recipes[0]) != 5 ||
		result.Recipes[0]["id"] != saved.ID || result.Recipes[0]["revision"] != saved.Revision || result.Recipes[0]["semantic_hash"] != saved.SemanticHash ||
		result.Recipes[0]["title"] != saved.Title || result.Recipes[0]["runnable"] != saved.Runnable {
		t.Fatalf("picker content: %d %s", list.Code, list.Body)
	}
	first := registryView(t, indexInterfaceCall(h, "GET", "/api/v1/index/recipes?id=saved-sat-state", ""))
	if first.Revision != saved.Revision || first.SemanticHash != saved.SemanticHash || saved.Runnable != first.Runnable {
		t.Fatal("text recipe disagrees with the main registry")
	}
	comment := source + "# Keep an exact editable revision\r\n"
	newer := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(comment, saved))
	if newer.SemanticHash != saved.SemanticHash || newer.Revision == saved.Revision || newer.Recipe != comment {
		t.Fatal("comment change did not create a distinct revision with identical meaning")
	}
	idempotent := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(comment, newer))
	if idempotent != newer {
		t.Fatal("unchanged source created a new revision")
	}
	different := strings.Replace(comment, "range_subsidy(.height)", "range_subsidy(add_uint(.height, 1))", 1)
	for _, parent := range []workbenchRegisteredRecipe{empty, saved, {Revision: newer.Revision}, {Revision: newer.Revision, SemanticHash: strings.Repeat("0", 64)}} {
		response := indexInterfaceCall(h, "POST", workbenchRegisteredPath, workbenchSaveBody(different, parent))
		if response.Code != http.StatusConflict {
			t.Fatalf("accepted unreviewed revision: %d %s", response.Code, response.Body)
		}
	}
	changed := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(different, newer))
	if changed.Revision == newer.Revision || changed.SemanticHash == newer.SemanticHash {
		t.Fatal("semantic update did not replace the registered head")
	}
	prior := registryView(t, indexInterfaceCall(h, "GET", "/api/v1/index/recipes?id=saved-sat-state&revision="+saved.Revision, ""))
	if prior.RecipeJSON != first.RecipeJSON {
		t.Fatal("old revision changed after editing")
	}
	if files, err := os.ReadDir(filepath.Join(profile, "indexes")); err != nil || len(files) != 1 || files[0].Name() != "recipe-definitions-v1" ||
		a.indexRunLoaded || a.indexQueueLoaded || a.network != nil {
		t.Fatalf("registration wrote outside recipe definitions or admitted a run: %v, %v", files, err)
	}
}

func TestWorkbenchRegisteredPreservesImportedDocument(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	h := indexInterfaceHandler(a)
	raw := documentTestMixed()
	body, err := json.Marshal(map[string]string{"recipe_json": raw})
	if err != nil {
		t.Fatal(err)
	}
	original := registryView(t, indexInterfaceCall(h, "POST", "/api/v1/index/recipes", string(body)))
	opened := workbenchTestEntry(t, h, "GET", "?id=custom-one", "")
	if opened.Revision != original.Revision || opened.SemanticHash != original.SemanticHash || !opened.Runnable {
		t.Fatal("legacy document lost identity during formatting")
	}
	titleEdit := strings.Replace(opened.Recipe, "name Custom", "name A new title", 1)
	edited := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(titleEdit, opened))
	if edited.Title != "A new title" || edited.SemanticHash != opened.SemanticHash {
		t.Fatal("title changes must preserve meaning")
	}
	edit := strings.Replace(titleEdit, "text/plain", "image/png", 1)
	changed := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(edit, edited))
	if changed.SemanticHash == edited.SemanticHash || workbenchTestEntry(t, h, "GET", "?id=custom-one", "") != changed {
		t.Fatal("changed document did not reopen exactly")
	}
	current := registryView(t, indexInterfaceCall(h, "GET", "/api/v1/index/recipes?id=custom-one", ""))
	for _, fragment := range []string{`"future": {"exponent":1e+00,"escaped":"\u0061"}`, `"foreign" : { "n" : 1.00, "escaped" : "\u0061", "big":18446744073709551616 }`, `"tail": -0`} {
		if !strings.Contains(current.RecipeJSON, fragment) {
			t.Fatalf("foreign namespace changed: %s", fragment)
		}
	}
	historical := registryView(t, indexInterfaceCall(h, "GET", "/api/v1/index/recipes?id=custom-one&revision="+original.Revision, ""))
	if historical.RecipeJSON != raw {
		t.Fatal("workbench rewrote imported history")
	}
}

func TestWorkbenchRegisteredRejectsMismatchedMetadata(t *testing.T) {
	original, _, err := recipeRegistryCompile([]byte(registryRecipe))
	if err != nil {
		t.Fatal(err)
	}
	source, err := formatRecipeLines(original.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ from, to string }{{"text/plain", "image/png"}, {"custom-one", "other-id"}, {"name Custom", "name Something Else"}} {
		replaced := strings.Replace(source, tc.from, tc.to, 1)
		quoted, _ := json.Marshal(replaced)
		mixed := strings.Replace(registryRecipe, `"gateway":{`, `"gateway":{"`+workbenchTextMember+`":`+string(quoted)+`,`, 1)
		h := indexInterfaceHandler(&app{dataDir: t.TempDir()})
		registryView(t, indexInterfaceCall(h, "POST", "/api/v1/index/recipes", registryPayload(mixed, "")))
		w := indexInterfaceCall(h, "GET", workbenchRegisteredPath+"?id=custom-one", "")
		if w.Code != http.StatusConflict || strings.Contains(w.Body.String(), `"entry"`) {
			t.Fatalf("returned stale editor source: %d %s", w.Code, w.Body)
		}
	}
}

func TestWorkbenchRegisteredGuardsAndLargeSource(t *testing.T) {
	h := indexInterfaceHandler(&app{dataDir: t.TempDir()})
	for _, tc := range []struct {
		method, query, body string
		code                int
	}{
		{"POST", "", `{"Recipe":"x"}`, 400}, {"POST", "", `{"recipe":"a","recipe":"b"}`, 400},
		{"POST", "", `{"recipe":"\ud800"}`, 400}, {"POST", "", `{}{}`, 400}, {"POST", "", `{"recipe":"bad text"}`, 400},
		{"POST", "", workbenchSaveBody(builtinSatStateLines, workbenchRegisteredRecipe{}), 400},
		{"POST", "?id=wrong", "{}", 400}, {"GET", "?id=", "", 400}, {"GET", "?id=x&id=y", "", 400},
		{"GET", "?id=bad%2Fid", "", 400}, {"GET", "?other=x", "", 400}, {"GET", "?id=absent", "", 404},
		{"DELETE", "", "{}", 405},
	} {
		if w := indexInterfaceCall(h, tc.method, workbenchRegisteredPath+tc.query, tc.body); w.Code != tc.code {
			t.Fatalf("%s %s: got %d, expected %d: %s", tc.method, tc.query, w.Code, tc.code, w.Body)
		}
	}
	source := "#" + strings.Repeat("x", 1<<20) + "\n" + strings.Replace(builtinSatStateLines, "recipe sat-state", "recipe sizable-source", 1)
	created := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(source, workbenchRegisteredRecipe{}))
	if len(created.Recipe) != len(source) {
		t.Fatal("large valid source was truncated at the default request guard")
	}
}

func TestWorkbenchRegisteredKeepsFlowLayoutOnTitleEdit(t *testing.T) {
	h := indexInterfaceHandler(&app{dataDir: t.TempDir()})
	raw, err := os.ReadFile("recipes/flows/transaction.json")
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"recipe_json": string(raw)})
	if err != nil {
		t.Fatal(err)
	}
	before := registryView(t, indexInterfaceCall(h, "POST", "/api/v1/index/recipes", string(body)))
	if before.Recipe.Flow == nil {
		t.Fatal("flow fixture is missing the authoring graph")
	}
	opened := workbenchTestEntry(t, h, "GET", "?id="+before.Recipe.ID, "")
	source := "# New note\n" + strings.Replace(opened.Recipe, "name "+before.Recipe.Name, "name Saved flow layout", 1)
	edited := workbenchTestEntry(t, h, "POST", "", workbenchSaveBody(source, opened))
	current := registryView(t, indexInterfaceCall(h, "GET", "/api/v1/index/recipes?id="+before.Recipe.ID, ""))
	beforeGraph, _ := json.Marshal(before.Recipe.Flow)
	afterGraph, _ := json.Marshal(current.Recipe.Flow)
	if string(beforeGraph) != string(afterGraph) || edited.SemanticHash != before.SemanticHash || current.Recipe.Name != "Saved flow layout" {
		t.Fatal("title and comment edit changed the graph")
	}
}
