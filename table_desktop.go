package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Set only for the packaged Table previews. Never initialise a working
// profile inside a signed app or a system-managed installation.
var tableSeedSHA256 string

func tableDesktopProfile(bin string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	resources := bin
	var parent string
	if tableMobileBuild != "" {
		return initialiseTableProfile(home, filepath.Join(home, "sample.zip"), tableSeedSHA256)
	}
	switch runtime.GOOS {
	case "darwin":
		resources = filepath.Join(bin, "..", "Resources")
		parent = filepath.Join(home, "Library", "Application Support", "Gateway Table Preview")
	case "linux":
		if _, err := os.Lstat(filepath.Join(bin, "portable.marker")); err == nil {
			parent = bin
		} else if !os.IsNotExist(err) {
			return "", err
		} else {
			base := os.Getenv("XDG_DATA_HOME")
			if !filepath.IsAbs(base) {
				base = filepath.Join(home, ".local", "share")
			}
			parent = filepath.Join(base, "gateway-table-preview")
		}
	default:
		return "", fmt.Errorf("unsupported Table preview platform")
	}
	return initialiseTableProfile(parent, filepath.Join(resources, "sample.zip"), tableSeedSHA256)
}

func initialiseTableProfile(parent, seed, digest string) (string, error) {
	target := filepath.Join(parent, "blocks-on-demand-data")
	if entry, err := os.Lstat(target); err == nil {
		if !entry.IsDir() {
			return "", fmt.Errorf("expected a Table profile directory at %s", target)
		}
		settings, err := os.Lstat(filepath.Join(target, "settings.json"))
		if err != nil || !settings.Mode().IsRegular() {
			return "", fmt.Errorf("incomplete Table profile at %s; refusing to overwrite it", target)
		}
		return target, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	// Only accept the exact seed generated with this executable. Stage it on
	// the same filesystem so an interrupted launch cannot expose partial data.
	data, err := os.ReadFile(seed)
	if err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return "", fmt.Errorf("Table sample checksum mismatch")
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	if _, err := fs.Stat(reader, "settings.json"); err != nil {
		return "", err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".table-init-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := os.CopyFS(stage, reader); err != nil {
		return "", err
	}
	if err := os.Rename(stage, target); err != nil {
		return "", err
	}
	return target, nil
}
