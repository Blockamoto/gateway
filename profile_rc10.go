package main

import (
	"./internal/updateapply"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const rc10ProfileFile = "gateway-profile-rc10.json"
const rc10ProfileV3 = "{\"format\":\"gateway.profile/rc10\",\"network\":\"mainnet\"}\n"
const rc10ProfileData = "{\"format\":\"gateway.profile/rc10\",\"network\":\"mainnet\",\"storage\":4}\n"

// An older RC10 process would ignore a compact raw catalogue and start a
// second directory for the same shard. Advance the marker under the exclusive
// profile lock before this build can publish anything. Read-only planning,
// forwarding to another process and failed attempts to lock never stamp it.
// The old RC10 reader requires the exact v3 marker, so it rejects this one.
func pinRC10Storage(root string) error {
	path := filepath.Join(root, rc10ProfileFile)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	data, err := recipeStoreReadBounded(path, 1024)
	if err != nil {
		return err
	}
	switch string(data) {
	case rc10ProfileData:
		return nil
	case rc10ProfileV3:
		return atomicWriteFile(path, func(f *os.File) error { _, err := f.WriteString(rc10ProfileData); return err })
	default:
		return fmt.Errorf("Gateway profile marker changed before startup. Reopen the intended RC10 data folder")
	}
}

// Reject nested destinations before creating anything, including an index
// container. A parent may be a profile even when the child itself is empty.
// For an archive below the active profile, stop only at our own root.
func rejectNestedGatewayData(start, own string) error {
	for path := filepath.Clean(start); ; path = filepath.Dir(path) {
		if own != "" && path == own {
			return nil
		}
		for _, name := range []string{rc10ProfileFile, ".gateway-owned-profile.json", ".gateway-profile.lock",
			"timeline-index-location.json", "alchemy-index-location.json", filepath.Join("headers", "headers.bin")} {
			_, err := os.Lstat(filepath.Join(path, name))
			if err == nil {
				return fmt.Errorf("choose a location outside the existing Gateway profile at %s", path)
			}
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if path == filepath.Dir(path) {
			return nil
		}
	}
}

// The desktop candidate never adopts an older data directory. In particular,
// do not call a legacy resolver here: resolution itself used to move files.
// Check before profile locks, recovery helpers, settings and early CLI writes.
func rc10Profile(install, choice string) (string, error) {
	if strings.TrimSpace(choice) == "" {
		choice = filepath.Join(install, "Gateway Data")
	}
	root, e := filepath.Abs(choice)
	if e != nil {
		return "", e
	}
	if root == filepath.Dir(root) || strings.HasPrefix(root, `\\`) {
		return "", fmt.Errorf("choose a local RC10 data folder")
	}
	if e = updateapply.CheckPath(root); e != nil {
		return "", e
	}
	if e = rejectNestedGatewayData(filepath.Dir(root), ""); e != nil {
		return "", e
	}
	if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(root, 0700); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	if e = updateapply.CheckPath(root); e != nil {
		return "", e
	}
	marker := filepath.Join(root, rc10ProfileFile)
	reject := fmt.Errorf("Gateway RC10 needs a new, empty data folder or an existing RC10 profile. Keep your earlier profile for the separate migration tool. No files were converted")
	data, e := recipeStoreReadBounded(marker, 1024)
	if e == nil {
		if string(data) != rc10ProfileData && string(data) != rc10ProfileV3 {
			return "", reject
		}
		return root, nil
	}
	if !errors.Is(e, os.ErrNotExist) {
		return "", e
	}
	dir, e := os.Open(root)
	if e != nil {
		return "", e
	}
	_, e = dir.Readdirnames(1)
	dir.Close()
	if !errors.Is(e, io.EOF) {
		if e != nil {
			return "", e
		}
		return "", reject
	}
	file, e := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	if _, e = file.WriteString(rc10ProfileData); e == nil {
		e = file.Sync()
	}
	if closeErr := file.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return "", e
	}
	return root, syncDirectory(root)
}
