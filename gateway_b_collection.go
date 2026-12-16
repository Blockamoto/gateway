package main

import (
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
