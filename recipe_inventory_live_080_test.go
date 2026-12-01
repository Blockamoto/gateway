package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func inventoryLiveMainnetBlocks080(t *testing.T) (blockView, blockView) {
	t.Helper()
	first, _ := recipeDependencyReferenceBlock(t)
	firstRaw, _, err := exactVerifiedBlockPayload(first)
	if err != nil {
		t.Fatal(err)
	}
	first, err = parseBlockDetailed(first.Height, first.Hash, firstRaw[:80], firstRaw, "bounded mainnet Live inventory fixture", false)
	if err != nil || !first.Verification.HeaderChainMatch {
		t.Fatal("first bounded selected-header anchor", err)
	}
	const secondHash = "000000000000000000034109aaf59bb95ee2a10e384f73979fa1948cce034b24"
	raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "inventory-live", "792436-"+secondHash+".raw"))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != "c114f0ce20ba78ff2a2e7f1360db14fd9f6adc8a1fefe2a9efa2bc8c0e92965c" {
		t.Fatal("pinned second block", err)
	}
	second, err := parseBlockDetailed(first.Height+1, secondHash, raw[:80], raw, "bounded mainnet Live inventory fixture", false)
	if err != nil || !integrityVerified(second) || second.PreviousBlockHash != first.Hash {
		t.Fatal("authentic contiguous body admission", err)
	}
	return first, second
}

func installInventoryLiveHeader080(t *testing.T, owner *app, block blockView) {
	t.Helper()
	body, _, err := exactVerifiedBlockPayload(block)
	if err != nil {
		t.Fatal(err)
	}
	owner.headerChainMu.Lock()
	f, err := os.OpenFile(owner.headersPath, os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.WriteAt(body[:80], block.Height*80)
		if err == nil {
			err = f.Truncate((block.Height + 1) * 80)
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
	}
	owner.headerChainMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	owner.setStatus(func(s *appStatus) {
		s.HeaderHeight, s.HeaderCount, s.TipHash = block.Height, block.Height+1, block.Hash
		s.Ready, s.Syncing = true, false
	})
}

func inventoryLiveMainnetBranch080(t *testing.T) []blockView {
	t.Helper()
	first, second := inventoryLiveMainnetBlocks080(t)
	blocks := []blockView{first, second}
	for _, pin := range []struct {
		height       int64
		hash, digest string
	}{
		{792437, "000000000000000000013efbdecb1695b77f5b251267beda0b4ddc6523711f60", "f595a7a0463192d440f1867e06ac71fc5c708d436f554fa226922f5a1e4a7c4c"},
		{792438, "0000000000000000000312c1eadfaa318201f7211346a97bd5abebce3e6f1e04", "e34ee0d62bc47d476f8b007aac474a2ad770af37ecaa6b91f81fed569163ee1c"},
	} {
		raw, err := os.ReadFile(filepath.Join("docs", "bitmap-evidence", "inventory-live", fmt.Sprintf("%d-%s.raw", pin.height, pin.hash)))
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != pin.digest {
			t.Fatal("pinned bounded branch bytes", err)
		}
		block, err := parseBlockDetailed(pin.height, pin.hash, raw[:80], raw, "authentic bounded scheduler branch", false)
		if err != nil || !integrityVerified(block) || block.PreviousBlockHash != blocks[len(blocks)-1].Hash {
			t.Fatal("authentic bounded branch admission", err)
		}
		blocks = append(blocks, block)
	}
	return blocks
}

// Both bodies and their predecessor link are authentic. The selected header
// file is deliberately a bounded local fixture, and shortening/restoring it is
// a controlled lifecycle transition, not a claim about a real mainnet fork or
// a complete proof prefix. No source verification flags or receipts are forged.
func TestRecipeInventorySharedLiveMainnetRollbackRestart080(t *testing.T) {
	ctx := context.Background()
	a := runTestApp(t)
	first, second := inventoryLiveMainnetBlocks080(t)
	blocks := map[int64]blockView{first.Height: first, second.Height: second}
	oracles := map[int64]inscriptionBlockResult{}
	for height, block := range blocks {
		oracle, err := extractInscriptionOccurrences(block)
		if err != nil || len(oracle.Occurrences) == 0 || len(oracle.Diagnostics) == 0 {
			t.Fatal("nonempty frozen inventory required", height, err)
		}
		oracles[height] = oracle
	}

	install := func(owner *app, block blockView) {
		t.Helper()
		installInventoryLiveHeader080(t, owner, block)
	}
	install(a, first)
	var sourceMu sync.Mutex
	calls := map[int64]int{}
	source := func(work context.Context, target blockTarget, _ string) (blockView, error) {
		if err := work.Err(); err != nil {
			return blockView{}, err
		}
		block, ok := blocks[target.Height]
		if !ok || target.HashDisplay != block.Hash {
			return blockView{}, fmt.Errorf("unexpected bounded Live source %d/%s", target.Height, target.HashDisplay)
		}
		sourceMu.Lock()
		calls[target.Height]++
		sourceMu.Unlock()
		return block, nil
	}
	a.indexRunSourceBlock = source
	owners := []*app{a}
	t.Cleanup(func() {
		for _, owner := range owners {
			owner.indexMu.Lock()
			cancel := owner.indexCancel
			owner.indexMu.Unlock()
			if cancel != nil {
				cancel()
				deadline := time.Now().Add(10 * time.Second)
				for time.Now().Before(deadline) {
					owner.indexMu.Lock()
					stopped := owner.indexCancel == nil
					owner.indexMu.Unlock()
					if stopped {
						break
					}
					time.Sleep(25 * time.Millisecond)
				}
			}
		}
	})

	d := nativeInventoryBitcoinTestProgram(t).definition
	d.ID, d.Name, d.Origin = "live-complete-inventory", "Live complete inventory", first.Height
	document, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
	if err != nil {
		t.Fatal(err)
	}
	v := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", string(payload)))
	from := first.Height
	req := indexRunRequest{In: &from, Consumers: []indexRunSelection{
		{Index: d.ID, Armed: true, Live: true},
		{Index: "inscriptions", Armed: true, Live: true, indexRunOptions: indexRunOptions{Mode: "lean", ConventionalIDs: boolPointer(false)}},
		{Index: bitmapStandardDistrictID, Armed: true, Live: true},
	}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal("shared Live plan", plan, err)
	}
	started, err := a.startIndexRun(ctx, req, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	wait := func(owner *app, stage string, block blockView) indexRunDocument {
		t.Helper()
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			doc := owner.indexRunSnapshot()
			if doc.Run != nil {
				if doc.Run.State == "failed" || doc.Run.State == "complete_with_errors" || doc.Run.State == "cancelled" {
					t.Fatalf("%s failed: %+v", stage, doc.Run)
				}
				if doc.Run.State == "waiting" && doc.Run.TargetHeight == block.Height {
					store, e := openIndexStore(owner.dataDir, "inscriptions")
					head, e2 := readBitmapDevelopmentHead(ctx, owner.dataDir, bitmapStandardDistrictID)
					out, _, e3 := owner.readRecipeOutput(ctx, d.ID, v.Revision, v.SemanticHash, block.Height, 0, 1, "")
					if e == nil && e2 == nil && e3 == nil && store.checkpoint != nil && head != nil && store.checkpoint.Height == block.Height && store.checkpoint.BlockHash == block.Hash && head.Height == block.Height && head.BlockHash == block.Hash && out["state"] == "covered" {
						return doc
					}
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s did not reach selected boundary: %+v", stage, owner.indexRunSnapshot().Run)
		return indexRunDocument{}
	}
	readUnit := func(owner *app, block blockView) string {
		t.Helper()
		out, _, err := owner.readRecipeOutput(ctx, d.ID, v.Revision, v.SemanticHash, block.Height, 0, 1000, "")
		want := oracles[block.Height]
		if err != nil || out["state"] != "covered" || out["row_count"] != len(want.Occurrences)+len(want.Diagnostics) {
			t.Fatal("nonempty diagnostic output", block.Height, out, err)
		}
		for _, row := range out["rows"].([]recipeStoreRow) {
			var key []string
			var value struct{ Ordinal string }
			if json.Unmarshal([]byte(row.Key), &key) != nil || len(key) != 2 || json.Unmarshal(row.Value, &value) != nil || key[0] != "diagnostics" || key[1] != value.Ordinal {
				t.Fatal("persisted diagnostic ordinal changed across lifecycle", row.Key)
			}
		}
		store, err := openIndexStore(owner.dataDir, "inscriptions")
		if err != nil || store.checkpoint == nil || store.checkpoint.Height != block.Height {
			t.Fatal("native inventory boundary", err)
		}
		batch, err := store.readBatch(store.head.Commitment)
		if err != nil || len(batch.InscriptionCoordinates) != len(want.Occurrences) || len(batch.Diagnostics) != 0 || len(batch.Inscriptions) != 0 {
			t.Fatal("shared native Lean retention changed", err)
		}
		return out["unit"].(string)
	}
	initial := wait(a, "initial nonempty publication", first)
	firstUnit := readUnit(a, first)
	if initial.Run.Counts.SourceReads != 1 || initial.Run.Counts.OrderedSourceVerifications != 1 || initial.Run.Counts.InscriptionExtractions != 0 {
		t.Fatal("initial shared source accounting", initial.Run.Counts)
	}
	install(a, second)
	extended := wait(a, "authentic contiguous extension", second)
	secondUnit := readUnit(a, second)
	if extended.Run.Counts.SourceReads != 2 || extended.Run.Counts.OrderedSourceVerifications != 2 || extended.Run.Counts.InscriptionExtractions != 0 {
		t.Fatal("extension did not share owned bytes", extended.Run.Counts)
	}
	store, _ := openIndexStore(a.dataDir, "inscriptions")
	secondCommit := store.head.Commitment

	install(a, first)
	shortened := wait(a, "controlled shorter selected chain", first)
	if shortened.Run.Counts.SourceReads != 2 || readUnit(a, first) != firstUnit {
		t.Fatal("rollback reread or changed unaffected selected inventory", shortened.Run.Counts)
	}
	stale, _, staleErr := a.readRecipeOutput(ctx, d.ID, v.Revision, v.SemanticHash, second.Height, 1000, 1000, secondUnit)
	if staleErr == nil || stale["state"] == "covered" {
		t.Fatal("old pagination exposed output above the selected tip", stale, staleErr)
	}
	if _, err = a.controlIndexRun(ctx, started.Run.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if paused := waitRecipeSparseLargeRun(t, a); paused.Run.State != "paused" {
		t.Fatal("pause failed", paused.Run)
	}
	changed := d
	changed.Name = "New display name, same executable policy"
	encoded, _ := recipeMarshalDocument(changed)
	registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", registryPayload(string(encoded), v.SemanticHash, v.Revision)))
	restarted := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus(), cacheIndex: newCacheIndex(), coverage: newCoverageState()}
	owners = append(owners, restarted)
	restarted.indexRunSourceBlock = source
	saved := restarted.indexRunSnapshot()
	if saved.Error != "" || saved.Run == nil {
		t.Fatal("restart lost persisted run", saved)
	}
	progress, found := indexRunProgressFor(saved.Run, d.ID)
	if saved.Error != "" || !found || progress.Recipe == nil || progress.Recipe.Revision != v.Revision {
		t.Fatal("restart lost the admitted inventory revision", saved)
	}
	if _, err = restarted.resumeIndexRun(ctx, saved.Run); err != nil {
		t.Fatal(err)
	}
	resumed := wait(restarted, "paused profile reopen", first)
	if resumed.Run.Counts.SourceReads != 2 || readUnit(restarted, first) != firstUnit {
		t.Fatal("resume lost retained inventory", resumed.Run.Counts)
	}
	install(restarted, second)
	restored := wait(restarted, "restored authentic extension", second)
	if readUnit(restarted, second) != secondUnit {
		t.Fatal("restoration changed exact saved sparse unit")
	}
	store, _ = openIndexStore(restarted.dataDir, "inscriptions")
	if store.head.Commitment != secondCommit || restored.Run.Counts.SourceReads != 3 || restored.Run.Counts.OrderedSourceVerifications != 3 || restored.Run.Counts.InscriptionExtractions != 0 {
		t.Fatal("restored native commitment/source accounting", store.head.Commitment, restored.Run.Counts)
	}
	sourceMu.Lock()
	firstCalls, secondCalls := calls[first.Height], calls[second.Height]
	sourceMu.Unlock()
	if firstCalls != 1 || secondCalls != 2 {
		t.Fatal("shared cohort duplicated acquisition", firstCalls, secondCalls)
	}
	if _, err = restarted.controlIndexRun(ctx, saved.Run.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if done := waitRecipeSparseLargeRun(t, restarted); done.Run.State != "cancelled" {
		t.Fatal("final cancellation did not settle", done.Run)
	}
	t.Logf("authentic %d/%d inventories survived controlled Live shortening, pinned-revision pause/reopen and restoration: rows=%d/%d, source reads=%d, host extractions=0", first.Height, second.Height, len(oracles[first.Height].Occurrences)+len(oracles[first.Height].Diagnostics), len(oracles[second.Height].Occurrences)+len(oracles[second.Height].Diagnostics), restored.Run.Counts.SourceReads)
}
