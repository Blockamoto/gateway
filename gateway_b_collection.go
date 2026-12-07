package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// A source is a pinned dependency. Its full directive participates in the
// recipe revision and checkpoints. Never substitute the producer's head.
type bCollectionSource struct {
	ID, Revision, Bottle, Ingredient string
}

func bCollectionSourceOf(recipe string) *bCollectionSource {
	for _, line := range strings.Split(recipe, "\n") {
		w := strings.Fields(line)
		if len(w) == 0 || w[0] == "blocks" || w[0] == "state" {
			continue
		}
		if (len(w) == 6 || len(w) == 7) && w[0] == "source" {
			return &bCollectionSource{w[1], w[2], w[3], "saved_" + w[5] + "_" + w[4]}
		}
		break
	}
	return nil
}

// Reject direct and transitive self-references, including via older revisions.
// Values still come exclusively from materialised rows, never recursive runs.
func (a *app) bCollectionProducer(consumer string, src *bCollectionSource) (bTrackEntry, error) {
	var first bTrackEntry
	seen := map[string]bool{consumer: true}
	for src != nil {
		if seen[src.ID] {
			return first, fmt.Errorf("collection dependency cycle at %s", src.ID)
		}
		if !validBTrackID(src.ID) || !recipeStoreHashValid(src.Revision) {
			return first, fmt.Errorf("invalid collection identity")
		}
		seen[src.ID] = true
		entry, err := readBTrackFile(a.dataDir, src.ID, src.Revision)
		if err != nil || entry.Kind != "alchemy" {
			return first, fmt.Errorf("saved collection %s is unavailable at that revision", src.ID)
		}
		if first.ID == "" {
			first = entry
		}
		src = bCollectionSourceOf(entry.Recipe)
	}
	return first, nil
}

type bCollectionRequest struct {
	bSavedFieldInput
	Recipe         string            `json:"recipe"`
	Producer       string            `json:"producer"`
	SourceID       string            `json:"source_id"`
	SourceRevision string            `json:"source_revision"`
	Previous       map[string]uint64 `json:"previous"`
	Preview        bool              `json:"preview"`
	PreviewKeys    json.RawMessage   `json:"preview_keys,omitempty"`
}
type bCollectionReply struct {
	bTrackResult
	PreviewKeys json.RawMessage            `json:"preview_keys"`
	Changes     map[string]json.RawMessage `json:"key_changes"`
}

// Older pinned consumers predate the occurrence column. Only an entirely
// null column can be removed without changing the identity of a saved value.
func (r *bTrackResult) fitCollectionSchema(schema map[string]string) error {
	if _, exists := schema["occurrence_index"]; !exists && r.Schema["occurrence_index"] == "uint?" {
		for _, row := range r.Rows {
			if string(row.Fields["occurrence_index"]) != "null" {
				return fmt.Errorf("saved occurrence requires a new recipe revision")
			}
		}
		delete(r.Schema, "occurrence_index")
		for _, row := range r.Rows {
			delete(row.Fields, "occurrence_index")
		}
	}
	if !maps.Equal(r.Schema, schema) {
		return fmt.Errorf("collection result differs from admitted schema")
	}
	return nil
}

func (a *app) evaluateCollection(ctx context.Context, e bTrackEntry, src *bCollectionSource, height int64, hash string, prior bTrackPrior) (json.RawMessage, error) {
	producer, err := readBTrackFile(a.dataDir, src.ID, src.Revision)
	if err != nil {
		return nil, fmt.Errorf("pinned source unavailable: %w", err)
	}
	input, err := a.bCollectionRows(ctx, src.ID, src.Revision, src.Ingredient, src.Bottle, height, hash)
	if err != nil {
		return nil, fmt.Errorf("insufficient history for %s at height %d: %w", src.Bottle, height, err)
	}
	request := bCollectionRequest{bSavedFieldInput: input, Recipe: e.Recipe, Producer: producer.Recipe, SourceID: src.ID, SourceRevision: src.Revision, Previous: prior.Values}
	var tree *ordinalTree
	if e.State != nil {
		if height < e.State.Origin {
			return nil, fmt.Errorf("block precedes declared state origin")
		}
		if height > e.State.Origin {
			prev, err := a.bTrackHeader(height - 1)
			if err != nil || prev != prior.Hash || !recipeStoreHashValid(prior.Unit) || prior.Values == nil || (e.State.Keyed && prior.Root == "") {
				return nil, fmt.Errorf("insufficient history: missing selected predecessor checkpoint at height %d", height-1)
			}
		}
		if e.State.Keyed {
			store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
			if err != nil {
				return nil, err
			}
			tree, err = store.keyedTree(ctx, prior.Root)
			if err != nil {
				return nil, err
			}
		}
	}
	var reply bCollectionReply
	reply.Height = -1
	if err = a.bTrackCallWithTree(ctx, "collection", request, &reply, tree); err != nil {
		return nil, err
	}
	r := reply.bTrackResult
	if err := r.fitCollectionSchema(e.Schema); err != nil {
		return nil, err
	}
	if r.Height != height || r.Hash != hash || r.Kind != e.Kind || r.Rows == nil {
		return nil, fmt.Errorf("collection result differs from admitted schema or block")
	}
	if tree != nil && r.Checkpoint != nil {
		r.Checkpoint.Root, err = applyTrackKeys(tree, reply.Changes)
		if err != nil {
			return nil, err
		}
	} else if len(reply.Changes) != 0 {
		return nil, fmt.Errorf("unexpected collection key changes")
	}
	if err = e.checkState(r.Checkpoint); err != nil {
		return nil, err
	}
	if r.Checkpoint != nil {
		r.Checkpoint.ParentHash, r.Checkpoint.ParentUnit = prior.Hash, prior.Unit
	}
	r.Index, r.Revision = e.ID, e.Revision
	return json.Marshal(r)
}
