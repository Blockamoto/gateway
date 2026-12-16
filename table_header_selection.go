package main

import (
	"fmt"
	"net/http"
)

// This only retires the onboarding selection. It never deletes columns, stops
// the header verifier, or lets an old tab cancel a later choice.
func (a *app) stopAutomaticHeaderFields(w http.ResponseWriter, r *http.Request) {
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Epoch string `json:"epoch"`
	}
	if !indexRequestBody(w, r, &body) {
		return
	}

	a.settingsMu.RLock()
	old := a.settings
	a.settingsMu.RUnlock()
	if body.Epoch == "" || old.AutoHeaderFields != body.Epoch {
		jsonError(w, http.StatusConflict, fmt.Errorf("Header selection changed. Refresh Timeline to see the current selection."))
		return
	}
	if err := a.updateSettingsFrom(&old, func(next *appSettings) { next.AutoHeaderFields = "" }); err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
