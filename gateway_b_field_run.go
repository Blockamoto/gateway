package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime"
	"net/http"
)

const bSavedFieldReplyLimit = 32_000_000

// This route never requests a block body. The only permissible source is
// the caller's pinned collection. Publish nothing until every block succeeds.
func (a *app) handleBSavedFieldRun(w http.ResponseWriter, r *http.Request) {
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ != "application/json" {
		bRecipeError(w, 415, fmt.Errorf("use JSON"))
		return
	}
	var q struct {
		ID, Revision, Ingredient, Recipe string
		From, To                         *int64
	}
	if !boundedIndexRequestBody(w, r, &q, 128<<10) {
		return
	}
	if q.From == nil || q.To == nil || *q.From < 0 || *q.To < *q.From || *q.To > 2147483647 || *q.To-*q.From >= 32 {
		bRecipeError(w, 400, fmt.Errorf("choose 1 to 32 consecutive blocks for a saved field test"))
		return
	}
	if !validBTrackID(q.ID) || !recipeStoreHashValid(q.Revision) || q.Ingredient == "" || len(q.Recipe) == 0 || len(q.Recipe) > 64<<10 {
		bRecipeError(w, 400, fmt.Errorf("choose a saved field, its revision and a recipe"))
		return
	}
	ctx := r.Context()
	src := bCollectionSourceOf(q.Recipe)
	var producer bTrackEntry
	planRequest := map[string]string{"recipe": q.Recipe}
	if src != nil {
		if src.ID != q.ID || src.Revision != q.Revision || src.Ingredient != q.Ingredient {
			bRecipeError(w, 400, fmt.Errorf("saved input differs from the recipe source"))
			return
		}
		var err error
		producer, err = a.bCollectionProducer("", src)
		if err != nil {
			bRecipeError(w, 409, err)
			return
		}
		planRequest["producer"] = producer.Recipe
	}
	var plan struct {
		State      *bTrackStateSpec
		Kind       string
		Schema     map[string]string
		Ingredient string `json:"saved_ingredient"`
	}
	if err := a.bTrackCall(ctx, "plan", planRequest, &plan); err != nil {
		bRecipeError(w, 400, err)
		return
	}
	if plan.Kind != "alchemy" || plan.Ingredient != q.Ingredient {
		bRecipeError(w, 400, fmt.Errorf("this recipe cannot run from the selected saved ingredient"))
		return
	}
	if plan.State != nil && *q.From != plan.State.Origin {
		bRecipeError(w, 409, fmt.Errorf("insufficient history: start the test at the declared state origin %d", plan.State.Origin))
		return
	}
	var previous map[string]uint64
	var keys json.RawMessage
	var buf bytes.Buffer
	buf.WriteString(`{"rows":[`)
	count := 0
	var chain []string
	for h := *q.From; h <= *q.To; h++ {
		hash, err := a.bTrackHeader(h)
		if err != nil {
			bRecipeError(w, 409, fmt.Errorf("selected header unavailable at height %d", h))
			return
		}
		bottle := ""
		if src != nil {
			bottle = src.Bottle
		}
		input, err := a.bCollectionRows(ctx, q.ID, q.Revision, q.Ingredient, bottle, h, hash)
		if err != nil {
			bRecipeError(w, 409, fmt.Errorf("saved field unavailable at height %d: %w", h, err))
			return
		}
		chain = append(chain, hash)
		request := bCollectionRequest{bSavedFieldInput: input, Recipe: q.Recipe, Producer: producer.Recipe, SourceID: q.ID, SourceRevision: q.Revision, Preview: true, Previous: previous, PreviewKeys: keys}
		var result bCollectionReply
		result.Height = -1
		if err = a.bTrackCall(ctx, "saved", request, &result); err != nil {
			bRecipeError(w, 400, fmt.Errorf("saved field test at height %d: %w", h, err))
			return
		}
		if plan.State != nil {
			if result.Checkpoint == nil || result.Checkpoint.Values == nil {
				bRecipeError(w, 500, fmt.Errorf("missing saved input checkpoint"))
				return
			}
			previous, keys = result.Checkpoint.Values, result.PreviewKeys
		}
		if result.Height != h || result.Hash != hash || result.Kind != plan.Kind || !maps.Equal(result.Schema, plan.Schema) || result.Rows == nil {
			bRecipeError(w, 500, fmt.Errorf("invalid saved field test result at height %d", h))
			return
		}
		for _, row := range result.Rows {
			if err = ctx.Err(); err != nil {
				return
			}
			raw, err := json.Marshal(row.Fields)
			if err != nil || row.Fields == nil {
				bRecipeError(w, 500, fmt.Errorf("invalid saved field test row at height %d", h))
				return
			}
			// Include space for the separating comma and the final metadata.
			if buf.Len()+len(raw)+80 > bSavedFieldReplyLimit {
				bRecipeError(w, 413, fmt.Errorf("saved field results exceed the test size limit. Choose fewer blocks"))
				return
			}
			if count > 0 {
				buf.WriteByte(',')
			}
			buf.Write(raw)
			count++
		}
	}
	// The final selected header commits to its ancestors. Recheck the
	// entire requested window under one lock in case the selection changed.
	if !a.bSavedFieldChainMatches(*q.From, chain) {
		bRecipeError(w, 409, fmt.Errorf("selected chain changed during the saved field test"))
		return
	}
	fmt.Fprintf(&buf, `],"count":%d,"offset":0,"page_size":25}`, count)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(buf.Bytes())
}

func (a *app) bSavedFieldChainMatches(from int64, hashes []string) bool {
	if err := a.lockSelectedHeaders051(); err != nil {
		return false
	}
	defer a.headerChainMu.RUnlock()
	view, err := a.openBlockHashesLocked()
	if err != nil {
		return false
	}
	defer view.close()
	for i, hash := range hashes {
		selected, err := view.at(from + int64(i))
		if err != nil || selected.HashDisplay != hash {
			return false
		}
	}
	return true
}
