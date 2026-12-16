// Package datadir keeps the desktop client, launcher and browser native host on
// the same profile. Installed defaults use the current Gateway name.
package datadir

import (
	"os"
	"path/filepath"
	"strings"
)

func exists(path string) bool {
	_, err := os.Stat(path)
	// Permission errors must not send the user into a different, empty profile.
	return !os.IsNotExist(err)
}

// Default returns the durable installed profile or the local portable profile.
// Resolve must be called before opening this location, to migrate an existing
// installed profile safely. Default itself has no side effects.
func Default(installDir, localAppData, goos string) string {
	portable := filepath.Join(installDir, "Gateway Data")
	if goos != "windows" || exists(filepath.Join(installDir, "portable.marker")) ||
		!exists(filepath.Join(installDir, "installed.marker")) || strings.TrimSpace(localAppData) == "" {
		if old := filepath.Join(installDir, "blocks-on-demand-data"); !exists(portable) && exists(old) {
			return old
		}
		return portable
	}
	parent := filepath.Join(localAppData, "Gateway")
	current := filepath.Join(parent, "Gateway Data")
	prior := filepath.Join(parent, "data")
	// Existing profiles and interrupted migrations retain their original target.
	if exists(prior) || exists(filepath.Join(parent, "profile-migration.json")) {
		return prior
	}
	if exists(current) {
		return current
	}
	if exists(filepath.Join(localAppData, "BlocksOnDemand", "data")) || exists(filepath.Join(localAppData, "GatewayClient", "data")) {
		return prior
	}
	for _, name := range []string{"Gateway Data", "blocks-on-demand-data"} {
		if path := filepath.Join(installDir, name); exists(path) {
			return path
		}
	}
	return current
}
