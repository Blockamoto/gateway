package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGatewayRecipeHelpAssets(t *testing.T) {
	a := &app{}
	for _, name := range []string{"recipe-help.html", "recipe-help.js", "recipe-help.css", "recipe-help-host.js", "recipe-help-content.js"} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			a.handleShellAsset(w, httptest.NewRequest("GET", "http://127.0.0.1/shell/"+name, nil))
			if w.Code != 200 || w.Body.Len() < 100 {
				t.Fatalf("help asset unavailable: HTTP %d", w.Code)
			}
			if name == "recipe-help.html" && (!strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'")) {
				t.Fatal("help page must be usable as an isolated same-origin content document")
			}
		})
	}
}
