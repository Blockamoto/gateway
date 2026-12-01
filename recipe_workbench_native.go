package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type workbenchTextScope struct {
	Mode   string `json:"mode"`
	Height *int64 `json:"height,omitempty"`
	Start  *int64 `json:"start,omitempty"`
	End    *int64 `json:"end,omitempty"`
}

type workbenchTextRequest struct {
	Action string             `json:"action"`
	Recipe string             `json:"recipe"`
	Source workbenchTextScope `json:"source"`
}

type workbenchTextField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type workbenchSatRow struct {
	Height      int64      `json:"height"`
	TxID        string     `json:"txid"`
	OutputIndex int        `json:"output_index"`
	ValueSats   uint64     `json:"value_sats"`
	State       string     `json:"state"`
	Ranges      []satRange `json:"ranges"`
}

var workbenchSatSchema = []workbenchTextField{
	{"height", "uint"}, {"txid", "hash256"}, {"output_index", "uint"},
	{"value_sats", "uint"}, {"state", "text"}, {"ranges", "list<range>"},
}

var workbenchTextRunGate = make(chan struct{}, 1)

func (a *app) handleRecipeWorkbenchText(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("index recipes are local only"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("index recipes accept no query parameters"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		recipes, err := workbenchBuiltInIndexRecipes()
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, map[string]any{"recipes": recipes})
	case http.MethodPost:
		a.handleRecipeWorkbenchTextRun(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET or POST required"))
	}
}

func (a *app) handleRecipeWorkbenchTextRun(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		jsonError(w, http.StatusUnsupportedMediaType, fmt.Errorf("application/json required"))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 6*recipePreviewDraftBytes+4096))
	if err != nil {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("one bounded JSON request is required"))
		return
	}
	if err = recipeValidateJSON(body); err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	var req workbenchTextRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	if req.Action != "validate" && req.Action != "run" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("choose validate or run"))
		return
	}
	p, err := compileRecipeLines(req.Recipe)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err)
		return
	}
	isSat := p.definition.Source == recipeSatSource && p.definition.Storage == recipeSatStorage
	schema := []workbenchTextField{}
	if isSat {
		schema = workbenchSatSchema
	}
	if req.Action == "validate" {
		writeJSON(w, map[string]any{
			"valid": true, "message": "Valid index recipe · " + p.definition.Name,
			"kind": p.definition.Source, "schema": schema, "semantic_hash": p.semanticHash(),
		})
		return
	}
	if !isSat {
		a.runWorkbenchTextPreview(w, r, p, req.Source)
		return
	}
	var end int64
	switch {
	case req.Source.Mode == "single" && req.Source.Height != nil && *req.Source.Height == 0:
	case req.Source.Mode == "range" && req.Source.Start != nil && req.Source.End != nil &&
		*req.Source.Start == 0 && (*req.Source.End == 0 || *req.Source.End == 1):
		end = *req.Source.End
	default:
		jsonError(w, http.StatusBadRequest, fmt.Errorf("the Sats trial starts at genesis; choose height 0 or the range 0–1"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	select {
	case workbenchTextRunGate <- struct{}{}:
		defer func() { <-workbenchTextRunGate }()
	case <-ctx.Done():
		jsonError(w, http.StatusServiceUnavailable, ctx.Err())
		return
	}
	rows, sources, err := a.runWorkbenchSatTrial(ctx, p, end)
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, map[string]any{
		"count": len(rows), "rows": rows, "schema": schema, "kind": p.definition.Source, "status": "verified_sample",
		"metrics": map[string]int64{"blocks_decoded": end + 1}, "source_receipts": sources,
		"scope":    fmt.Sprintf("Bundled Bitcoin mainnet blocks 0–%d", end),
		"evidence": "The native Sats program ran on verified Bitcoin sample blocks in a temporary store. No index or result was saved. Ranges include their start and exclude their end.",
	})
}

func (a *app) runWorkbenchSatTrial(ctx context.Context, program *recipeProgram, end int64) ([]workbenchSatRow, []recipePreviewInput, error) {
	definition, err := findIndexDefinition("sat-state")
	if err != nil {
		return nil, nil, err
	}
	scratch, err := os.MkdirTemp("", "gateway-sats-trial-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(scratch)
	store := &indexStore{
		profileRoot: scratch, dir: filepath.Join(scratch, "indexes", "sat-state"),
		definition: definition, locatorContext: ctx, recipeSatPrivate: true, satRecipe: program,
		retainSatHistory: len(program.definition.Tables) == 2,
		satPublish:       func(indexHead, *indexCheckpoint) error { return ctx.Err() },
	}
	rows := []workbenchSatRow{}
	sources := []recipePreviewInput{}
	for height := int64(0); height <= end; height++ {
		block, input, err := a.recipePreviewBlock(ctx, recipePreviewInput{
			Kind: "sample", ID: recipePreviewSampleID(height), Height: height,
		}, false)
		if err != nil {
			return nil, nil, err
		}
		if err = store.appendSat077Block(block, 0, "lean", nil); err != nil {
			return nil, nil, err
		}
		batch, err := store.readBatch(store.checkpoint.Commitment)
		if err != nil {
			return nil, nil, err
		}
		if batch.Sats == nil {
			return nil, nil, fmt.Errorf("Sats trial produced no state")
		}
		editor := newSatEditor077(ctx, store, *batch.Sats)
		for txIndex, tx := range block.Transactions {
			for outputIndex, output := range tx.Outputs {
				entry, found, err := editor.output(outputCoordinate(outputIndex, txIndex, height))
				if err != nil {
					return nil, nil, err
				}
				if !found {
					return nil, nil, fmt.Errorf("Sats trial omitted output %d of transaction %d at height %d", outputIndex, txIndex, height)
				}
				rows = append(rows, workbenchSatRow{height, tx.TxID, outputIndex, output.ValueSats, entry.State, entry.Ranges})
			}
		}
		sources = append(sources, input)
	}
	return rows, sources, nil
}
