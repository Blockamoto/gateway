package main

// Profile-scoped, read-only access to saved recipe definitions. This is not
// run admission: a caller must separately bind and fence the returned revision,
// semantic hash, source authority, dependencies and consent through publication.
import (
	"context"
	"encoding/json"
	"fmt"
)

type resolvedSavedRecipe struct {
	ID                  string                     `json:"id"`
	Revision            string                     `json:"revision"`
	SemanticHash        string                     `json:"semantic_hash"`
	Source              string                     `json:"source"`
	Origin              int64                      `json:"origin"`
	History             string                     `json:"history"`
	Definition          recipeDefinition           `json:"definition"`
	DefinitionJSON      string                     `json:"definition_json"`
	SourceCapability    recipeSourceCapability     `json:"source_capability"`
	Functions           []recipeFunctionCapability `json:"functions"`
	Steps               []string                   `json:"steps"`
	CatalogueVersion    int                        `json:"catalogue_version"`
	Execution           string                     `json:"execution"`
	LegacyCompatibility string                     `json:"legacy_compatibility"`
}

func recipeResolveView(view recipeRegistryView) (resolvedSavedRecipe, error) {
	if !view.Validated {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe cannot be resolved under the current interpreter: %s", view.Note)
	}
	current, err := recipeRegistryCompileForRead([]byte(view.RecipeJSON), view.Recipe.ID)
	if err != nil {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe cannot be compiled: %w", err)
	}
	if current.SemanticHash != view.SemanticHash || current.Recipe.ID != view.Recipe.ID {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe semantic identity differs from the installed interpreter")
	}
	view.Recipe = current.Recipe
	return recipeDescribeRegistryRead(view)
}

// Only use directly on a fresh registry read. It already compiled the
// receipt-bound bytes and owns the returned definition. Caller-supplied
// views must still pass through recipeResolveView to recheck their identity.
func recipeDescribeRegistryRead(view recipeRegistryView) (resolvedSavedRecipe, error) {
	if !view.Validated {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe cannot be resolved under the current interpreter: %s", view.Note)
	}
	resolved, err := recipeDescribeResolvedView(view)
	if view.Recipe.ID == blockHeightIndex && err == nil {
		resolved.Execution = "archived"
	}
	return resolved, err
}

// Built-in dependency resolvers call this only after checking their exact
// installed scope, revision and semantic pins. A built-in is not registered as
// a user recipe, so it must not enter the public reserved-ID admission path.
func recipeResolveBuiltinProgram(program *recipeProgram, revision, semantic string) (resolvedSavedRecipe, error) {
	if program == nil || program.semanticHash() != semantic || !recipeStoreHashValid(revision) {
		return resolvedSavedRecipe{}, fmt.Errorf("builtin recipe identity is invalid")
	}
	canonical, err := json.Marshal(program.definition)
	if err != nil || recipeRegistryRevisionHash(semantic, canonical) != revision {
		return resolvedSavedRecipe{}, fmt.Errorf("builtin recipe revision differs from the installed program")
	}
	// Own every AST slice/map returned to callers; none may alias a frozen
	// installed program. Its private AST spelling retains the native identity.
	definition, err := parseRecipeDefinition(canonical)
	if err != nil {
		return resolvedSavedRecipe{}, err
	}
	raw, err := recipeMarshalDocument(definition)
	if err != nil {
		return resolvedSavedRecipe{}, err
	}
	return recipeDescribeResolvedView(recipeRegistryView{Recipe: definition, RecipeJSON: string(raw), JSONSHA256: recipeStoreHash(raw), Revision: revision, SemanticHash: semantic, Validated: true})
}

// The caller supplies an owned, already checked definition. Description never
// admits a run, writes a registry entry or substitutes missing source coverage.
func recipeDescribeResolvedView(view recipeRegistryView) (resolvedSavedRecipe, error) {
	var source recipeSourceCapability
	catalogue := recipeCatalogue()
	for _, candidate := range catalogue.Sources {
		if candidate.ID == view.Recipe.Source {
			source = candidate
			break
		}
	}
	if source.ID == "" {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe source capability is unavailable")
	}
	for _, state := range source.StateSources {
		if state.History == view.Recipe.History && state.Storage == view.Recipe.Storage {
			source.Fields, source.Functions, source.Steps, source.Events = state.Fields, state.Functions, state.Steps, state.Events
		}
	}
	supported := false
	for _, history := range source.Histories {
		if history == view.Recipe.History {
			supported = true
			break
		}
	}
	if !supported || !recipeStoreHashValid(view.Revision) || !recipeStoreHashValid(view.SemanticHash) {
		return resolvedSavedRecipe{}, fmt.Errorf("saved recipe capability or identity is invalid")
	}
	execution := "independent_finite_and_live"
	if recipeOrderedPublicEnabled && recipePrefixSource(view.Recipe.Source) && view.Recipe.History == "ordered" {
		execution = "ordered_finite_and_live"
	} else if recipeProjectionPublicEnabled && view.Recipe.Source == recipeUTXOProjectionSource {
		execution = "checkpoint_finite_and_live"
	} else if !recipeSparseSource(view.Recipe.Source) {
		execution = "source_scheduling_unavailable"
	} else if len(view.Recipe.Dependencies) != 0 {
		execution = "same_block_dependencies"
	}
	functions, steps := catalogue.Functions, catalogue.Steps
	if len(source.Functions) > 0 {
		functions = source.Functions
	}
	if len(source.Steps) > 0 {
		steps = source.Steps
	}
	return resolvedSavedRecipe{ID: view.Recipe.ID, Revision: view.Revision, SemanticHash: view.SemanticHash, Source: view.Recipe.Source, Origin: view.Recipe.Origin, History: view.Recipe.History, Definition: view.Recipe, DefinitionJSON: view.RecipeJSON, SourceCapability: source, Functions: functions, Steps: steps, CatalogueVersion: catalogue.Version, Execution: execution, LegacyCompatibility: "unverified"}, nil
}

// ResolveSavedRecipe reads current head when revision is empty. For an older
// revision the caller must provide the semantic hash saved at admission.
// Every revision requires its retained receipt; a changed or unknown profile
// cannot resume a run.
// expectedSemanticHash may also fence a current-head read.
func (a *app) ResolveSavedRecipe(ctx context.Context, id, revision, expectedSemanticHash string) (resolvedSavedRecipe, error) {
	if a == nil || a.dataDir == "" || ctx == nil {
		return resolvedSavedRecipe{}, fmt.Errorf("recipe profile and context are required")
	}
	if err := ctx.Err(); err != nil {
		return resolvedSavedRecipe{}, err
	}
	if revision != "" && !recipeStoreHashValid(revision) {
		return resolvedSavedRecipe{}, fmt.Errorf("invalid recipe revision")
	}
	if expectedSemanticHash != "" && !recipeStoreHashValid(expectedSemanticHash) {
		return resolvedSavedRecipe{}, fmt.Errorf("invalid expected recipe semantic hash")
	}
	recipeRegistryMu.Lock()
	defer recipeRegistryMu.Unlock()
	if err := ctx.Err(); err != nil {
		return resolvedSavedRecipe{}, err
	}
	current, err := recipeRegistryRead(a.dataDir, id, "")
	if err != nil {
		return resolvedSavedRecipe{}, fmt.Errorf("resolve saved recipe %q: %w", id, err)
	}
	target := current
	if revision != "" && revision != current.Revision {
		if expectedSemanticHash == "" {
			return resolvedSavedRecipe{}, fmt.Errorf("historical recipe resolution requires its admitted semantic hash")
		}
		target, err = recipeRegistryRead(a.dataDir, id, revision)
		if err != nil {
			return resolvedSavedRecipe{}, fmt.Errorf("resolve saved recipe revision: %w", err)
		}
	}
	if expectedSemanticHash != "" && target.SemanticHash != expectedSemanticHash {
		return resolvedSavedRecipe{}, fmt.Errorf("recipe semantic profile differs from the admitted hash")
	}
	if err := ctx.Err(); err != nil {
		return resolvedSavedRecipe{}, err
	}
	return recipeDescribeRegistryRead(target)
}

// ListSavedRecipes returns a consistent in-process registry snapshot for this
// app profile. One invalid published definition fails the entire list. It does
// not inspect or alter stores, assert coverage, or grant execution permission.
func (a *app) ListSavedRecipes(ctx context.Context) ([]resolvedSavedRecipe, error) {
	if a == nil || a.dataDir == "" || ctx == nil {
		return nil, fmt.Errorf("recipe profile and context are required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	recipeRegistryMu.Lock()
	defer recipeRegistryMu.Unlock()
	views, err := recipeRegistryList(a.dataDir)
	if err != nil {
		return nil, fmt.Errorf("list saved recipes: %w", err)
	}
	result := make([]resolvedSavedRecipe, 0, len(views))
	for _, view := range views {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item, err := recipeDescribeRegistryRead(view)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
