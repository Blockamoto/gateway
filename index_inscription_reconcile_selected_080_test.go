package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInscriptionReconcileSelectedAuthorityFences080(t *testing.T) {
	first, second := inventoryLiveMainnetBlocks080(t)
	for _, mode := range []string{"shorter", "unknown_tip", "unknown_ancestor", "invalid_ancestor", "unavailable_ancestor", "changing_tip", "cancel_before_publication", "cancel_during_final_tip_read", "publication_denied"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s, err := openIndexStore(t.TempDir(), "inscriptions")
			if err != nil {
				t.Fatal(err)
			}
			s.head.Mode = "lean"
			// These are authentic nonempty bodies, admitted by the current
			// native producer. Only the selected-chain transition is controlled.
			for _, block := range []blockView{first, second} {
				if err := s.appendBlock(block, first.Height, "ephemeral"); err != nil {
					t.Fatal(err)
				}
			}
			prior := s.checkpoint.Commitment
			before, err := os.ReadFile(filepath.Join(s.dir, "head.json"))
			if err != nil {
				t.Fatal(err)
			}
			tip := first.Height
			if mode == "unknown_ancestor" || mode == "invalid_ancestor" || mode == "unavailable_ancestor" {
				tip = second.Height
			}
			tipCalls := 0
			unavailable := errors.New("controlled selected-header failure")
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
						return second.Hash, nil
					}
					if mode == "cancel_before_publication" && tipCalls == 2 {
						cancel()
					}
					if mode == "cancel_during_final_tip_read" && tipCalls == 3 {
						cancel()
					}
				}
				if tip == second.Height {
					if height == tip {
						return first.Hash, nil // controlled replacement at the same height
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
			err = s.reconcileNativeSelected(ctx, tip, hashAt)
			if mode != "shorter" {
				if err == nil || s.checkpoint == nil || s.checkpoint.Commitment != prior {
					t.Fatal("unavailable, cancelled or changed authority rewound inventory", err, s.checkpoint)
				}
				after, readErr := os.ReadFile(filepath.Join(s.dir, "head.json"))
				if readErr != nil || !bytes.Equal(before, after) {
					t.Fatal("rejected reconciliation changed durable head", readErr)
				}
				if (mode == "cancel_before_publication" || mode == "cancel_during_final_tip_read") && !errors.Is(err, context.Canceled) {
					t.Fatal("lost cancellation identity", err)
				}
				if (mode == "unavailable_ancestor" || mode == "publication_denied") && !errors.Is(err, unavailable) {
					t.Fatal("lost authority error identity", err)
				}
				return
			}
			if err != nil || s.checkpoint == nil || s.checkpoint.Height != first.Height || s.checkpoint.BlockHash != first.Hash {
				t.Fatal("known shorter selected chain did not restore retained checkpoint", err, s.checkpoint)
			}
			reopened, err := openIndexStore(s.profileRoot, "inscriptions")
			if err != nil || reopened.checkpoint == nil || reopened.checkpoint.Commitment != s.checkpoint.Commitment {
				t.Fatal("shorter selected head was not durable", err)
			}
			if _, err := os.Stat(filepath.Join(s.dir, "commits", prior+".json")); err != nil {
				t.Fatal("disconnected immutable inventory was not retained", err)
			}
		})
	}
}
