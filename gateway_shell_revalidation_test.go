package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShellAssetRevalidation(t *testing.T) {
	a := &app{}
	for _, name := range []string{"table-formulas.js", "table-field-library.js", "examples/table-index-address.json", "table-scan.js", "examples/table-state-utxo.json", "theme.css", "gateway-mark.svg", "recipe-help.html"} {
		t.Run(name, func(t *testing.T) {
			file := "ui/shell/" + name
			if strings.HasPrefix(name, "examples/") {
				file = name
			}
			data, err := gatewayShell.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			tag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
			for _, tc := range []struct {
				method, validator string
				code              int
			}{
				{"GET", "", 200}, {"GET", tag, 304}, {"HEAD", tag, 304}, {"GET", `"old", W/` + tag, 304}, {"GET", `"old"`, 200}, {"HEAD", "", 200},
			} {
				r := httptest.NewRequest(tc.method, "/shell/"+name, nil)
				if tc.validator != "" {
					r.Header.Set("If-None-Match", tc.validator)
				}
				w := httptest.NewRecorder()
				a.handleShellAsset(w, r)
				if w.Code != tc.code || w.Header().Get("ETag") != tag || w.Header().Get("Cache-Control") != "no-cache" {
					t.Fatalf("%s %s status %d, tag %q", tc.method, tc.validator, w.Code, w.Header().Get("ETag"))
				}
				if tc.code == 304 || tc.method == "HEAD" {
					if w.Body.Len() != 0 {
						t.Fatal("unexpected body")
					}
				} else if !bytes.Equal(w.Body.Bytes(), data) {
					t.Fatal("stale representation")
				}
				if strings.HasSuffix(name, ".json") && w.Code == http.StatusOK &&
					(w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Header().Get("X-Content-Type-Options") != "nosniff") {
					t.Fatal("missing JSON response policy")
				}
				if name == "recipe-help.html" && w.Header().Get("Content-Security-Policy") == "" {
					t.Fatal("missing help policy")
				}
			}
		})
	}
	for _, name := range []string{"index.html", "alchemy.js", "collections.js", "collection-browser.js", "bottle-table.js", "examples/unlisted.json"} {
		r := httptest.NewRequest("GET", "/shell/"+name, nil)
		r.Header.Set("If-None-Match", "*")
		w := httptest.NewRecorder()
		a.handleShellAsset(w, r)
		if w.Code != 404 || w.Header().Get("ETag") != "" {
			t.Errorf("unexpected asset exposed: %s", name)
		}
	}
}

type shellByteCounter struct {
	header http.Header
	size   int
}

func (w *shellByteCounter) Header() http.Header { return w.header }
func (w *shellByteCounter) WriteHeader(int)     {}
func (w *shellByteCounter) Write(data []byte) (int, error) {
	w.size += len(data)
	return len(data), nil
}

func BenchmarkShellAssetTransfer(b *testing.B) {
	a := &app{}
	for _, mode := range []string{"full", "repeat"} {
		b.Run(mode, func(b *testing.B) {
			r := httptest.NewRequest("GET", "/shell/table-formulas.js", nil)
			first := httptest.NewRecorder()
			a.handleShellAsset(first, r)
			if first.Code != 200 {
				b.Fatal(first.Code)
			}
			if tag := first.Header().Get("ETag"); mode == "repeat" && tag != "" {
				r.Header.Set("If-None-Match", tag)
			}
			b.ReportAllocs()
			b.ResetTimer()
			sum := int64(0)
			for i := 0; i < b.N; i++ {
				w := &shellByteCounter{header: make(http.Header)}
				a.handleShellAsset(w, r)
				sum += int64(w.size)
			}
			b.ReportMetric(float64(sum)/float64(b.N), "body-bytes/op")
		})
	}
}
