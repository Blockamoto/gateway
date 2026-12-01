package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParcelReplayV4MetadataPostIOCancellation(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name, check := "new_file", 3
		if existing {
			name, check = "existing_file", 2
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "receipt.json")
			raw := []byte("{\"bounded\":true}\n")
			if existing {
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			base, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := &recipeCancelOnCheckContext{Context: base, cancel: cancel, remaining: check}
			err := parcelReplayWriteMetadata080(ctx, path, raw)
			if !errors.Is(err, context.Canceled) || ctx.remaining != 0 {
				t.Fatal("metadata I/O returned authority after cancellation", err, ctx.remaining)
			}
			stored, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(stored, raw) {
				t.Fatal("test did not reach the completed metadata I/O boundary", err)
			}
		})
	}
}
