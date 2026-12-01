package main

// A recipe document is one interoperable JSON object. Only gateway.recipe is
// executable; other namespaces and Gateway features belong to their authors.
// The internal AST is deliberately separate from this public representation.
import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type recipeDocument struct {
	Definition recipeDefinition
	RecipeJSON []byte
	JSON       []byte
}

func recipeDocumentDiagnostic(err error) error {
	var diagnostic *recipeDiagnostic
	if errors.As(err, &diagnostic) {
		copy := *diagnostic
		copy.Pointer = "/gateway/recipe" + copy.Pointer
		return &copy
	}
	return fmt.Errorf("gateway.recipe: %w", err)
}

func recipeDocumentObject(raw []byte, pointer string) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, recipeDiagnosticAt("RECIPE_DOCUMENT_SHAPE", pointer, "JSON object required")
	}
	return object, nil
}

func recipeDocumentExactKey(object map[string]json.RawMessage, key, pointer string) (json.RawMessage, error) {
	for name := range object {
		if name != key && strings.EqualFold(name, key) {
			return nil, recipeDiagnosticAt("RECIPE_DOCUMENT_KEY", pointer+"/"+recipePointerPart(name), "structural names are case-sensitive")
		}
	}
	raw, ok := object[key]
	if !ok {
		return nil, recipeDiagnosticAt("RECIPE_DOCUMENT_REQUIRED", pointer+"/"+key, "required namespace or recipe is missing")
	}
	return raw, nil
}

func recipeReadDocument(raw []byte) (recipeDocument, error) {
	var result recipeDocument
	if len(raw) > recipeMaxDefinitionBytes {
		return result, fmt.Errorf("recipe document exceeds byte limit")
	}
	if err := recipeValidateJSON(raw); err != nil {
		return result, fmt.Errorf("invalid recipe document: %w", err)
	}
	root, err := recipeDocumentObject(raw, "")
	if err != nil {
		return result, err
	}
	// An explicitly marked flat recipe would introduce a second authority.
	// Other independent namespaces, including a key named id, remain opaque.
	var flatFormat string
	if json.Unmarshal(root["format"], &flatFormat) == nil && flatFormat == "gateway-recipe" {
		return result, recipeDiagnosticAt("RECIPE_DOCUMENT_AUTHORITY", "/format", "executable recipes belong only beneath gateway.recipe")
	}
	gatewayRaw, err := recipeDocumentExactKey(root, "gateway", "")
	if err != nil {
		return result, err
	}
	gateway, err := recipeDocumentObject(gatewayRaw, "/gateway")
	if err != nil {
		return result, err
	}
	recipeRaw, err := recipeDocumentExactKey(gateway, "recipe", "/gateway")
	if err != nil {
		return result, err
	}
	object, err := recipeDocumentObject(recipeRaw, "/gateway/recipe")
	if err != nil {
		return result, err
	}
	for key := range object {
		if strings.EqualFold(key, "format") {
			return result, recipeDiagnosticAt("RECIPE_DOCUMENT_FORMAT", "/gateway/recipe/"+recipePointerPart(key), "the gateway.recipe namespace identifies this format")
		}
	}
	d, err := parseRecipeDefinition(recipeRaw)
	if err != nil {
		return result, recipeDocumentDiagnostic(err)
	}
	if d.Version != 1 {
		return result, recipeDiagnosticAt("RECIPE_UNSUPPORTED_VERSION", "/gateway/recipe/version", "recipe version must be integer 1")
	}
	d.Format = "gateway-recipe"
	result.Definition = d
	result.RecipeJSON = bytes.Clone(recipeRaw)
	result.JSON = bytes.Clone(raw)
	return result, nil
}

func parseRecipe(raw []byte) (recipeDefinition, error) {
	document, err := recipeReadDocument(raw)
	return document.Definition, err
}

// New documents created from a checked internal AST have one public form.
// Imported documents are retained verbatim rather than reconstructed here.
func recipeMarshalDocument(d recipeDefinition) ([]byte, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	delete(fields, "format")
	return json.Marshal(map[string]any{"gateway": map[string]any{"recipe": fields}})
}
