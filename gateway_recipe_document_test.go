package main

import (
	"bytes"
	"net/http/httptest"
	"testing"
)

func TestGatewayRecipeDocumentAsset(t *testing.T) {
	a := &app{}
	request := httptest.NewRequest("GET", "http://127.0.0.1/shell/recipe-document.js", nil)
	response := httptest.NewRecorder()
	a.handleShellAsset(response, request)
	if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte("GatewayRecipeDocument")) {
		t.Fatalf("primary recipe document asset is unavailable: HTTP %d", response.Code)
	}
}
