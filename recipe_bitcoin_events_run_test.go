package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRecipeBitcoinEventsPublicLiveForkPauseRestartAndReuse(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	v := saveTablesRecipeForRun(t, a, coreFixture(t, "bitcoin-input-state"))
	if !v.Runnable || v.Recipe.Source != recipeBitcoinEventsSource || v.Recipe.Storage != recipeTablesStorage {
		t.Fatal("Bitcoin input state fixture lost its public execution contract", v)
	}
	p, err := compileRecipe(v.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	g, err := openRecipeTablesGeneration(a.dataDir, p)
	if err != nil {
		t.Fatal(err)
	}

	// This synthetic selected-header replacement tests local recovery. It is
	// deliberately never supplied as a verified block or consensus-valid fork.
	altHeader := append([]byte(nil), mainnetBlockOne(t)[:80]...)
	altHeader[79] ^= 1
	digest := hash256(altHeader)
	altHash := reverseHex(digest[:])
	requested := make(chan struct{})
	var once sync.Once
	var readsMu sync.Mutex
	reads := map[string]int{}
	a.indexRunSourceBlock = func(ctx context.Context, target blockTarget, _ string) (blockView, error) {
		readsMu.Lock()
		reads[target.HashDisplay]++
		readsMu.Unlock()
		if target.Height == 1 && target.HashDisplay == altHash {
			once.Do(func() { close(requested) })
			<-ctx.Done()
			return blockView{}, ctx.Err()
		}
		block, ok := blocks[target.Height]
		if !ok || block.Hash != target.HashDisplay {
			return blockView{}, fmt.Errorf("unexpected Bitcoin event source target: %+v", target)
		}
		return block, nil
	}

	// Exercise the public selected-header query, including all state keys. The
	// input count distinguishes bitcoin.events from the older source, which
	// excludes these coinbase inputs.
	readCounts := func(owner *app, height int64, hash string, want uint64) map[string]any {
		t.Helper()
		out, code, err := owner.readRecipeOutput(ctx, v.Recipe.ID, v.Revision, v.SemanticHash, height, 0, 10, "")
		if err != nil || out["state"] != "covered" || out["selected_block_hash"] != hash || out["authority"] != "selected_local_header_as_of_read" || out["state_entry_count"] != "2" {
			t.Fatalf("Bitcoin event output at %d: %#v, HTTP %d, %v", height, out, code, err)
		}
		values := map[string]uint64{}
		for _, row := range out["rows"].([]recipeStoreRow) {
			var value recipeOrderedValue
			if err := json.Unmarshal(row.Value, &value); err != nil || value.Kind != "uint" {
				t.Fatal("invalid input-state value", row, err)
			}
			values[row.Key] = value.Uint
		}
		for key, expected := range map[string]uint64{`["counts","inputs"]`: want, `["counts","witness_items"]`: 0} {
			if value, ok := values[key]; !ok || value != expected {
				t.Fatalf("Bitcoin event output %s: got %v, want %d", key, values, expected)
			}
		}
		if _, present := values[`["counts","witness_bytes"]`]; present {
			t.Fatal("pre-SegWit blocks created a witness-byte counter", values)
		}
		return out
	}
	waitAt := func(owner *app, height int64, hash string) indexRunDocument {
		t.Helper()
		defer func() {
			if t.Failed() {
				diagnostic, _ := json.Marshal(owner.indexRunSnapshot())
				state, initialized, err := g.prefixSnapshot(ctx)
				t.Logf("Bitcoin event run: %s; prefix: %+v, initialized=%v, error=%v", diagnostic, state, initialized, err)
			}
		}()
		return waitRunCondition(t, owner, func(d indexRunDocument) bool {
			state, initialized, err := g.prefixSnapshot(ctx)
			return err == nil && initialized && state.Commitment != "" && state.Height == height && state.BlockHash == hash && d.Run != nil && d.Run.State == "waiting"
		})
	}
	stopOnExit := func(owner *app) {
		t.Cleanup(func() {
			saved := owner.indexRunSnapshot()
			if saved.Run != nil {
				_, _ = owner.controlIndexRun(ctx, saved.Run.ID, "cancel")
			}
		})
	}
	stopOnExit(a)
	zero := int64(0)
	req := indexRunRequest{In: &zero, Consumers: []indexRunSelection{{Index: v.Recipe.ID, Armed: true, Live: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	started, err := a.startIndexRun(ctx, req, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	waitAt(a, 0, blocks[0].Hash)
	readCounts(a, 0, blocks[0].Hash, 1)

	a.headerChainMu.Lock()
	_, hash := installBlockOneHeader063(t, a)
	a.headerChainMu.Unlock()
	waitAt(a, 1, hash)
	original := readCounts(a, 1, hash, 2)

	selectHeader := func(owner *app, header []byte, selected string) {
		t.Helper()
		owner.headerChainMu.Lock()
		file, err := os.OpenFile(owner.headersPath, os.O_WRONLY, 0)
		if err == nil {
			_, err = file.WriteAt(header, 80)
			closeErr := file.Close()
			if err == nil {
				err = closeErr
			}
		}
		owner.headerChainMu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		owner.setStatus(func(s *appStatus) { s.HeaderCount = 2; s.HeaderHeight = 1; s.TipHash = selected })
	}
	selectHeader(a, altHeader, altHash)
	select {
	case <-requested:
	case <-time.After(15 * time.Second):
		t.Fatal("Bitcoin event Live run did not request the selected replacement", a.indexRunSnapshot())
	}
	state, initialized, err := g.prefixSnapshot(ctx)
	if err != nil || !initialized || state.Height != 0 || state.BlockHash != blocks[0].Hash {
		t.Fatal("disconnected Bitcoin event state was not undone before source acquisition", state, err)
	}
	if out, _, err := a.readRecipeOutput(ctx, v.Recipe.ID, v.Revision, v.SemanticHash, 1, 0, 10, ""); err == nil && out["state"] == "covered" {
		t.Fatal("disconnected Bitcoin event state remained publicly covered", out)
	}
	readCounts(a, 0, blocks[0].Hash, 1)
	if _, err = a.controlIndexRun(ctx, started.Run.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if paused := waitRun(t, a); paused.Run.State != "paused" {
		t.Fatal(paused.Run)
	}

	// A later display-only save must not substitute the admitted revision when
	// the paused run is loaded by a fresh app instance.
	changed := v.Recipe
	changed.Name = "Bitcoin input state after display edit"
	raw, err := recipeMarshalDocument(changed)
	if err != nil {
		t.Fatal(err)
	}
	latest := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", registryPayload(string(raw), v.SemanticHash, v.Revision)))
	if latest.Revision == v.Revision || latest.SemanticHash != v.SemanticHash {
		t.Fatal("display edit did not preserve semantics with a new revision", latest)
	}
	restarted := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus(), cacheIndex: newCacheIndex(), coverage: newCoverageState()}
	restarted.indexRunSourceBlock = a.indexRunSourceBlock
	stopOnExit(restarted)
	saved := restarted.indexRunSnapshot()
	if saved.Error != "" || saved.Run == nil || saved.Run.State != "paused" || len(saved.Run.Consumers) != 1 || saved.Run.Consumers[0].Recipe == nil || saved.Run.Consumers[0].Recipe.Revision != v.Revision {
		t.Fatal("restart lost the admitted Bitcoin event revision", saved)
	}
	selectHeader(restarted, mainnetBlockOne(t)[:80], hash)
	if _, err = restarted.resumeIndexRun(ctx, saved.Run); err != nil {
		t.Fatal(err)
	}
	resumed := waitAt(restarted, 1, hash)
	if resumed.Run.Consumers[0].RecipeRevision != v.Revision {
		t.Fatal("resume replaced the admitted revision", resumed.Run.Consumers[0])
	}
	republished := readCounts(restarted, 1, hash, 2)
	if republished["checkpoint"] != original["checkpoint"] || republished["unit"] != original["unit"] {
		t.Fatal("rollback/republication changed the deterministic historical checkpoint", original, republished)
	}
	if _, err = restarted.controlIndexRun(ctx, saved.Run.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if paused := waitRun(t, restarted); paused.Run.State != "paused" {
		t.Fatal(paused.Run)
	}
	readsMu.Lock()
	actualReads := map[string]int{}
	for key, count := range reads {
		actualReads[key] = count
	}
	readsMu.Unlock()
	if len(actualReads) != 3 || actualReads[blocks[0].Hash] != 1 || actualReads[hash] != 2 || actualReads[altHash] != 1 {
		t.Fatal("restart reread a retained prefix or failed to reacquire the recovered block", actualReads)
	}
	if _, err = restarted.controlIndexRun(ctx, saved.Run.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if stopped := waitRun(t, restarted); stopped.Run.State != "cancelled" {
		t.Fatal(stopped.Run)
	}

	// A fresh finite reviewed run reuses that public generation under the latest
	// display revision without fetching any block or creating a native index.
	one := int64(1)
	req = indexRunRequest{In: &zero, Out: &one, Consumers: []indexRunSelection{{Index: v.Recipe.ID, Armed: true}}}
	plan, err = restarted.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = restarted.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	complete := waitRun(t, restarted)
	if complete.Run.State != "complete" || complete.Run.Counts.SourceReads != 0 || complete.Run.Consumers[0].RecipeRevision != latest.Revision {
		t.Fatal("Bitcoin event generation was not reused by the finite reviewed run", complete.Run)
	}
	readCounts(restarted, 1, hash, 2)
	for _, native := range []string{"utxo-state", "sat-state"} {
		if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", native, "head.json")); !os.IsNotExist(err) {
			t.Fatal("Bitcoin event recipe created native index state", native, err)
		}
	}
}
