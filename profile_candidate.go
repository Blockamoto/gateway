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

var candidateProfileFile = "gateway-profile-" + strings.ToLower(gatewayCandidate) + ".json"
var candidateProfileData = "{\"format\":\"gateway.profile/" + strings.ToLower(gatewayCandidate) + "\",\"network\":\"mainnet\",\"storage\":8}\n"

// Never adopt an old profile. Check the marker again after taking the lock.
func pinCandidateStorage(root string) error {
	path := filepath.Join(root, candidateProfileFile)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	data, err := recipeStoreReadBounded(path, 1024)
	if err != nil {
		return err
	}
	switch string(data) {
	case candidateProfileData:
		return rejectForeignMarkers(root)
	default:
		return fmt.Errorf("Gateway profile marker changed before startup. Reopen the intended %s data folder", gatewayCandidate)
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
		for _, name := range []string{"gateway-profile-rc13.json", "gateway-profile-rc12.json", "gateway-profile-rc11.json", "gateway-profile-rc10.json", ".gateway-owned-profile.json", ".gateway-profile.lock",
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
func candidateProfile(install, choice string) (string, error) {
	if strings.TrimSpace(choice) == "" {
		choice = filepath.Join(install, "Gateway Data")
	}
	root, e := filepath.Abs(choice)
	if e != nil {
		return "", e
	}
	if root == filepath.Dir(root) || strings.HasPrefix(root, `\\`) {
		return "", fmt.Errorf("choose a local %s data folder", gatewayCandidate)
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
	marker := filepath.Join(root, candidateProfileFile)
	reject := fmt.Errorf("Gateway %s needs an empty data folder or its own existing profile. Keep earlier profiles separate. No files were converted", gatewayCandidate)
	data, e := recipeStoreReadBounded(marker, 1024)
	if e == nil {
		if string(data) != candidateProfileData || rejectForeignMarkers(root) != nil {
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
	if _, e = file.WriteString(candidateProfileData); e == nil {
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

func rejectForeignMarkers(root string) error {
	for _, name := range []string{"gateway-profile-rc13.json", "gateway-profile-rc12.json", "gateway-profile-rc11.json", "gateway-profile-rc10.json"} {
		if name == candidateProfileFile {
			continue
		}
		if _, e := os.Lstat(filepath.Join(root, name)); !errors.Is(e, os.ErrNotExist) {
			return fmt.Errorf("the Gateway folder has a different profile marker")
		}
	}
	return nil
}
