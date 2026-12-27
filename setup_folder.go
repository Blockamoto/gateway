package main

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"sync"
)

// A second tab must not open another modal dialog while one is outstanding.
var setupFolderMu sync.Mutex
var errSetupFolderUnsupported = errors.New("The folder picker is available on Windows. Enter the folder path manually.")

func (a *app) handleSetupFolder(w http.ResponseWriter, r *http.Request) {
	serveSetupFolder(w, r, pickSetupFolder)
}

// Selection previews a local path only. Normal setup validation and saving
// still take place when the user confirms the connection.
func serveSetupFolder(w http.ResponseWriter, r *http.Request, pick func(string) (string, error)) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("folder selection is only available in local Gateway setup"))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		jsonError(w, http.StatusUnsupportedMediaType, fmt.Errorf("application/json required"))
		return
	}
	var req struct {
		Kind string `json:"kind"`
	}
	if !satlineBody(w, r, &req) {
		return
	}
	var title string
	switch req.Kind {
	case "gateway":
		title = "Choose a folder for Gateway indexes"
	case "gateway-source":
		title = "Choose the earlier Gateway Data folder for read-only block access"
	case "core":
		title = "Choose your Bitcoin Core data folder"
	case "blocks":
		title = "Choose the folder containing Bitcoin Core block files"
	default:
		jsonError(w, http.StatusBadRequest, fmt.Errorf("choose a Gateway index, Core data or blocks folder"))
		return
	}
	if !setupFolderMu.TryLock() {
		jsonError(w, http.StatusConflict, fmt.Errorf("a folder picker is already open"))
		return
	}
	defer setupFolderMu.Unlock()
	if r.Context().Err() != nil {
		return
	}
	path, err := pick(title)
	if errors.Is(err, errSetupFolderUnsupported) {
		jsonError(w, http.StatusNotImplemented, err)
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, fmt.Errorf("could not open the folder picker. Enter the folder path manually"))
		return
	}
	writeJSON(w, map[string]string{"path": path})
}
