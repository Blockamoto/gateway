package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGatewayWorkspacePanelFramePolicyIsNarrow(t *testing.T) {
	a := &app{}
	for _, tc := range []struct {
		query string
		self  bool
	}{
		{"", false},
		{"?resolve=peers.gateway", false},
		{"?resolve=peers.gateway&workspace-panel=peers", true},
		{"?resolve=settings.gateway&workspace-panel=settings", true},
		{"?resolve=peers.gateway&workspace-panel=settings", false},
		{"?resolve=blocks.gateway&workspace-panel=blocks", false},
		{"?resolve=peers.gateway&workspace-panel=peers&workspace-panel=peers", false},
		{"?resolve=settings.gateway&resolve=settings.gateway&workspace-panel=settings", false},
		{"?workspace-panel=peers", false},
	} {
		w := httptest.NewRecorder()
		a.serveGatewayShell(w, httptest.NewRequest("GET", "http://127.0.0.1:9090/"+tc.query, nil))
		want := "frame-ancestors 'none';"
		if tc.self {
			want = "frame-ancestors 'self';"
		}
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || !strings.Contains(csp, want) || strings.Contains(csp, "unsafe-inline") {
			t.Errorf("%s: %d %s", tc.query, w.Code, csp)
		}
	}
}
