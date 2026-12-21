package appdir

import (
	"os"
	"path/filepath"
	"testing"

	"../testlink"
)

func TestPrivateFilesBoundary(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "0")
	testlink.Make(t, root, alias)
	files := filepath.Join(alias, "files")
	if err := os.Mkdir(files, 0700); err != nil {
		t.Fatal(err)
	}
	prior, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(prior)
	info, err := os.Lstat(files)
	if err != nil {
		t.Fatal(err)
	}
	if verified(files, info, files) {
		t.Fatal("accepted unrelated working directory")
	}
	if err = os.Chdir(files); err != nil {
		t.Fatal(err)
	}
	if !verified(files, info, files) || verified(files, info, root) || verified(files, nil, files) {
		t.Fatal("wrong app boundary")
	}
	link := filepath.Join(files, "files")
	testlink.Make(t, files, link)
	linked, err := os.Lstat(link)
	if err != nil || verified(link, linked, link) {
		t.Fatal("linked app directory accepted", err)
	}
}
