// Package appdir identifies the private directory selected by the Android host.
package appdir

import (
	"os"
	"path/filepath"
	"runtime"
)

// Boundary is called after rejecting linked entries, including files itself.
// Android owns the ancestors above files and may alias /data/user/0.
func Boundary(path string, info os.FileInfo) bool {
	return runtime.GOOS == "android" && (verified(path, info, os.Getenv("HOME")) || info != nil && info.IsDir() && Volume(path))
}

func verified(path string, info os.FileInfo, home string) bool {
	if path != home || !filepath.IsAbs(path) || filepath.Base(path) != "files" || info == nil || !info.IsDir() {
		return false
	}
	cwd, err := os.Stat(".")
	return err == nil && os.SameFile(info, cwd)
}

// Volume accepts only exact app directories supplied by getExternalFilesDirs
// when the host started the engine. Picker URIs never become file paths.
func Volume(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != "files" {
		return false
	}
	for _, dir := range filepath.SplitList(os.Getenv("GATEWAY_INDEX_VOLUMES")) {
		if path == dir {
			return true
		}
	}
	return false
}
