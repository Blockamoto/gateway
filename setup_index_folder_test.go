package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGatewayIndexFolder(t *testing.T) {
	profile, folder := t.TempDir(), t.TempDir()
	a := &app{dataDir: profile}
	old := dexTestStore(t, profile, "track", "rev")
	if old.profileRoot != profile || gatewayIndexSelection(profile) != profile {
		t.Fatal("default profile changed")
	}
	body, _ := json.Marshal(map[string]string{"directory": folder})
	req := setupFolderRequest("POST", string(body))
	req.URL.Path = "/api/v1/setup/index-folder"
	w := httptest.NewRecorder()
	a.handleIndexFolder(w, req)
	if w.Code != 200 || gatewayIndexSelection(profile) != folder {
		t.Fatal(w.Code, w.Body.String())
	}
	s := dexTestStore(t, profile, "track", "rev")
	hash := indexDigest("block")
	payload := dexTestPayload(t, s, 37, hash, dexTestRow("row", "tx", "901", 1), dexTestRow("period", "interval", "1234567890", 0))
	if _, err := old.Publish(context.Background(), 37, hash, []byte(payload), bStoreTestGuard); err == nil || !strings.Contains(err.Error(), "location changed") {
		t.Fatal("stale handle", err)
	}
	bStoreTestPublish(t, s, 37, hash, payload)
	for _, dir := range []string{s.dir, s.dexPool(false).dir, s.dexPool(true).dir} {
		if !strings.HasPrefix(dir, folder+string(os.PathSeparator)) {
			t.Fatal("index data outside selected location", dir)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := setGatewayIndexFolder(profile, t.TempDir()); err == nil {
		t.Fatal("stranded published results")
	}
	bStoreTestRead(t, dexTestStore(t, profile, "track", "rev"), 37, hash, payload)
	other := t.TempDir()
	if _, err := setGatewayIndexFolder(other, folder); err != nil {
		t.Fatal(err)
	}
	if dexTestStore(t, other, "track", "rev").dir == s.dir {
		t.Fatal("profiles share a writer")
	}
	for _, dir := range []string{"", "relative", filepath.Join(folder, "missing")} {
		if _, err := setGatewayIndexFolder(other, dir); err == nil {
			t.Fatalf("accepted %q", dir)
		}
	}
}
