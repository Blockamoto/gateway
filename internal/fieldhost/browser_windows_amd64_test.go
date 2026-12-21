package fieldhost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("WebView2 integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	q := make(chan bool, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/loaded" {
			q <- true
			cancel()
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'")
		if r.URL.Path == "/boot.js" {
			w.Header().Set("Content-Type", "application/javascript")
			w.Write([]byte("fetch('/loaded')"))
			return
		}
		w.Write([]byte("<!doctype html><script src='/boot.js'></script>"))
	}))
	defer s.Close()
	if err := Run(ctx, s.URL); err != nil {
		t.Fatal(err)
	}
	select {
	case <-q:
	default:
		t.Fatal("runtime did not attach")
	}
}
