package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Genuine early bodies occupy controlled protocol-height slots. The two
// disjoint branches preserve their own predecessor links; no alternate mined
// block, private parser receipt, or public verification flag is fabricated.
func ownedFairnessProtocolSlot080(t *testing.T, a *app, height, sourceHeight int64) blockView {
	t.Helper()
	if sourceHeight <= 4 {
		return parcelOwnedProtocolSlot080(t, a, height, sourceHeight)
	}
	rawManifest, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "scheduler-fairness", "source-manifest.json"))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(rawManifest)) != "aa7e63e68b772f62acdfa07dcc85f939c95e123f7768695e2b12dcdae2030d49" {
		t.Fatal("owned fairness fixture manifest changed", err)
	}
	var manifest struct {
		Blocks []struct {
			Height             int64
			Hash, SHA256, File string
		}
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, pin := range manifest.Blocks {
		if pin.Height != sourceHeight {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "scheduler-fairness", pin.File))
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != pin.SHA256 {
			t.Fatal("owned fairness body changed", err)
		}
		block, err := parseBlockDetailed(height, pin.Hash, raw[:80], raw, "genuine early body in controlled fairness slot", false)
		if err != nil || !integrityVerified(block) || !block.Verification.HeaderChainMatch {
			t.Fatal("owned fairness source admission", err)
		}
		installInventoryLiveHeader080(t, a, block)
		return block
	}
	t.Fatal("missing owned fairness source height", sourceHeight)
	return blockView{}
}
