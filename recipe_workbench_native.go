package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
)

type workbenchTextScope struct {
	Mode   string `json:"mode"`
	Height *int64 `json:"height,omitempty"`
	Start  *int64 `json:"start,omitempty"`
	End    *int64 `json:"end,omitempty"`
}

type workbenchTextRequest struct {
	FetchMissing bool               `json:"fetch_missing,omitempty"`
	Action       string             `json:"action"`
	Recipe       string             `json:"recipe"`
	Source       workbenchTextScope `json:"source"`
}

type workbenchTextField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func (a *app) handleRecipeWorkbenchText(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("index recipes are local only"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("index recipes accept no query parameters"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		recipes, err := workbenchBuiltInIndexRecipes()
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, map[string]any{"recipes": recipes})
	case http.MethodPost:
		a.handleRecipeWorkbenchTextRun(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET or POST required"))
	}
}

func (a *app) handleRecipeWorkbenchTextRun(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		jsonError(w, http.StatusUnsupportedMediaType, fmt.Errorf("application/json required"))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 6*recipePreviewDraftBytes+4096))
	if err != nil {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("one bounded JSON request is required"))
		return
	}
	if err = recipeValidateJSON(body); err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	var req workbenchTextRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	if req.Action != "validate" && req.Action != "run" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("choose validate or run"))
		return
	}
	p, err := compileRecipeLines(req.Recipe)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	if req.Action == "validate" {
		writeJSON(w, map[string]any{
			"valid": true, "message": "Valid index recipe · " + p.definition.Name,
			"kind": p.definition.Source, "schema": []workbenchTextField{}, "semantic_hash": p.semanticHash(),
		})
		return
	}
	if p.definition.Source == recipeSatSource {
		jsonError(w, http.StatusForbidden, fmt.Errorf("native Sat trials are unavailable in this baseline"))
		return
	}
	a.runWorkbenchTextPreview(w, r, p, req)
}
