package main

import (
	"fmt"
	"net/http"
	"strings"
)

type workbenchBuiltInIndexRecipe struct {
	ID     string             `json:"id"`
	Title  string             `json:"title"`
	Recipe string             `json:"recipe"`
	Source workbenchTextScope `json:"source"`
}

func workbenchBuiltInIndexRecipes() ([]workbenchBuiltInIndexRecipe, error) {
	seen := make(map[string]bool)
	recipes := []workbenchBuiltInIndexRecipe{}
	for _, index := range indexDefinitions() {
		if index.Locked || (!index.Buildable && index.ID != "headers") {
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
			title := variant.Name
			switch definition.ID {
			case "sat-state":
				title = "Sats · current output ranges"
			case "sat-ranges":
				title = "Sats · retain spent output ranges"
			}
			start, end := definition.Origin, definition.Origin+1
			scope := workbenchTextScope{Mode: "range", Start: &start, End: &end}
			recipes = append(recipes, workbenchBuiltInIndexRecipe{definition.ID, title, source, scope})
			seen[definition.ID] = true
		}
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
		return 0, 0, fmt.Errorf("choose one local block or two consecutive local blocks for the trial")
	}
}

func (a *app) runWorkbenchTextPreview(w http.ResponseWriter, r *http.Request, program *recipeProgram, scope workbenchTextScope) {
	height, count, err := workbenchTextPreviewRange(scope)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	document, err := recipeMarshalDocument(program.definition)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err)
		return
	}
	result := a.recipePreview(r.Context(), recipePreviewRequest{
		Action: "test", RecipeJSON: string(document), Count: count,
		Input: recipePreviewInput{Kind: "local", Height: height},
	})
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
