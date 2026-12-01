package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type bitmapReconcileProgressProbe080 struct {
	runAdmissionReconcileProbe
	checkpoint *indexCheckpoint
	reads      int
}

func (p *bitmapReconcileProgressProbe080) Checkpoint() *indexCheckpoint {
	p.reads++
	return p.checkpoint
}

func TestBitmapReconcileProgressBeforeParcelLane080(t *testing.T) {
	for _, retained := range []bool{false, true} {
		t.Run(map[bool]string{false: "no_checkpoint", true: "retained_ancestor"}[retained], func(t *testing.T) {
			a := runTestApp(t)
			probe := &bitmapReconcileProgressProbe080{}
			if retained {
				probe.checkpoint = &indexCheckpoint{Height: 10, BlockHash: testID(901831), Commitment: testID(901832)}
			}
			oldHeight := int64(11)
			selection := indexRunSelection{Index: bitmapReplayParcelID, Armed: true, Live: true}
			c := &indexRunConsumer{external: probe, selection: selection, progress: indexRunProgress{
				Index: bitmapReplayParcelID, From: 10, Height: oldHeight, BlockHash: testID(901833), Commitment: testID(901834),
				ParcelValidatedHeight: &oldHeight, ParcelValidatedHash: testID(901833),
			}}
			c.parcelObservationKey, c.parcelValidationKey = "previous selected block", "previous selected evidence"
			if err := a.reconcileRunConsumer(context.Background(), c, a.currentChainAuthority()); err != nil {
				t.Fatal(err)
			}
			if c.parcelObservationKey != "" || c.parcelValidationKey != "" {
				t.Fatal("recovery retained memoized proof work for a disconnected checkpoint")
			}
			// An asynchronous lane cannot sample its writer. Its first saved
			// progress must already reflect the reconciled durable checkpoint.
			c.parcelBusy = true
			reads := probe.reads
			a.indexRunLoaded = true
			a.indexRunState = indexRunDocument{Schema: 1, Run: &indexRunRecord{ID: "reconciled-parcel", Request: indexRunRequest{Consumers: []indexRunSelection{selection}}}}
			if err := a.saveRunProgress("reconciled-parcel", "waiting", "", []*indexRunConsumer{c}, indexRunCounts{}, 11, testID(901833)); err != nil {
				t.Fatal(err)
			}
			if probe.reads != reads {
				t.Fatal("sampled a busy Parcel writer")
			}
			p := a.indexRunSnapshot().Run.Consumers[0]
			if retained {
				cp := probe.checkpoint
				if p.Height != cp.Height || p.BlockHash != cp.BlockHash || p.Commitment != cp.Commitment || p.ParcelValidatedHeight == nil || *p.ParcelValidatedHeight != cp.Height || p.ParcelValidatedHash != cp.BlockHash {
					t.Fatal("busy lane republished disconnected Parcel coverage", p)
				}
			} else if p.Height != 9 || p.BlockHash != "" || p.Commitment != "" || p.ParcelValidatedHeight != nil || p.ParcelValidatedHash != "" {
				t.Fatal("busy lane retained coverage without a checkpoint", p)
			}
		})
	}
}

func TestBitmapReconcileSelectedShorterChainAndUnknownHeaders080(t *testing.T) {
	for _, mode := range []string{"shorter", "unknown_tip", "unknown_ancestor", "invalid_ancestor", "unavailable_ancestor", "changing_tip", "publication_denied"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			// Explicit physical-codec fixture: these frozen writes establish
			// retained checkpoints, not public source or consensus authority.
			s := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
			defer s.Close()
			first := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "")
			next := bitmapDevelopmentFixtureBlock(first.Height+1, first.Hash)
			for _, block := range []blockView{first, next} {
				if err := s.applyBitmapOracle(ctx, block, nil); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(filepath.Join(s.dir, "head.json"))
			if err != nil {
				t.Fatal(err)
			}
			tip := first.Height
			if mode == "unknown_ancestor" || mode == "invalid_ancestor" || mode == "unavailable_ancestor" {
				tip = next.Height
			}
			tipCalls := 0
			unavailable := errors.New("fixture selected header unavailable")
			hashAt := func(height int64) (string, error) {
				if height > tip {
					t.Fatalf("requested disconnected height %d above selected tip %d", height, tip)
				}
				if height == tip {
					tipCalls++
					if mode == "unknown_tip" {
						return "", nil
					}
					if mode == "changing_tip" && tipCalls >= 3 {
						return testID(901822), nil
					}
				}
				if tip == next.Height {
					if height == tip {
						return testID(901821), nil // changed selected branch
					}
					switch mode {
					case "unknown_ancestor":
						return "", nil
					case "invalid_ancestor":
						return "invalid", nil
					case "unavailable_ancestor":
						return "", unavailable
					}
				}
				return first.Hash, nil
			}
			if mode == "publication_denied" {
				ctx = context.WithValue(ctx, indexRunPublicationKey{}, func() error { return unavailable })
			}
			err = s.ReconcileSelected(ctx, tip, hashAt)
			if mode != "shorter" {
				if err == nil || s.head == nil || s.head.Height != next.Height {
					t.Fatal("unavailable or changed selected authority rewound head", err, s.head)
				}
				after, readErr := os.ReadFile(filepath.Join(s.dir, "head.json"))
				if readErr != nil || string(after) != string(before) {
					t.Fatal("rejected reconciliation changed durable head", readErr)
				}
				if (mode == "unavailable_ancestor" || mode == "publication_denied") && !errors.Is(err, unavailable) {
					t.Fatal("lost authority error identity", err)
				}
				return
			}
			if err != nil || s.head == nil || s.head.Height != first.Height || s.head.BlockHash != first.Hash {
				t.Fatal("known shorter selected chain did not restore retained checkpoint", err, s.head)
			}
			stored, err := readBitmapDevelopmentHead(ctx, s.root, s.id)
			if err != nil || stored == nil || stored.Commitment != s.head.Commitment {
				t.Fatal("shorter selected head not durable", err, stored)
			}
		})
	}
}
