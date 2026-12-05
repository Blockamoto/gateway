package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"

	"./internal/updateapply"
)

// The tree contains only immutable pages. An unsuccessful or superseded run
// cannot replace the visible state: its new root is reachable only through the
// checked Workbench row pack and that pack's existing publication guard.
var bKeyedLocks [256]sync.Mutex

const bEmptyTree = "empty"

func (s *bTrackStore) keyedTree(ctx context.Context, root string) (*ordinalTree, error) {
	if root == bEmptyTree {
		root = ""
	}
	t := newOrdinalTree(filepath.Join(s.dir, "state-v1"), root).withContext(ctx)
	t.writeLocks = &bKeyedLocks
	t.checkPath = updateapply.CheckPath
	if _, err := t.read(root); err != nil {
		return nil, err
	}
	return t, nil
}

func readTrackKeys(t *ordinalTree, keys []string) (map[string]json.RawMessage, error) {
	if t == nil || len(keys) > 1024 {
		return nil, fmt.Errorf("unavailable or oversized Workbench state lookup")
	}
	result := make(map[string]json.RawMessage, len(keys))
	for _, key := range keys {
		var raw json.RawMessage
		if _, err := t.get(recipeStoreHash([]byte(key)), &raw); err != nil {
			return nil, err
		}
		result[key] = raw
	}
	return result, nil
}

func applyTrackKeys(t *ordinalTree, changes map[string]json.RawMessage) (string, error) {
	for key, value := range changes {
		k := recipeStoreHash([]byte(key))
		if string(value) == "null" {
			t.remove(k)
		} else if err := t.put(k, value); err != nil {
			return "", err
		}
	}
	root, err := t.flush()
	if root == "" && err == nil {
		root = bEmptyTree
	}
	return root, err
}
