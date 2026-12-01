package main

import (
	"net/http/httptest"
	"testing"
)

func TestGatewayRecipeAIAssistanceAsset(t *testing.T) {
	a := &app{}
	w := httptest.NewRecorder()
	a.handleShellAsset(w, httptest.NewRequest("GET", "http://127.0.0.1/shell/recipe-ai-tools.js", nil))
	if w.Code != 200 || w.Body.Len() < 100 {
		t.Fatalf("recipe AI assistance asset unavailable: HTTP %d", w.Code)
	}
}
