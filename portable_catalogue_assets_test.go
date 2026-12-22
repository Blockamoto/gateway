//go:build gateway_portable

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Run with the exact build tag used to package RC10.
func TestRC10PortableCatalogue(t *testing.T) {
	if defaultSettings().OrdEnabled {
		t.Fatal("legacy inscription viewer enabled in a fresh portable profile")
	}
	a, _, _ := readyFixture(t, 2)
	handler := indexInterfaceHandler(a)
	for _, path := range []string{"recipes", "recipes/catalogue", "recipes/ai-context", "recipes/text/registered"} {
		if reply := indexInterfaceCall(handler, "GET", "/api/v1/index/"+path, ""); reply.Code != http.StatusNotFound {
			t.Errorf("legacy catalogue endpoint %q responded with %d", path, reply.Code)
		}
	}
	for _, d := range indexDefinitions() {
		if len(d.ExecutableRecipe) > 0 || len(d.ExecutableRecipeVariants) > 0 {
			t.Errorf("prepackaged recipe on %s", d.ID)
		}
	}
	for _, name := range []string{"recipe-help.html", "recipe-help-content.js", "recipe-ai-tools.js", "recipe-document.js", "recipe-wizard.js"} {
		w := httptest.NewRecorder()
		a.handleShellAsset(w, httptest.NewRequest("GET", "/shell/"+name, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("legacy asset %q still available", name)
		}
	}
	if legacyRecipeAssets || len(builtinRawBlockJSON)+len(builtinHeaderJSON)+len(builtinInscriptionLeanJSON) != 0 {
		t.Fatal("unexpected legacy catalogue data")
	}
}
