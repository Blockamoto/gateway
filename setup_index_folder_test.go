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

func TestDisconnectedIndexFolderKeepsRecipeDefinitions(t *testing.T) {
	profile, external := t.TempDir(), t.TempDir()
	if _, err := setGatewayIndexFolder(profile, external); err != nil {
		t.Fatal(err)
	}
	root, err := gatewayIndexRoot(profile)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(root) != external || !strings.HasPrefix(filepath.Base(root), "Gateway-index-") {
		t.Fatal("unexpected test container")
	}
	a := &app{dataDir: profile}
	ctx := context.Background()
	entry := archivedTableDefinition(t, a, bTrackEntry{ID: "saved-output", Title: "Saved output",
		Recipe: "blocks\ntransactions\noutputs\nselect value_sats", Kind: "outputs", Schema: map[string]string{"value_sats": "uint"}})
	check := func(offline bool) {
		t.Helper()
		restarted := &app{dataDir: profile}
		r := setupFolderRequest("GET", "")
		r.URL.Path = "/api/v1/index/recipe-tracks"
		w := httptest.NewRecorder()
		restarted.handleBTracks(w, r)
		if w.Code != 200 {
			t.Fatalf("listing: %d %s", w.Code, w.Body.String())
		}
		var result struct {
			Recipes []bTrackListing `json:"recipes"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Recipes) == 0 {
			t.Fatal("recipe list", err, w.Body.String())
		}
		var got bTrackListing
		for _, item := range result.Recipes {
			if item.ID == entry.ID {
				got = item
			}
		}
		if got.ID != entry.ID || got.Revision != entry.Revision || got.Recipe != entry.Recipe || got.Coverage == nil || len(got.Coverage) != 0 || (got.CoverageError != "") != offline {
			t.Fatalf("incorrect listing: %+v", got)
		}
		if got.Runnable {
			t.Fatal("archived definition advertised as runnable")
		}
	}
	check(false)
	detached := root + ".offline"
	if err := os.Rename(root, detached); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := openBTrackStore(profile, entry.ID, entry.Revision); err == nil {
		t.Fatal("storage unexpectedly fell back to the profile")
	}
	if _, err := os.Stat(filepath.Join(profile, "recipe-workbench", "track-results-v1")); !os.IsNotExist(err) {
		t.Fatal("unexpected local result directory", err)
	}
	if err := os.Rename(detached, root); err != nil {
		t.Fatal(err)
	}
	check(false)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.listBTracks(cancelled); err != context.Canceled {
		t.Fatal("cancelled listing", err)
	}
	head := filepath.Join(bTrackDefinitionDir(profile, entry.ID), "head.json")
	if err := os.WriteFile(head, []byte(`{"id":"wrong"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.listBTracks(ctx); err == nil {
		t.Fatal("corrupt definition must still fail")
	}
}

func TestTableMobileIndexVolume(t *testing.T) {
	original := tableMobileBuild
	defer func() { tableMobileBuild = original }()
	tableMobileBuild = "1"
	profile := t.TempDir()
	dir := filepath.Join(t.TempDir(), "files")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_INDEX_VOLUMES", dir)
	a := &app{dataDir: profile}
	for _, tc := range []struct {
		path string
		code int
	}{{t.TempDir(), 400}, {dir + "/../files", 400}, {dir, 200}} {
		body, _ := json.Marshal(map[string]string{"directory": tc.path})
		w := httptest.NewRecorder()
		a.handleIndexFolder(w, setupFolderRequest("POST", string(body)))
		if w.Code != tc.code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if gatewayIndexSelection(profile) != dir {
		t.Fatal("wrong volume")
	}
	root, err := gatewayIndexRoot(profile)
	if err != nil || filepath.Dir(root) != dir {
		t.Fatal(root, err)
	}
	if _, err = tableAvailableSpace(root); err != nil {
		t.Fatal(err)
	}
}
