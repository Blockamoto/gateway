package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWorkbenchTextCatalogueAndDormantSatDraft(t *testing.T) {
	profile := t.TempDir()
	a := &app{dataDir: profile}
	request := func(method string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1/api/v1/index/recipes/text", bytes.NewReader(body))
		r.RemoteAddr = "127.0.0.1:53123"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.handleIndexAPI(w, r)
		return w
	}
	catalog := request(http.MethodGet, nil)
	var entries struct {
		Recipes []workbenchBuiltInIndexRecipe `json:"recipes"`
	}
	if catalog.Code != http.StatusOK || json.Unmarshal(catalog.Body.Bytes(), &entries) != nil || len(entries.Recipes) != 44 {
		t.Fatalf("text catalog: %d %s", catalog.Code, catalog.Body)
	}
	seen := map[string]bool{}
	for _, recipe := range entries.Recipes {
		source, err := readShippedRecipeLines(recipe.ID)
		if err != nil || source != recipe.Recipe || seen[recipe.ID] {
			t.Errorf("missing, changed or repeated %s", recipe.ID)
		}
		seen[recipe.ID] = true
		core := recipe.ID == "headers" || recipe.ID == "blocks"
		if recipe.Archived == core {
			t.Errorf("wrong section for %s", recipe.ID)
		}
	}
	validateBody, _ := json.Marshal(workbenchTextRequest{Action: "validate", Recipe: builtinSatStateLines})
	validate := request(http.MethodPost, validateBody)
	if validate.Code != http.StatusOK || !strings.Contains(validate.Body.String(), `"valid":true`) {
		t.Fatalf("validate: %d %s", validate.Code, validate.Body)
	}
	start, end := int64(0), int64(1)
	runBody, _ := json.Marshal(workbenchTextRequest{
		Action: "run", Recipe: builtinSatStateLines, Source: workbenchTextScope{Mode: "range", Start: &start, End: &end},
	})
	run := request(http.MethodPost, runBody)
	if run.Code != http.StatusForbidden || !strings.Contains(run.Body.String(), "native Sat trials are unavailable") {
		t.Fatalf("run: %d %s", run.Code, run.Body)
	}
	if files, err := os.ReadDir(profile); err != nil || len(files) != 0 {
		t.Fatalf("trial wrote to the Gateway profile: %v %v", files, err)
	}
}
