package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTableMobileSession(t *testing.T) {
	token := strings.Repeat("a", 64)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for _, path := range []string{"/", "/api/v1/runtime/quit", "/shell/table-worker.js"} {
		for _, tc := range []struct {
			key, value string
			want       int
		}{
			{token, "", 403}, {token, strings.Repeat("b", 64), 403},
			{"", "", 403}, {"short", "short", 403}, {token, token, 204},
		} {
			req := httptest.NewRequest("GET", path, nil)
			if tc.value != "" {
				req.AddCookie(&http.Cookie{Name: "GatewayMobile", Value: tc.value})
			}
			w := httptest.NewRecorder()
			mobileHandler(next, tc.key).ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("%s: got %d, want %d", path, w.Code, tc.want)
			}
		}
	}
}

func TestTableMobileSetup(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, option := range []struct {
		choice           string
		disabled, paused bool
	}{
		{"sync", false, false},
		{"peers", false, true},
		{"offline", true, true},
	} {
		t.Run(option.choice, func(t *testing.T) {
			a := &app{dataDir: t.TempDir(), settings: appSettings{NetworkDisabled: true, HeadersPaused: true, CoreDisabled: true}}
			if err := a.prepareMobile(option.choice, token); err != nil {
				t.Fatal(err)
			}
			s, err := a.loadSettings()
			if err != nil || !s.Onboarded || s.HeadersPaused != option.paused || s.NetworkDisabled != option.disabled || !s.CoreDisabled || s.ServeData {
				t.Fatal("incorrect saved connection settings", err)
			}
			a.settings = s
			if err := a.prepareMobile("", token); err != nil || a.settings.NetworkDisabled != option.disabled || a.settings.HeadersPaused != option.paused {
				t.Fatal("connection settings changed on restart", err)
			}
		})
	}
	a := &app{dataDir: t.TempDir()}
	if a.prepareMobile("sync", "") == nil || a.prepareMobile("other", token) == nil {
		t.Fatal("expected invalid setup to fail")
	}
}

func TestTableMobileDNS(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	m := &mobileResolver{output: writer}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		line, _ := bufio.NewReader(reader).ReadString('\n')
		if line == "GatewayDNS seed.example\n" {
			m.read(strings.NewReader("unknown 192.0.2.1\nseed.example 127.0.0.1 10.0.0.1 invalid 192.0.2.3\n"))
		}
	}()
	ips, err := m.lookup(ctx, "seed.example")
	if err != nil || len(ips) != 1 || ips[0].IP.String() != "192.0.2.3" {
		t.Fatal(ips, err)
	}
}
