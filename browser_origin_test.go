package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserOriginLifecycle(t *testing.T) {
	const auto = "127.0.0.1:0"
	start := func(dir, addr string, explicit bool) (net.Listener, string) {
		t.Helper()
		ln, key, e := listenProfileHTTP(dir, addr, explicit)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { ln.Close() })
		return ln, key
	}
	a, b := t.TempDir(), t.TempDir()
	first, id := start(a, auto, false)
	if len(id) != 32 || !first.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatal(first.Addr(), id)
	}
	original := first.Addr().String()
	second, key := start(b, auto, false)
	if second.Addr().String() == original || key == id {
		t.Fatal("profile collision")
	}
	if leaked, _, err := listenProfileHTTP(a, auto, false); err == nil || leaked != nil || !strings.Contains(err.Error(), original) {
		t.Fatal("conflict must leave saved origin intact", err)
	}
	override, alt := start(a, auto, true)
	if alt != "" || override.Addr().String() == original {
		t.Fatal("explicit ephemeral address ignored")
	}
	first.Close()
	again, key := start(a, auto, false)
	if again.Addr().String() != original || key != id {
		t.Fatal("saved origin changed")
	}
	again.Close()
	fixed, key := start(a, original, true)
	if fixed.Addr().String() != original || key != id {
		t.Fatal("fixed update launch lost its workbook")
	}
	fresh := t.TempDir()
	other, key := start(fresh, auto, true)
	if _, err := os.Stat(filepath.Join(fresh, "browser-origin.json")); !os.IsNotExist(err) || key != "" {
		t.Fatal("explicit override changed default")
	}
	other.Close()
	if err := os.WriteFile(filepath.Join(fresh, "browser-origin.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if leaked, _, err := listenProfileHTTP(fresh, auto, false); err == nil || leaked != nil {
		t.Fatal("invalid profile silently replaced")
	}
}
