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
	return runtime.GOOS == "android" && verified(path, info, os.Getenv("HOME"))
}

func verified(path string, info os.FileInfo, home string) bool {
	if path != home || !filepath.IsAbs(path) || filepath.Base(path) != "files" || info == nil || !info.IsDir() {
		return false
	}
	cwd, err := os.Stat(".")
	return err == nil && os.SameFile(info, cwd)
}
