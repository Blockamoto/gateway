package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunInscriptionLocatorRecovery080(t *testing.T) {
	first, second := inventoryLiveMainnetBlocks080(t)
	for _, mode := range []string{"fresh", "matching", "missing", "orphan", "lagging", "source_mismatch", "shorter_restore"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			a := runTestApp(t)
			installInventoryLiveHeader080(t, a, first)
			installInventoryLiveHeader080(t, a, second)
			a.indexRunSourceBlock = func(context.Context, blockTarget, string) (blockView, error) {
				t.Fatal("recovery silently acquired a historical source block")
				return blockView{}, nil
			}
			s, err := openIndexStore(a.dataDir, "inscriptions")
			if err != nil {
				t.Fatal(err)
			}
			s.head.Mode = "lean"
			related, err := openIndexStore(a.dataDir, inscriptionLocatorIndex)
			if err != nil {
				t.Fatal(err)
			}
			appendInventory := func(block blockView, withIDs bool) {
				t.Helper()
				if err := s.appendBlock(block, first.Height, "ephemeral"); err != nil {
					t.Fatal(err)
				}
				if withIDs {
					source, err := s.readBatch(s.checkpoint.Commitment)
					if err != nil {
						t.Fatal(err)
					}
					if err := related.appendInscriptionLocators(source, &block, first.Height, "ephemeral"); err != nil {
						t.Fatal(err)
					}
				}
			}
			if mode != "fresh" {
				appendInventory(first, mode != "missing" && mode != "source_mismatch")
			}
			if mode == "lagging" || mode == "shorter_restore" {
				appendInventory(second, mode == "shorter_restore")
			}
			if mode == "source_mismatch" {
				// A valid Full source has the same selected block and a distinct
				// immutable commitment from this profile's Lean source.
				full, err := openIndexStore(t.TempDir(), "inscriptions")
				if err != nil {
					t.Fatal(err)
				}
				full.head.Mode = "full"
				if err := full.appendBlock(first, first.Height, "ephemeral"); err != nil {
					t.Fatal(err)
				}
				source, err := full.readBatch(full.checkpoint.Commitment)
				if err != nil {
					t.Fatal(err)
				}
				if err := related.appendInscriptionLocators(source, &first, first.Height, "ephemeral"); err != nil {
					t.Fatal(err)
				}
			}
			oldRelated := related.head.Commitment
			if mode == "orphan" {
				// Simulate an interrupted publication: retained commit files
				// alone are never an active head to adopt on resume.
				if err := os.Remove(filepath.Join(related.dir, "head.json")); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "shorter_restore" {
				installInventoryLiveHeader080(t, a, first)
			}
			selection := indexRunSelection{Index: "inscriptions", Armed: true, Live: true, indexRunOptions: indexRunOptions{Mode: "lean", ConventionalIDs: boolPointer(true)}}
			c := &indexRunConsumer{store: s, selection: selection, progress: indexRunProgress{Index: "inscriptions", From: first.Height, Height: first.Height - 1}}
			nativeBefore, _ := os.ReadFile(filepath.Join(s.dir, "head.json"))
			err = a.reconcileRunConsumer(ctx, c, a.currentChainAuthority())
			if mode == "missing" || mode == "orphan" || mode == "lagging" || mode == "source_mismatch" {
				if !errors.Is(err, errInscriptionLocatorRepairRequired080) || !runTerminal(err) || !strings.Contains(err.Error(), "disable Conventional IDs to continue") {
					t.Fatal("missing explicit optional-output repair diagnostic", err)
				}
				after, readErr := os.ReadFile(filepath.Join(s.dir, "head.json"))
				if readErr != nil || !bytes.Equal(nativeBefore, after) {
					t.Fatal("optional-output gap advanced native inventory", readErr)
				}
				if mode == "orphan" {
					if _, err := os.Stat(filepath.Join(related.dir, "commits", oldRelated+".json")); err != nil {
						t.Fatal("orphan evidence was removed", err)
					}
					if _, err := os.Stat(filepath.Join(related.dir, "head.json")); !os.IsNotExist(err) {
						t.Fatal("orphan was silently adopted", err)
					}
				}
				c.selection.ConventionalIDs = boolPointer(false)
				if err := a.reconcileRunConsumer(ctx, c, a.currentChainAuthority()); err != nil {
					t.Fatal("disabling optional IDs did not permit existing native coverage", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "fresh" {
				if s.checkpoint != nil || related.checkpoint != nil {
					t.Fatal("fresh recovery invented coverage")
				}
				return
			}
			selected, err := openIndexStore(a.dataDir, inscriptionLocatorIndex)
			if err != nil || selected.checkpoint == nil || selected.checkpoint.Height != first.Height {
				t.Fatal("selected related locator boundary", err)
			}
			if mode == "matching" {
				if selected.head.Commitment != oldRelated {
					t.Fatal("matching optional output was not reused")
				}
				return
			}
			if _, err := os.Stat(filepath.Join(related.dir, "commits", oldRelated+".json")); err != nil {
				t.Fatal("shortening discarded immutable related evidence", err)
			}
			installInventoryLiveHeader080(t, a, second)
			if err := a.reconcileRunConsumer(ctx, c, a.currentChainAuthority()); err != nil {
				t.Fatal(err)
			}
			if err := a.applyRunConsumer(ctx, c, &indexRunPrepared{block: second}, a.currentChainAuthority(), "ephemeral"); err != nil {
				t.Fatal("restoration failed native or related append", err)
			}
			selected, err = openIndexStore(a.dataDir, inscriptionLocatorIndex)
			if err != nil || selected.head.Commitment != oldRelated {
				t.Fatal("restoration changed exact related commitment", err)
			}
		})
	}
}
