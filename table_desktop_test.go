package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTableDesktopProfile(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range map[string]string{"settings.json": "offline", "headers/headers.bin": "headers"} {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(dir, "sample.zip")
	if err := os.WriteFile(seed, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
	parent := filepath.Join(dir, "test user")
	if _, err := initialiseTableProfile(parent, seed, "wrong"); err == nil {
		t.Fatal("accepted a different sample")
	}
	target, err := initialiseTableProfile(parent, seed, digest)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(target, "headers", "headers.bin")); err != nil || string(b) != "headers" {
		t.Fatal("missing headers", err)
	}
	settings := filepath.Join(target, "settings.json")
	if err := os.WriteFile(settings, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if reopened, err := initialiseTableProfile(parent, seed, digest); err != nil || reopened != target {
		t.Fatal("restart failed", err)
	}
	if b, err := os.ReadFile(settings); err != nil || string(b) != "retained" {
		t.Fatal("replaced user settings", err)
	}
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := initialiseTableProfile(parent, seed, digest); err == nil {
		t.Fatal("accepted an incomplete profile")
	}
}
