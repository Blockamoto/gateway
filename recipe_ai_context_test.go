package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRecipeAIContextCurrentCompilerReference(t *testing.T) {
	context, err := buildRecipeAIContext()
	if err != nil {
		t.Fatal(err)
	}
	if context.PackageVersion != 1 || context.StandardVersion != 1 || context.ApplicationVersion != appVersion || !validHash(context.ContextSHA256) || !validHash(context.SourceSHA256) {
		t.Fatal("missing bounded version/source identity")
	}
	if !reflect.DeepEqual(context.Catalogue, recipeCatalogue()) {
		t.Fatal("context diverges from installed capabilities")
	}
	if context.Limits["public_document_bytes"] != recipeMaxDefinitionBytes || context.Limits["registry_compiled_admission_bytes"] != recipeRegistryMaxRequest || context.Limits["flow_coordinate_abs_max"] != recipeFlowCoordinateLimit {
		t.Fatal("drifting limits", context.Limits)
	}
	if len(context.Examples) < 4 {
		t.Fatal("insufficient complete examples")
	}
	for _, example := range context.Examples {
		t.Run(example.Name, func(t *testing.T) {
			d, err := parseRecipe(example.Recipe)
			if err != nil || d.Flow != nil || !strings.HasPrefix(d.ID, "example-") {
				t.Fatal("example is not a public portable document", err)
			}
			program, err := compileRecipe(d)
			if err != nil || program.semanticHash() != example.SemanticHash {
				t.Fatal("example does not match current compiler", err)
			}
			if _, _, err := recipeRegistryCompile(example.Recipe); err != nil {
				t.Fatal("example cannot be validated by registry", err)
			}
		})
	}
	for _, phrase := range []string{"gateway.recipe", "Scalar sparse recipes", "Typed event programs", "function_sets", "same_block", "JSON pointer", "source unit", "semantic", "not proof", "Locally compiled complete public examples"} {
		if !strings.Contains(context.BuildContextMarkdown, phrase) || !strings.Contains(context.LearnContextMarkdown, phrase) {
			t.Fatal("portable reference omitted", phrase)
		}
	}
	if !strings.Contains(context.BuildContextMarkdown, "Return only one complete JSON document") || !strings.Contains(context.LearnContextMarkdown, "ordinary explanatory prose") || strings.Contains(context.LearnContextMarkdown, "Return only one complete JSON document") {
		t.Fatal("build/teaching modes conflated")
	}
	for _, phrase := range []string{"File, Edit, Recipes, Flow, Find, JSON, Output, Wizard and Help", "Flow → Build with AI", "Validate returned JSON", "Use as draft", "10 pixels", "40 pixels"} {
		if !strings.Contains(context.LearnContextMarkdown, phrase) {
			t.Fatal("current editor guidance omitted", phrase)
		}
	}
	// The fingerprint binds every authoritative field, including prose and
	// examples, rather than merely the application/package version number.
	digest := context.ContextSHA256
	buildBytes, learnBytes := len(context.BuildContextMarkdown), len(context.LearnContextMarkdown)
	context.ContextSHA256 = ""
	raw, _ := json.Marshal(context)
	h := sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) != digest {
		t.Fatal("context fingerprint mismatch")
	}
	context.BuildContextMarkdown += "changed guidance"
	raw, _ = json.Marshal(context)
	h = sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) == digest {
		t.Fatal("guidance drift not bound")
	}
	raw, err = recipeAIContextJSON()
	if err != nil || len(raw) == 0 || len(raw) > recipeAIContextMaxBytes {
		t.Fatal("context bounds", len(raw), err)
	}
	t.Logf("context response %d bytes; build Markdown %d bytes; learn Markdown %d bytes", len(raw), buildBytes, learnBytes)
}

func TestRecipeAIContextFactoredCapabilitiesAreComplete(t *testing.T) {
	catalogue := recipeCatalogue()
	factored, err := recipeAICompactCatalogue(catalogue)
	if err != nil {
		t.Fatal(err)
	}
	sets := factored["function_sets"].(map[string]any)
	var expand func(map[string]any)
	expand = func(object map[string]any) {
		if key, ok := object["function_set"].(string); ok {
			functions, found := sets[key]
			if !found {
				t.Fatal("missing function set", key)
			}
			object["functions"] = functions
			delete(object, "function_set")
		}
		if states, ok := object["state_sources"].([]any); ok {
			for _, state := range states {
				expand(state.(map[string]any))
			}
		}
	}
	expand(factored)
	for _, source := range factored["sources"].([]any) {
		expand(source.(map[string]any))
	}
	delete(factored, "function_sets")
	raw, _ := json.Marshal(factored)
	var restored recipeCapabilityCatalogue
	if err = json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(catalogue, restored) {
		t.Fatal("portable factoring dropped or changed capabilities", err)
	}
}

func TestRecipeAIContextTypedSyntaxExamples(t *testing.T) {
	// Check the nontrivial documented wire types with the actual parser.
	for _, literal := range []string{`{"kind":"uint","uint":"123"}`, `{"kind":"bytes","bytes":"AQI="}`, `{"kind":"ranges","ranges":[{"start":"0","end":"1"}]}`, `{"kind":"list","list":[{"kind":"text","text":"hello"}]}`} {
		program := []byte(`{"steps":[{"op":"for_events","body":[{"op":"let","name":"example","expr":{"literal":` + literal + `}}]}]}`)
		if _, err := parseOrderedRecipeProgram(program, false); err != nil {
			t.Fatal("documented literal does not parse", literal, err)
		}
	}
	if strings.Contains(recipeAIStandardGuide, `"size":"1"`) {
		t.Fatal("range guide must use exclusive end")
	}
}

func TestRecipeAIContextHTTPReadOnly(t *testing.T) {
	root := t.TempDir()
	a := &app{dataDir: root}
	request := func(method, path, remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, nil)
		r.RemoteAddr = remote
		w := httptest.NewRecorder()
		a.handleIndexAPI(w, r)
		return w
	}
	response := request(http.MethodGet, "/api/v1/index/recipes/ai-context", "127.0.0.1:12345")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(response.Code, response.Body.String())
	}
	var context recipeAIContext
	if err := json.Unmarshal(response.Body.Bytes(), &context); err != nil || !validHash(context.ContextSHA256) {
		t.Fatal("unusable response", err)
	}
	if strings.Contains(response.Body.String(), root) {
		t.Fatal("private profile leaked")
	}
	if second := request(http.MethodGet, "/api/v1/index/recipes/ai-context", "127.0.0.1:12345"); second.Body.String() != response.Body.String() {
		t.Fatal("same build must export reproducibly")
	}
	for _, tc := range []struct {
		method, path, remote string
		code                 int
	}{
		{http.MethodPost, "/api/v1/index/recipes/ai-context", "127.0.0.1:12345", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/index/recipes/ai-context?request=secret", "127.0.0.1:12345", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/index/recipes/ai-context", "203.0.113.1:12345", http.StatusForbidden},
	} {
		if w := request(tc.method, tc.path, tc.remote); w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 0 || a.indexRunState.Configured || a.indexRunState.Run != nil {
		t.Fatal("context export changed local state", files, err)
	}
}

// The explicit embedded manifest must evolve with the actual recipe runtime,
// including metadata, protocol primitives, parsers and interpreter bindings.
func TestRecipeAIContextSourceCoverage(t *testing.T) {
	paths, err := filepath.Glob("recipe*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		if _, err := recipeAIReferenceSources.ReadFile(filepath.ToSlash(path)); err != nil {
			t.Fatalf("recipe source missing from AI context fingerprint: %s: %v", path, err)
		}
	}
	if len(paths) < 100 {
		t.Fatal("source coverage audit did not inspect recipe sources")
	}
	err = fs.WalkDir(recipeAIReferenceSources, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			t.Errorf("test source unnecessarily embedded: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
