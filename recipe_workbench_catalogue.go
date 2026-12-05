package main

import (
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

type workbenchBuiltInIndexRecipe struct {
	ID       string             `json:"id"`
	Title    string             `json:"title"`
	Recipe   string             `json:"recipe"`
	Source   workbenchTextScope `json:"source"`
	Archived bool               `json:"archived,omitempty"`
}

func workbenchBuiltInIndexRecipes() ([]workbenchBuiltInIndexRecipe, error) {
	seen := make(map[string]bool)
	recipes := []workbenchBuiltInIndexRecipe{}
	for _, index := range indexDefinitions() {
		if index.Locked || (!index.Buildable && index.ID != "headers" && index.ID != blockHeightIndex) {
			continue
		}
		variants := []indexExecutableRecipe{{Name: index.Name, Definition: index.ExecutableRecipe}}
		variants = append(variants, index.ExecutableRecipeVariants...)
		for _, variant := range variants {
			if len(variant.Definition) == 0 {
				continue
			}
			definition, err := parseRecipe(variant.Definition)
			if err != nil {
				return nil, err
			}
			if seen[definition.ID] {
				continue
			}
			source, err := readShippedRecipeLines(definition.ID)
			if err != nil {
				return nil, err
			}
			start, end := definition.Origin, definition.Origin+1
			scope := workbenchTextScope{Mode: "range", Start: &start, End: &end}
			recipes = append(recipes, workbenchBuiltInIndexRecipe{ID: definition.ID, Title: variant.Name, Recipe: source, Source: scope})
			seen[definition.ID] = true
		}
	}
	// Expose the complete text library without enabling retired native tracks.
	files, err := fs.Glob(shippedRecipeLines, "recipes/lines/*.recipe")
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		id := strings.TrimSuffix(strings.TrimPrefix(file, "recipes/lines/"), ".recipe")
		if seen[id] {
			continue
		}
		source, err := readShippedRecipeLines(id)
		if err != nil {
			return nil, err
		}
		program, err := compileRecipeLines(source)
		if err != nil {
			return nil, fmt.Errorf("bundled recipe %s: %w", id, err)
		}
		def := program.definition
		start, end := def.Origin, def.Origin+1
		recipes = append(recipes, workbenchBuiltInIndexRecipe{ID: id, Title: def.Name, Recipe: source, Archived: true,
			Source: workbenchTextScope{Mode: "range", Start: &start, End: &end}})
	}
	return recipes, nil
}

func workbenchTextPreviewRange(scope workbenchTextScope) (height int64, count int, err error) {
	switch {
	case scope.Mode == "single" && scope.Height != nil && *scope.Height >= 0:
		return *scope.Height, 1, nil
	case scope.Mode == "range" && scope.Start != nil && scope.End != nil && *scope.Start >= 0 &&
		*scope.End >= *scope.Start && *scope.End-*scope.Start <= 1:
		return *scope.Start, int(*scope.End-*scope.Start) + 1, nil
	default:
		return 0, 0, fmt.Errorf("choose one height or two consecutive heights for the trial")
	}
}

func (a *app) runWorkbenchTextPreview(w http.ResponseWriter, r *http.Request, program *recipeProgram, req workbenchTextRequest) {
	height, count, err := workbenchTextPreviewRange(req.Source)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	document, err := recipeMarshalDocument(program.definition)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err)
		return
	}
	preview := recipePreviewRequest{
		Action: "test", RecipeJSON: string(document), Count: count,
		Input: recipePreviewInput{Kind: "local", Height: height},
	}
	result := a.recipePreview(r.Context(), preview)
	if result.Status == "missing_input" && result.missingBody != nil {
		if !req.FetchMissing {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			writeJSON(w, map[string]any{
				"error":     fmt.Sprintf("The local preview has no block body at height %d.", result.missingBody.Height),
				"can_fetch": true,
			})
			return
		}
		result, err = a.fetchWorkbenchPreview(r.Context(), preview, *result.missingBody)
		if err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err)
			return
		}
	}
	switch result.Status {
	case "ok", "empty", "bounded":
	default:
		message := strings.Join(result.Diagnostics, "; ")
		if message == "" {
			message = result.Explanation
		}
		jsonError(w, http.StatusUnprocessableEntity, fmt.Errorf("%s", message))
		return
	}
	evidence := strings.TrimSpace(result.Explanation + " " + strings.Join(result.Diagnostics, " "))
	writeJSON(w, map[string]any{
		"count": len(result.Rows), "rows": result.Rows, "kind": result.Source, "status": result.Status,
		"schema":          []workbenchTextField{{"table", "text"}, {"key", "text"}, {"value", "object"}},
		"source_receipts": result.Inputs, "scope": result.Scope, "evidence": evidence,
	})
}
