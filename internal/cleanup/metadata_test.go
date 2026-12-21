package cleanup

import (
	"os"
	"path/filepath"
	"testing"

	"../testlink"
)

func TestCleanupMetadataPreservesExistingHardLinkTargets(t *testing.T) {
	for _, name := range []string{"profile marker", "profile registry"} {
		t.Run(name, func(t *testing.T) {
			root, local := t.TempDir(), t.TempDir()
			dst := filepath.Join(root, Marker)
			if name == "profile registry" {
				if err := Mark(root, "profile"); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(Registry(local), 0700); err != nil {
					t.Fatal(err)
				}
				dst = registryPath(local, root)
			}
			source := filepath.Join(t.TempDir(), "outside")
			write(t, source, "keep this record")
			if err := os.Link(source, dst); err != nil {
				t.Fatal(err)
			}
			var err error
			if name == "profile marker" {
				err = Mark(root, "profile")
			} else {
				err = Register(local, root, "profile")
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(source); err != nil || string(got) != "keep this record" {
				t.Fatal("external hard link target modified", err)
			}
			if got, err := readMetadata(dst); err != nil || string(got) == "keep this record" {
				t.Fatal("metadata not published", err)
			}
		})
	}
}

func TestCleanupRegistryPreservesLinkedParent(t *testing.T) {
	root, local := marked(t), t.TempDir()
	if err := Register(local, root, "profile"); err != nil {
		t.Fatal(err)
	}
	original := Registry(local)
	outside := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(original, outside); err != nil {
		t.Fatal(err)
	}
	testlink.Make(t, outside, original)
	record := filepath.Join(outside, filepath.Base(registryPath(local, root)))
	before, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := Register(local, root, "profile"); err == nil {
		t.Fatal("linked registry accepted for writing")
	}
	Unregister(local, root)
	if got, err := os.ReadFile(record); err != nil || string(got) != string(before) {
		t.Fatal("linked registry target changed", err)
	}
}

func TestCleanupRefusesLinkedParentAfterPreview(t *testing.T) {
	root := marked(t)
	folder := filepath.Join(root, "headers")
	write(t, filepath.Join(folder, "headers.bin"), "preserve this file")
	lock, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	plan, err := Preview(root, "profile", nil)
	if err != nil || len(plan.Items) != 2 {
		t.Fatal("unexpected cleanup plan", err)
	}
	// The original file, its timestamp and identity are still visible
	// through the junction, but the parent now redirects outside the root.
	outside := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(folder, outside); err != nil {
		t.Fatal(err)
	}
	testlink.Make(t, outside, folder)
	if result := Execute(plan, lock); result.Removed != 0 || len(result.Errors) == 0 {
		t.Fatal("cleanup accepted a redirected directory", result)
	}
	if got, err := os.ReadFile(filepath.Join(outside, "headers.bin")); err != nil || string(got) != "preserve this file" {
		t.Fatal("changed the moved file", err)
	}
	if !OwnsProfile(root) {
		t.Fatal("failed cleanup lost the ownership marker")
	}
}

func TestCleanupRequiresEveryPreviewPathInsideProfile(t *testing.T) {
	root := marked(t)
	item := filepath.Join(root, "settings.json")
	write(t, item, "{}")
	lock, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	plan, err := Preview(root, "profile", nil)
	if err != nil || len(plan.Items) != 2 || plan.Items[0].Path != item {
		t.Fatal("unexpected cleanup plan", err)
	}
	// A matching file ID alone must not authorize a second name outside
	// the original subtree, even if a caller changes the exported plan.
	outside := filepath.Join(t.TempDir(), "keep")
	if err := os.Link(item, outside); err != nil {
		t.Fatal(err)
	}
	plan.Items[0].Path = outside
	if result := Execute(plan, lock); result.Removed != 0 || len(result.Errors) == 0 {
		t.Fatal("cleanup accepted an out-of-profile path", result)
	}
	if _, err := os.Stat(outside); err != nil || !OwnsProfile(root) {
		t.Fatal("failed cleanup lost a protected record", err)
	}
}
