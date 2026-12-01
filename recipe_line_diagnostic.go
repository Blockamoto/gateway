package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Preserve the compiler's diagnostic, mapping its structural location back to
// the edited line when that location identifies a declaration or projection.
func compileLocatedRecipeLines(d recipeDefinition, lines []recipeLine, bodyStart int) (*recipeProgram, error) {
	p, err := compileRecipe(d)
	if err == nil {
		return p, nil
	}
	var diagnostic *recipeDiagnostic
	if !errors.As(err, &diagnostic) {
		return nil, err
	}
	parts := strings.Split(strings.TrimPrefix(diagnostic.Pointer, "/"), "/")
	keys := map[string]string{"id": "recipe", "name": "name", "source": "source", "origin": "origin", "history": "history", "storage": "storage", "execution_profile": "profile", "tables": "table", "exports": "export", "lookups": "lookup", "dependencies": "dependency"}
	if parts[0] == "steps" && len(parts) > 1 {
		i, e := strconv.Atoi(parts[1])
		if e == nil && i >= 0 && i < len(lines)-bodyStart {
			return nil, fmt.Errorf("line %d: %w", lines[bodyStart+i].number, err)
		}
	}
	if key := keys[parts[0]]; key != "" {
		occurrence := 0
		if len(parts) > 1 {
			if i, e := strconv.Atoi(parts[1]); e == nil {
				occurrence = i
			}
		}
		for _, line := range lines[:bodyStart] {
			if strings.HasPrefix(line.text, key+" ") {
				if occurrence == 0 {
					return nil, fmt.Errorf("line %d: %w", line.number, err)
				}
				occurrence--
			}
		}
	}
	return nil, err
}
