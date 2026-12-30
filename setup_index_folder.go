package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"./internal/appdir"
	"./internal/updateapply"
)

// Table data follows the selected index folder. Chain state remains in the
// owned profile. Separate profiles never share a writer.
var gatewayIndexFolderMu sync.RWMutex

type gatewayIndexChoice struct {
	Directory string `json:"directory"`
	Container string `json:"container"`
}

func indexChoiceFile(profile string) string {
	return filepath.Join(profile, "timeline-index-location.json")
}

func readIndexChoice(profile string) (gatewayIndexChoice, error) {
	raw, err := recipeStoreReadBounded(indexChoiceFile(profile), 32<<10)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = recipeStoreReadBounded(filepath.Join(profile, "alchemy-index-location.json"), 32<<10)
	}
	if errors.Is(err, os.ErrNotExist) {
		return gatewayIndexChoice{Directory: profile}, nil
	}
	if err != nil {
		return gatewayIndexChoice{}, err
	}
	var choice gatewayIndexChoice
	if json.Unmarshal(raw, &choice) != nil || !filepath.IsAbs(choice.Directory) || filepath.Clean(choice.Directory) != choice.Directory ||
		(choice.Container == "" && choice.Directory != profile) || (choice.Container != "" && (!strings.HasPrefix(choice.Container, "Gateway-index-") || filepath.Base(choice.Container) != choice.Container)) {
		return gatewayIndexChoice{}, fmt.Errorf("invalid Gateway index location")
	}
	return choice, nil
}
func gatewayIndexSelection(profile string) string {
	root, err := filepath.Abs(profile)
	if err != nil {
		return ""
	}
	choice, err := readIndexChoice(root)
	if err != nil {
		return ""
	}
	return choice.Directory
}
func gatewayIndexRoot(profile string) (string, error) {
	choice, err := readIndexChoice(profile)
	if err != nil {
		return "", err
	}
	if choice.Container == "" {
		return profile, nil
	}
	root := filepath.Join(choice.Directory, choice.Container)
	if err = updateapply.CheckPath(root); err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("Gateway index folder is unavailable. Reconnect the drive containing %s", root)
	}
	return root, nil
}

func setGatewayIndexFolder(profile, selected string) (string, error) {
	profile, err := filepath.Abs(profile)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(selected) || strings.HasPrefix(selected, `\\`) || strings.HasPrefix(selected, "//") {
		return "", fmt.Errorf("choose an absolute local folder for Gateway indexes")
	}
	selected = filepath.Clean(selected)
	if err = updateapply.CheckPath(selected); err != nil {
		return "", err
	}
	if info, err := os.Stat(selected); err != nil || !info.IsDir() {
		return "", fmt.Errorf("choose an existing folder for Gateway indexes")
	}
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	current, err := gatewayIndexRoot(profile)
	if err != nil {
		return "", err
	}
	if selected == gatewayIndexSelection(profile) {
		return selected, nil
	}
	for _, namespace := range []string{timelineNamespace, legacyTableNamespace} {
		for _, name := range []string{
			"track-results-v1", "block-dex-v1", "range-dex-v1",
			filepath.Join(tableFieldDirectory, tableBlockHashFile),
			filepath.Join(tableFieldDirectory, bitcoinFieldFile),
			filepath.Join(tableFieldDirectory, tableRunsDirectory),
			filepath.Join(tableFieldDirectory, tableSegmentDirectory),
			filepath.Join(tableFieldDirectory, tableLiveDirectory),
			filepath.Join(tableFieldDirectory, transactionsDirectory),
			filepath.Join(tableFieldDirectory, "utxo-v1"),
			filepath.Join(tableFieldDirectory, secondaryDirectory),
			filepath.Join(tableFieldDirectory, locatorDirectory),
		} {
			path := filepath.Join(current, namespace, name)
			if err = updateapply.CheckPath(path); err != nil {
				return "", err
			}
			if _, err = os.Lstat(path); err == nil {
				return "", fmt.Errorf("this profile already has indexed data. Keep its current folder to retain access")
			}
			if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	choice := gatewayIndexChoice{Directory: selected}
	if selected != profile {
		if err := rejectNestedGatewayData(selected, ""); err != nil {
			return "", err
		}
		// Reserve an isolated directory. Never adopt or overwrite files already
		// in a user's chosen folder, even if another Gateway profile uses it.
		root, err := os.MkdirTemp(selected, "Gateway-index-")
		if err != nil {
			return "", fmt.Errorf("cannot create a Gateway index in that folder: %w", err)
		}
		choice.Container = filepath.Base(root)
	}
	raw, err := json.Marshal(choice)
	if err != nil {
		return "", err
	}
	if err = atomicWriteBytes(indexChoiceFile(profile), raw); err != nil {
		return "", err
	}
	return selected, nil
}

func (a *app) handleIndexFolder(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("choose the index folder in local Gateway setup"))
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		http.Error(w, "application/json required", 415)
		return
	}
	var in struct {
		Directory string `json:"directory"`
	}
	if !satlineBody(w, r, &in) {
		return
	}
	if setupRetentionFor(a.indexRunSnapshot()).Locked || a.rawRange.snapshot().locked() {
		jsonError(w, 409, fmt.Errorf("finish the current run before changing the index location"))
		return
	}
	if tableMobileBuild != "" && in.Directory != a.dataDir && !appdir.Volume(in.Directory) {
		jsonError(w, 400, fmt.Errorf("choose an app storage drive in the Android picker"))
		return
	}
	dir, err := setGatewayIndexFolder(a.dataDir, in.Directory)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	writeJSON(w, map[string]string{"index_directory": dir})
}
