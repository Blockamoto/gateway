package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Genuine genesis/block-one bodies establish native output through public
// planning/start. Only the selected-header shortening/restoration is controlled;
// this is not a claim about an actual historical mainnet fork.
func TestRunNativeLocatorAndTXIOShorterSelectedTip080(t *testing.T) {
	ctx := context.Background()
	genesisRaw := testGenesisBlockPayload(t)
	genesis, err := parseBlockDetailed(0, genesisHashDisplay, genesisRaw[:80], genesisRaw, "authentic genesis recovery fixture", false)
	if err != nil || !integrityVerified(genesis) || !genesis.Verification.HeaderChainMatch {
		t.Fatal("authentic genesis admission", err)
	}
	oneRaw := mainnetBlockOne(t)
	oneDigest := hash256(oneRaw[:80])
	one, err := parseBlockDetailed(1, reverseHex(oneDigest[:]), oneRaw[:80], oneRaw, "authentic block-one recovery fixture", false)
	if err != nil || !integrityVerified(one) || !one.Verification.HeaderChainMatch || one.PreviousBlockHash != genesis.Hash {
		t.Fatal("authentic block-one admission", err)
	}
	for _, id := range []string{"tx-locator", "txo-spender"} {
		t.Run(id, func(t *testing.T) {
			a := runTestApp(t)
			zero, tip := int64(0), int64(1)
			selection := indexRunSelection{Index: id, Armed: true, Live: true, indexRunOptions: indexRunOptions{Mode: "lean"}}
			req := indexRunRequest{In: &zero, Out: &tip, Consumers: []indexRunSelection{selection}}
			plan, err := a.planIndexRun(ctx, req)
			if err != nil || !plan.Ready {
				t.Fatal("native two-block plan", plan, err)
			}
			if _, err := a.startIndexRun(ctx, req, plan.PlanID); err != nil {
				t.Fatal(err)
			}
			done := waitRun(t, a)
			if done.Run.State != "complete" || done.Run.Counts.SourceReads != 2 {
				t.Fatal("native two-block production", done.Run)
			}
			s, err := openIndexStore(a.dataDir, id)
			if err != nil || s.checkpoint == nil || s.checkpoint.Height != 1 || s.checkpoint.BlockHash != one.Hash {
				t.Fatal("native selected checkpoint", err)
			}
			original, ancestor := s.checkpoint.Commitment, s.checkpoint.PreviousCommitment
			progress, ok := indexRunProgressFor(done.Run, id)
			if !ok || !validHash(ancestor) {
				t.Fatal("missing actual native progress or ancestor")
			}
			c := &indexRunConsumer{store: s, selection: selection, progress: progress}
			defer c.abortLocatorBatch()
			installInventoryLiveHeader080(t, a, genesis)
			if err := a.reconcileRunConsumer(ctx, c, a.currentChainAuthority()); err != nil {
				t.Fatal("authenticated shorter selected tip did not reconcile native output", err)
			}
			if s.checkpoint == nil || s.checkpoint.Height != 0 || s.checkpoint.BlockHash != genesis.Hash || s.checkpoint.Commitment != ancestor {
				t.Fatal("native output did not restore its exact selected ancestor", s.checkpoint)
			}
			reopened, err := openIndexStore(a.dataDir, id)
			if err != nil || reopened.checkpoint == nil || reopened.checkpoint.Commitment != ancestor {
				t.Fatal("shorter selected native head was not durable", err)
			}
			if _, err := os.Stat(filepath.Join(s.dir, "commits", original+".json")); err != nil {
				t.Fatal("native recovery discarded immutable evidence", err)
			}
			installInventoryLiveHeader080(t, a, one)
			if err := a.reconcileRunConsumer(ctx, c, a.currentChainAuthority()); err != nil {
				t.Fatal("restored selected authority", err)
			}
			if err := a.applyRunConsumer(ctx, c, &indexRunPrepared{block: one}, a.currentChainAuthority(), "ephemeral"); err != nil {
				t.Fatal("native restore apply", err)
			}
			if id == "tx-locator" {
				if err := s.FlushLocatorBatch(ctx); err != nil {
					t.Fatal("native restore flush", err)
				}
			}
			if s.checkpoint == nil || s.checkpoint.Commitment != original {
				t.Fatal("native restoration changed the exact prior commitment", s.checkpoint)
			}
		})
	}
}
