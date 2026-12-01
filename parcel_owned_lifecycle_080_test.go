package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// These are local scheduler slots, not claims about authentic mainnet heights.
// Genuine early Bitcoin wire bytes retain their real PoW/Merkle identities
// and predecessor link. Production ownership is established by the normal
// serializer/parser; no fixture fabricates private raw receipts or flags.
func parcelOwnedProtocolSlot080(t *testing.T, a *app, height int64, sourceHeight int64) blockView {
	t.Helper()
	fixture, have := recipeCoordinatorSource(t)[sourceHeight]
	if !have {
		pins := map[int64][2]string{
			2: {"000000006a625f06636b8bb6ac7b960a8d03705d1ace08b1a19da3fdcc99ddbd", "f2119730e921db47fcf6c9f5a96b375046025e2c00ef62f0241a4332ca7dfe8a"},
			3: {"0000000082b5015589a3fdf2d4baff403e6f0be035a5d9742c1cae6295464449", "07fab2dc58ef0f46c0da8770cf97b8953cfeb90daa884290a297cbd1d4d58deb"},
			4: {"000000004ebadb55ee9096c9a2f8880e09da59c0d68b1c228da88e48844a1485", "a9c348a827aea01b3857c87ba70b09bb2a4fc8a6c092afdf48f99db7ba878397"},
		}
		pin, ok := pins[sourceHeight]
		if !ok {
			t.Fatal("owned scheduler fixture supports Bitcoin blocks zero through four")
		}
		raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "scheduler-blocks", fmt.Sprintf("%d-%s.raw", sourceHeight, pin[0])))
		if err != nil || len(raw) != 215 || fmt.Sprintf("%x", sha256.Sum256(raw)) != pin[1] {
			t.Fatal("owned scheduler fixture bytes changed", err)
		}
		fixture, err = parseBlockDetailed(sourceHeight, pin[0], raw[:80], raw, "pinned early Bitcoin block", false)
		if err != nil || !integrityVerified(fixture) {
			t.Fatal("owned scheduler fixture parse", err)
		}
	}
	raw, err := serializeIndexedBlock(fixture.verifiedRaw[:80], fixture.Transactions)
	if err != nil || !bytes.Equal(raw, fixture.verifiedRaw) {
		t.Fatal("owned scheduler serialization differs", err)
	}
	block, err := parseBlockDetailed(height, fixture.Hash, raw[:80], raw, "controlled scheduler slot from genuine Bitcoin bytes", false)
	if err != nil || !integrityVerified(block) || block.inscriptionExtraction != nil {
		t.Fatal("owned scheduler parser admission", err)
	}
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], height*80)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	a.setStatus(func(status *appStatus) {
		status.HeaderHeight, status.HeaderCount, status.TipHash = height, height+1, block.Hash
		status.Ready, status.Syncing = true, false
	})
	return block
}
