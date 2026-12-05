package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setupFolderRequest(method, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:5000/api/v1/setup/folder", strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Origin", "http://127.0.0.1:5000")
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	return r
}

func TestSetupFolderSelectionAndCancel(t *testing.T) {
	for _, tc := range []struct {
		kind, title, path string
	}{
		{"core", "data folder", `D:\Bitcoin 資料\Node`},
		{"blocks", "block files", `E:\archive\blocks`},
		{"core", "data folder", ""},
		{"gateway", "Gateway indexes", `D:\Data\Gateway`},
	} {
		w := httptest.NewRecorder()
		r := setupFolderRequest("POST", `{"kind":"`+tc.kind+`"}`)
		serveSetupFolder(w, r, func(title string) (string, error) {
			if !strings.Contains(title, tc.title) {
				t.Fatalf("unexpected title %q", title)
			}
			return tc.path, nil
		})
		var result map[string]string
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result) != 1 {
			t.Fatal(w.Code, w.Body.String())
		}
		if path, ok := result["path"]; !ok || path != tc.path {
			t.Fatal(result)
		}
	}
}

func TestSetupFolderRejectsInvalidRequestsBeforeOpening(t *testing.T) {
	for _, tc := range []struct {
		method, body, origin, content string
		want                          int
	}{
		{"GET", "", "", "", 405},
		{"POST", `{"kind":"core"}`, "https://example.invalid", "", 403},
		{"POST", `{"kind":"core"}`, "", "text/plain", 415},
		{"POST", `{"kind":"other"}`, "", "", 400},
		{"POST", `{"kind":"core","path":"override"}`, "", "", 400},
		{"POST", `{"kind":"core"} {}`, "", "", 400},
	} {
		w := httptest.NewRecorder()
		r := setupFolderRequest(tc.method, tc.body)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.content != "" {
			r.Header.Set("Content-Type", tc.content)
		}
		serveSetupFolder(w, r, func(string) (string, error) { t.Fatal("unexpected picker"); return "", nil })
		if w.Code != tc.want {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
}

func TestSetupFolderBusyAndFailure(t *testing.T) {
	const body = `{"kind":"blocks"}`
	w := httptest.NewRecorder()
	serveSetupFolder(w, setupFolderRequest("POST", body), func(string) (string, error) {
		second := httptest.NewRecorder()
		serveSetupFolder(second, setupFolderRequest("POST", body), func(string) (string, error) { t.Fatal("second picker"); return "", nil })
		if second.Code != 409 {
			t.Fatal(second.Code, second.Body.String())
		}
		return "", errors.New("internal picker detail")
	})
	if w.Code != 500 || strings.Contains(w.Body.String(), "internal picker detail") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	serveSetupFolder(w, setupFolderRequest("POST", body), func(string) (string, error) { return "", errSetupFolderUnsupported })
	if w.Code != 501 || !strings.Contains(w.Body.String(), "manually") {
		t.Fatal(w.Code, w.Body.String())
	}
}
