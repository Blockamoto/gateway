package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRC11ProfileRequiresFreshOrOwned(t *testing.T) {
	install := t.TempDir()
	profile := filepath.Join(install, "Gateway Data")
	if err := os.MkdirAll(filepath.Join(profile, "headers"), 0700); err != nil {
		t.Fatal(err)
	}
	before := []byte("prior data")
	prior := filepath.Join(profile, "headers", "headers.bin")
	if err := os.WriteFile(prior, before, 0600); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		for _, choice := range []string{"", profile} {
			if path, err := candidateProfile(install, choice); err == nil || path != "" {
				t.Fatalf("adopted older profile %q", choice)
			}
		}
		data, err := os.ReadFile(prior)
		if err != nil || !reflect.DeepEqual(data, before) {
			t.Fatal("previous profile changed", err)
		}
	}
	check()
	if list, err := os.ReadDir(profile); err != nil || len(list) != 1 {
		t.Fatalf("added files %v: %v", list, err)
	}
	if err := os.WriteFile(filepath.Join(profile, candidateProfileFile), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	check()
	separate := filepath.Join(install, "rc11")
	for i := 0; i < 2; i++ {
		got, err := candidateProfile(install, separate)
		if err != nil || got != separate {
			t.Fatalf("profile %d %q %v", i, got, err)
		}
		if err = os.WriteFile(filepath.Join(got, "settings.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	empty := t.TempDir()
	got, err := candidateProfile(empty, "")
	if err != nil || got != filepath.Join(empty, "Gateway Data") {
		t.Fatalf("default %q %v", got, err)
	}
}

func TestRC11RefusesNestedProfileAndIndex(t *testing.T) {
	base := t.TempDir()
	mine, err := candidateProfile(base, "")
	if err != nil {
		t.Fatal(err)
	}
	prior := filepath.Join(base, "prior")
	child := filepath.Join(prior, "indexes")
	if err = os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(prior, ".gateway-owned-profile.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, location := range []string{prior, child} {
		if _, err = candidateProfile(base, filepath.Join(location, "candidate")); err == nil {
			t.Fatal("nested profile created", location)
		}
		if _, err = setGatewayIndexFolder(mine, location); err == nil {
			t.Fatal("nested index created", location)
		}
		if err = rejectNestedGatewayData(filepath.Join(location, "archive"), mine); err == nil {
			t.Fatal("accepted an archive inside another profile", location)
		}
	}
	for _, pair := range []struct {
		path string
		want int
	}{{prior, 2}, {child, 0}, {mine, 1}} {
		if files, e := os.ReadDir(pair.path); e != nil || len(files) != pair.want {
			t.Fatal("unexpected mutation", pair.path, files, e)
		}
	}
	if err = rejectNestedGatewayData(filepath.Join(mine, "archive"), mine); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if got, e := setGatewayIndexFolder(mine, outside); e != nil || got != outside {
		t.Fatal(got, e)
	}
}

func TestRC11EmptyProfileHasNoImplicitIndexes(t *testing.T) {
	root, err := candidateProfile(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin")}
	states, err := a.locatorInventory(t.Context())
	if err != nil || len(states) != 4 {
		t.Fatal(states, err)
	}
	for _, state := range states {
		if state.State != "empty" || len(state.Coverage) != 0 || state.Bytes != 0 {
			t.Fatal(state)
		}
	}
	if files, e := os.ReadDir(root); e != nil || len(files) != 1 {
		t.Fatal("empty lookup should not initialize storage", files, e)
	}
}

func TestRC11StoragePin(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, candidateProfileFile)
	read := func() string {
		b, e := os.ReadFile(marker)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	for _, before := range []string{candidateProfileData, strings.ReplaceAll(candidateProfileData, strings.ToLower(gatewayCandidate), "rc10"), strings.Replace(candidateProfileData, "\"storage\":8", "\"storage\":6", 1)} {
		if err := os.WriteFile(marker, []byte(before), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := candidateProfile(t.TempDir(), dir)
		if (err == nil) != (before == candidateProfileData) || (pinCandidateStorage(dir) == nil) != (before == candidateProfileData) || read() != before {
			t.Fatal("unexpected marker handling", err)
		}
	}
	if err := os.WriteFile(marker, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := pinCandidateStorage(dir); err == nil || read() != "{}" {
		t.Fatal("accepted or changed unknown profile")
	}
}

func TestRC11FreshProfileSkipsEmptyCache(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	for i := 0; i < 2; i++ {
		a.loadCacheIndex()
		a.knowledgeMu.Lock()
		pending := a.cacheWritePending
		a.knowledgeMu.Unlock()
		if pending {
			t.Fatal("scheduled an empty cache save")
		}
		if e := a.saveCacheIndex(); e != nil {
			t.Fatal(e)
		}
		if _, e := os.Stat(a.cacheIndexPath()); !os.IsNotExist(e) {
			t.Fatal("wrote empty legacy cache", e)
		}
	}
	a.cacheIndex.Tx["known"] = txLocation{Height: 21}
	a.cacheIndex.PrivateTx["known"] = true
	if err := a.saveCacheIndex(); err != nil {
		t.Fatal(err)
	}
	a.loadCacheIndex()
	if !a.cacheIndex.PrivateTx["known"] || a.cacheIndex.Tx["known"].Height != 21 {
		t.Fatal("lost a private observation")
	}
	a.cacheIndex = newCacheIndex()
	if err := a.saveCacheIndex(); err != nil {
		t.Fatal(err)
	}
	a.loadCacheIndex()
	if len(a.cacheIndex.Tx) != 0 || len(a.cacheIndex.PrivateTx) != 0 {
		t.Fatal("cleared observation resurrected")
	}
}
