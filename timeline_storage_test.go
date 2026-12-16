package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTimelineStorageIsolation(t *testing.T) {
	a, _, in := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	folder := t.TempDir()
	if _, err := setGatewayIndexFolder(a.dataDir, folder); err != nil {
		t.Fatal(err)
	}
	root, err := gatewayIndexRoot(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	saved := checkHashColumn(t, h, &in, "ready")
	path := filepath.Join(root, "timeline", tableFieldDirectory, tableBlockHashFile)
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
	oldChoice := filepath.Join(a.dataDir, "alchemy-index-location.json")
	oldDir := filepath.Join(root, "recipe-workbench")
	for _, p := range []string{oldChoice, oldDir, filepath.Join(a.dataDir, "recipe-workbench")} {
		if _, err = os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("fresh profile touched legacy path", p, err)
		}
	}
	// Simulate reopening an earlier profile at its original external location.
	if err = os.Rename(indexChoiceFile(a.dataDir), oldChoice); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(filepath.Join(root, "timeline"), oldDir); err != nil {
		t.Fatal(err)
	}
	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	restarted := indexInterfaceHandler(b)
	if got := checkHashColumn(t, restarted, nil, "ready"); got.Revision != saved.Revision {
		t.Fatal("lost prior values")
	}
	in.Previous = &saved.Revision
	*in.From = 1
	in.Rows = in.Rows[1:]
	if w := indexInterfaceCall(restarted, "POST", tableHashesRoute, hashColumnJSON(t, in)); w.Code == 200 {
		t.Fatal("wrote to legacy storage")
	}
	if got := checkHashColumn(t, restarted, nil, "ready"); got.Revision != saved.Revision {
		t.Fatal("legacy data changed")
	}
	if _, err = setGatewayIndexFolder(a.dataDir, t.TempDir()); err == nil {
		t.Fatal("stranded legacy data")
	}
	if _, err = os.Stat(indexChoiceFile(a.dataDir)); !os.IsNotExist(err) {
		t.Fatal("implicitly migrated location", err)
	}
}
