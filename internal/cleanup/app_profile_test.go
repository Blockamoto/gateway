//go:build !windows

package cleanup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAndroidAppProfileLock(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.Chdir(home); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(original)
	root := filepath.Join(home, "blocks-on-demand-data")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireAppProfile(home, home); err == nil {
		t.Fatal("accepted another profile")
	}
	other := t.TempDir()
	if _, err := acquireAppProfile(other, filepath.Join(other, "blocks-on-demand-data")); err == nil {
		t.Fatal("accepted an unrelated working directory")
	}
	lock, err := acquireAppProfile(home, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireAppProfile(home, root); err == nil {
		t.Fatal("allowed two clients")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, LockName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "file"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireAppProfile(home, root); err == nil {
		t.Fatal("followed linked lock")
	}
	if err := os.Rename(root, root+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, root); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireAppProfile(home, root); err == nil {
		t.Fatal("followed linked profile")
	}
}
