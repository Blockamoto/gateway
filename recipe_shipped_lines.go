package main

import (
	"fmt"
	"path"
)

func readShippedRecipeLines(id string) (string, error) {
	if !recipeRegistryID.MatchString(id) {
		return "", fmt.Errorf("invalid shipped recipe id")
	}
	contents, err := shippedRecipeLines.ReadFile(path.Join("recipes", "lines", id+".recipe"))
	if err != nil {
		return "", fmt.Errorf("shipped recipe %s: %w", id, err)
	}
	return string(contents), nil
}
