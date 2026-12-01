package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"reflect"
)

const workbenchTextMember = "recipe_text"

type workbenchRegisterRequest struct {
	Recipe               string `json:"recipe"`
	PreviousRevision     string `json:"previous_revision,omitempty"`
	PreviousSemanticHash string `json:"previous_semantic_hash,omitempty"`
}

type workbenchRegisteredRecipe struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Revision     string `json:"revision"`
	SemanticHash string `json:"semantic_hash"`
	Runnable     bool   `json:"runnable"`
	Recipe       string `json:"recipe,omitempty"`
	Note         string `json:"note,omitempty"`
}

func workbenchRecipeSummary(v recipeRegistryView) workbenchRegisteredRecipe {
	return workbenchRegisteredRecipe{
		ID: v.Recipe.ID, Title: v.Recipe.Name, Revision: v.Revision,
		SemanticHash: v.SemanticHash, Runnable: v.Runnable,
	}
}

// Locate a member of a registry-validated JSON object. Keeping the byte spans
// lets a text edit preserve the spelling, order and whitespace of other namespaces.
func workbenchMemberSpan(raw []byte, name string) (int, int, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return 0, 0, false, fmt.Errorf("invalid recipe document object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return 0, 0, false, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return 0, 0, false, err
		}
		if key == name {
			end := int(dec.InputOffset())
			return end - len(value), end, true, nil
		}
	}
	_, err = dec.Token()
	closeAt := int(dec.InputOffset()) - 1
	return closeAt, closeAt, false, err
}

func workbenchDocumentSource(view recipeRegistryView) (string, error) {
	if !view.Validated {
		return "", fmt.Errorf("%s", view.Note)
	}
	root := []byte(view.RecipeJSON)
	gs, ge, _, err := workbenchMemberSpan(root, "gateway")
	if err != nil {
		return "", err
	}
	gateway := root[gs:ge]
	ts, te, present, err := workbenchMemberSpan(gateway, workbenchTextMember)
	if err != nil {
		return "", err
	}
	var source string
	if present {
		if err := json.Unmarshal(gateway[ts:te], &source); err != nil {
			return "", fmt.Errorf("saved recipe text is invalid")
		}
	} else {
		source, err = formatRecipeLines(view.Recipe)
		if err != nil {
			return "", fmt.Errorf("this definition cannot be opened in the text editor: %w", err)
		}
	}
	checked, err := compileRecipeLines(source)
	if err != nil || checked.definition.ID != view.Recipe.ID || checked.definition.Name != view.Recipe.Name || checked.semanticHash() != view.SemanticHash {
		return "", fmt.Errorf("editable recipe text does not reproduce the registered definition")
	}
	return source, nil
}

// gateway.recipe is the only executable object. gateway.recipe_text retains
// the exact editor source and is covered by the ordinary revision receipt.
func workbenchRegistryDocument(p *recipeProgram, source string, old recipeRegistryView) ([]byte, error) {
	document, err := recipeMarshalDocument(p.definition)
	if err != nil {
		return nil, err
	}
	var replacement struct {
		Gateway struct {
			Recipe json.RawMessage `json:"recipe"`
		} `json:"gateway"`
	}
	if err = json.Unmarshal(document, &replacement); err != nil {
		return nil, err
	}
	if old.RecipeJSON != "" {
		document = []byte(old.RecipeJSON)
	}
	gs, ge, _, err := workbenchMemberSpan(document, "gateway")
	if err != nil {
		return nil, err
	}
	gateway := document[gs:ge]
	rs, re, _, err := workbenchMemberSpan(gateway, "recipe")
	if err != nil {
		return nil, err
	}
	executable := replacement.Gateway.Recipe
	if old.Validated && old.SemanticHash == p.semanticHash() {
		// A title or comment edit keeps imported layout and exact AST bytes.
		executable = gateway[rs:re]
		if old.Recipe.Name != p.definition.Name {
			ns, ne, _, err := workbenchMemberSpan(executable, "name")
			if err != nil {
				return nil, err
			}
			name, _ := json.Marshal(p.definition.Name)
			executable = bytes.Join([][]byte{executable[:ns], name, executable[ne:]}, nil)
		}
	}
	gateway = bytes.Join([][]byte{gateway[:rs], executable, gateway[re:]}, nil)
	ts, te, present, err := workbenchMemberSpan(gateway, workbenchTextMember)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	if !present {
		// A valid Gateway object always already contains its recipe member.
		encoded = append([]byte(`,"`+workbenchTextMember+`":`), encoded...)
	}
	return bytes.Join([][]byte{document[:gs], gateway[:ts], encoded, gateway[te:], document[ge:]}, nil), nil
}

func (a *app) handleWorkbenchRegisteredRecipes(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("index recipes are local only"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		query, err := url.ParseQuery(r.URL.RawQuery)
		switch {
		case err != nil:
			jsonError(w, http.StatusBadRequest, fmt.Errorf("invalid recipe query"))
		case len(query) == 0:
			recipeRegistryMu.Lock()
			views, err := recipeRegistryList(a.dataDir)
			recipeRegistryMu.Unlock()
			if err != nil {
				jsonError(w, http.StatusConflict, err)
				return
			}
			recipes := make([]workbenchRegisteredRecipe, 0, len(views))
			for _, view := range views {
				recipes = append(recipes, workbenchRecipeSummary(view))
			}
			writeJSON(w, map[string]any{"recipes": recipes})
		case len(query) == 1 && len(query["id"]) == 1 && recipeRegistryID.MatchString(query.Get("id")):
			recipeRegistryMu.Lock()
			view, err := recipeRegistryRead(a.dataDir, query.Get("id"), "")
			recipeRegistryMu.Unlock()
			if os.IsNotExist(err) {
				jsonError(w, http.StatusNotFound, fmt.Errorf("registered recipe not found"))
				return
			}
			if err != nil {
				jsonError(w, http.StatusConflict, err)
				return
			}
			entry := workbenchRecipeSummary(view)
			entry.Recipe, err = workbenchDocumentSource(view)
			if err != nil {
				jsonError(w, http.StatusConflict, err)
				return
			}
			entry.Note = view.Note
			writeJSON(w, map[string]any{"entry": entry})
		default:
			jsonError(w, http.StatusBadRequest, fmt.Errorf("expected one valid recipe id"))
		}
	case http.MethodPost:
		a.registerWorkbenchRecipe(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET or POST required"))
	}
}

func (a *app) registerWorkbenchRecipe(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("recipe writes accept no query parameters"))
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		jsonError(w, http.StatusUnsupportedMediaType, fmt.Errorf("application/json required"))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, recipeRegistryMaxHTTPBytes))
	if err != nil {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("one bounded JSON recipe request is required"))
		return
	}
	var req workbenchRegisterRequest
	if err = recipeValidateJSON(body); err == nil {
		err = recipeCheckJSONShape(body, reflect.TypeOf(req), "")
	}
	if err == nil {
		err = json.Unmarshal(body, &req)
	}
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	if req.PreviousRevision != "" && !recipeStoreHashValid(req.PreviousRevision) || req.PreviousSemanticHash != "" && !recipeStoreHashValid(req.PreviousSemanticHash) {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("invalid previous revision or semantic hash"))
		return
	}
	p, err := compileRecipeLines(req.Recipe)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	var old recipeRegistryView
	if req.PreviousRevision != "" {
		recipeRegistryMu.Lock()
		old, err = recipeRegistryRead(a.dataDir, p.definition.ID, req.PreviousRevision)
		recipeRegistryMu.Unlock()
		if err != nil {
			jsonError(w, http.StatusConflict, fmt.Errorf("cannot read previous recipe revision; reload before saving"))
			return
		}
	}
	document, err := workbenchRegistryDocument(p, req.Recipe, old)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	view, canonical, err := recipeRegistryCompile(document)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	if view.SemanticHash != p.semanticHash() || view.Recipe.ID != p.definition.ID || view.Recipe.Name != p.definition.Name {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("recipe text does not reproduce the compiled definition"))
		return
	}
	recipeRegistryMu.Lock()
	view, err = recipeRegistrySave(r.Context(), a.dataDir, view, canonical, req.PreviousSemanticHash, req.PreviousRevision)
	recipeRegistryMu.Unlock()
	if err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	entry := workbenchRecipeSummary(view)
	entry.Recipe, entry.Note = req.Recipe, view.Note
	writeJSON(w, map[string]any{"entry": entry})
}
