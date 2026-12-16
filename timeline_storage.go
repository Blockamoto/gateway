package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"./internal/updateapply"
)

const timelineNamespace = "timeline"
const legacyTableNamespace = "recipe-workbench"

// Keep one coherent generation for fields, live checkpoints and associated
// secondary indexes. Never merge stores or fall back on a damaged native path.
func tableNamespace(root string) (string, error) {
	for _, name := range []string{timelineNamespace, legacyTableNamespace} {
		path := filepath.Join(root, name, tableFieldDirectory)
		if err := updateapply.CheckPath(path); err != nil {
			return "", err
		}
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("invalid Table index directory")
		}
		return name, nil
	}
	return timelineNamespace, nil
}
