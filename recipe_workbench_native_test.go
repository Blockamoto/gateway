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

func TestWorkbenchTextSatTrialUsesVerifiedGenesisAndBlockOne(t *testing.T) {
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
	if catalog.Code != http.StatusOK || !strings.Contains(catalog.Body.String(), "sat-state") {
		t.Fatalf("text catalog: %d %s", catalog.Code, catalog.Body)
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
	var result struct {
		Rows           []workbenchSatRow    `json:"rows"`
		SourceReceipts []recipePreviewInput `json:"source_receipts"`
	}
	if run.Code != http.StatusOK || json.Unmarshal(run.Body.Bytes(), &result) != nil || len(result.Rows) != 2 ||
		len(result.SourceReceipts) != 2 {
		t.Fatalf("run: %d %s", run.Code, run.Body)
	}
	for pos, row := range result.Rows {
		wantStart := uint64(pos) * 5_000_000_000
		if row.Height != int64(pos) || row.OutputIndex != 0 || row.ValueSats != 5_000_000_000 || len(row.Ranges) != 1 ||
			row.Ranges[0] != (satRange{wantStart, wantStart + 5_000_000_000}) || result.SourceReceipts[pos].Source != "bundled_sample" {
			t.Fatalf("unexpected sample row: %+v", row)
		}
	}
	if result.Rows[0].State != "genesis_unspendable" || result.Rows[1].State != "unspent" {
		t.Fatalf("genesis/spendable states: %+v", result.Rows)
	}
	if files, err := os.ReadDir(profile); err != nil || len(files) != 0 {
		t.Fatalf("trial wrote to the Gateway profile: %v %v", files, err)
	}
}
