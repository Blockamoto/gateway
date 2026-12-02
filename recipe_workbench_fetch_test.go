package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func postWorkbenchTrial(a *app, req workbenchTextRequest) *httptest.ResponseRecorder {
	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/v1/index/recipes/text", bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:53123"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.handleIndexAPI(w, r)
	return w
}

func TestWorkbenchFetchAndRunTrial(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	a.settings.ServeData = false
	raw, hash := installBlockOneHeader063(t, a)
	genesis := testGenesisBlockPayload(t)
	dir := filepath.Join(a.dataDir, "archive", "blocks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, genesisHashDisplay+".block"), genesis, 0600); err != nil {
		t.Fatal(err)
	}
	// Even an armed Raw track must not turn this test into a retained write.
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	before := recipePreviewFiles(t, a.dataDir)
	start, end := int64(0), int64(1)
	source, err := readShippedRecipeLines("blocks")
	if err != nil {
		t.Fatal(err)
	}
	req := workbenchTextRequest{Action: "run", Recipe: source, Source: workbenchTextScope{Mode: "range", Start: &start, End: &end}}
	local := postWorkbenchTrial(a, req)
	if local.Code != http.StatusUnprocessableEntity || !strings.Contains(local.Body.String(), `"can_fetch":true`) || !strings.Contains(local.Body.String(), "height 1") {
		t.Fatalf("missing body: %d %s", local.Code, local.Body)
	}
	req.FetchMissing = true
	headers, err := readShippedRecipeLines("headers")
	if err != nil {
		t.Fatal(err)
	}
	headerReq := req
	headerReq.Recipe = headers
	if res := postWorkbenchTrial(a, headerReq); res.Code != 200 || !strings.Contains(res.Body.String(), `"local_selected_header"`) {
		t.Fatalf("header-only test: %d %s", res.Code, res.Body)
	}
	validation := req
	validation.Action = "validate"
	if res := postWorkbenchTrial(a, validation); res.Code != 200 {
		t.Fatalf("validate: %d %s", res.Code, res.Body)
	}
	invalid := req
	third := int64(2)
	invalid.Source.End = &third
	if res := postWorkbenchTrial(a, invalid); res.Code != 400 {
		t.Fatalf("accepted oversized fetch scope: %d %s", res.Code, res.Body)
	}
	if a.network.blockDownloads != nil {
		t.Fatal("local trial, header-only trial, validation or invalid scope started the downloader")
	}

	replied := make(chan error, 1)
	go func() {
		m, err := readMessage(remote)
		if err == nil && (m.command != "getdata" || !bytes.Equal(m.payload, sessionRepairBlockRequest(raw))) {
			err = fmt.Errorf("unexpected request %s %x", m.command, m.payload)
		}
		if err == nil {
			err = writeMessage(remote, "block", raw)
		}
		replied <- err
	}()
	if err := remote.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	res := postWorkbenchTrial(a, req)
	if err := <-replied; err != nil {
		t.Fatal(err)
	}
	var result struct {
		Status string
		Count  int
		Inputs []recipePreviewInput `json:"source_receipts"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || res.Code != 200 || result.Status != "ok" || result.Count != 2 ||
		len(result.Inputs) != 2 || result.Inputs[0].Hash != genesisHashDisplay || result.Inputs[1].Hash != hash ||
		result.Inputs[1].Source != "bitcoin-peer" || strings.Contains(result.Inputs[1].Label, session.peer.addr) {
		t.Fatalf("trial: %d %s", res.Code, res.Body)
	}
	if requests := a.bSourceStatus()["download_requests"]; requests != uint64(1) {
		t.Fatal("unexpected block requests", requests)
	}
	if !reflect.DeepEqual(before, recipePreviewFiles(t, a.dataDir)) {
		t.Fatal("peer trial changed the profile")
	}
}

func TestWorkbenchFetchFencesChangedSelection(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService
	a.network.mu.Unlock()
	raw, _ := installBlockOneHeader063(t, a)
	height := int64(1)
	source, err := readShippedRecipeLines("blocks")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- postWorkbenchTrial(a, workbenchTextRequest{Action: "run", Recipe: source, FetchMissing: true, Source: workbenchTextScope{Mode: "single", Height: &height}})
	}()
	if err := remote.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if m, err := readMessage(remote); err != nil || m.command != "getdata" {
		t.Fatal(m.command, err)
	}
	genesis := testGenesisBlockPayload(t)
	a.headerChainMu.Lock()
	err = os.WriteFile(a.headersPath, append(bytes.Clone(genesis[:80]), genesis[:80]...), 0600)
	a.headerChainMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err = writeMessage(remote, "block", raw); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "selected header changed") || strings.Contains(res.Body.String(), "source_receipts") {
		t.Fatalf("stale trial: %d %s", res.Code, res.Body)
	}
}

func TestWorkbenchFetchShowsVerifiedLargeBodyAtRowLimit(t *testing.T) {
	a, session, remote := sessionRepairRaw(t)
	block, _ := recipeDependencyReferenceBlock(t)
	installInventoryLiveHeader080(t, a, block)
	raw := block.verifiedRaw
	a.network.mu.Lock()
	session.peer.services = nodeNetworkService | nodeWitnessService
	session.peer.startHeight = block.Height
	a.network.mu.Unlock()
	source, err := readShippedRecipeLines("blocks")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	replied := make(chan error, 1)
	go func() {
		m, err := readMessage(remote)
		if err == nil && (m.command != "getdata" || len(m.payload) != 37 || !bytes.Equal(m.payload[5:], sessionRepairBlockRequest(raw)[5:])) {
			err = fmt.Errorf("unexpected block request %s %x", m.command, m.payload)
		}
		if err == nil {
			err = writeMessage(remote, "block", raw)
		}
		replied <- err
	}()
	res := postWorkbenchTrial(a, workbenchTextRequest{Action: "run", FetchMissing: true, Recipe: source, Source: workbenchTextScope{Mode: "single", Height: &block.Height}})
	if err := <-replied; err != nil {
		t.Fatal(err)
	}
	var result struct {
		Status, Evidence string
		Inputs           []recipePreviewInput `json:"source_receipts"`
		Rows             []recipePreviewRow
	}
	if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || res.Code != 200 || result.Status != "bounded" || len(result.Rows) != 0 ||
		len(result.Inputs) != 1 || result.Inputs[0].Hash != block.Hash || result.Inputs[0].SerializedBytes != len(raw) ||
		result.Inputs[0].Source != "bitcoin-peer" || !strings.Contains(result.Evidence, "64 KiB") || res.Body.Len() > 8192 {
		t.Fatalf("large-body preview: %d %s", res.Code, res.Body)
	}
}
