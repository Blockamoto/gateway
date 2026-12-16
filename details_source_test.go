package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestTableSourcePolicy(t *testing.T) {
	direct := appSettings{Onboarded: true, CoreDisabled: true, CoreMountDisabled: true, HeadersPaused: true}
	if !direct.tablePeerSource() {
		t.Fatal("direct peer source lost when header sync paused")
	}
	for _, change := range []func(*appSettings){
		func(s *appSettings) { s.Onboarded = false },
		func(s *appSettings) { s.NetworkDisabled = true },
		func(s *appSettings) { s.NetworkDisabledByCore = true },
		func(s *appSettings) { s.CoreDisabled = false },
		func(s *appSettings) { s.CoreMountDisabled = false },
	} {
		s := direct
		change(&s)
		if s.tablePeerSource() {
			t.Fatal("peer source permitted without direct configuration")
		}
	}
}

func TestDetailsSourceTable170(t *testing.T) {
	a := segmentFindFixture(t)
	service := newTableSegments(a)
	h := http.HandlerFunc(service.handle)
	s := createSegment(t, h, 167, 170, []string{"header", "block"})
	s = segmentCall(t, h, s.step("advance"), 200)
	if s.Through != 170 {
		t.Fatal(s)
	}
	b := withoutNativeSources(t, a, 170)
	b.settings = appSettings{Onboarded: true, NetworkDisabled: true, CoreDisabled: true, CoreMountDisabled: true, HeadersPaused: true}
	b.primeHeaderStatus()
	if e := b.saveSetupRetention(true, b.indexRunSnapshot().Revision); e != nil {
		t.Fatal(e)
	}
	target, e := b.localBlockTarget(170)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	for _, offline := range []bool{true, false} {
		b.settings.NetworkDisabled = offline
		v, e := b.fetchAndDecodeTargetContext(ctx, target)
		if e != nil || v.SourceNetwork != "table-segment-block" || v.TransactionCount != 2 || len(v.verifiedRaw) != 490 || v.Verification.P2PChecksum || v.CacheVisibility != "private" || v.Evidence.Bytes != v.SourceNetwork {
			t.Fatal(v.SourceNetwork, v.TransactionCount, e)
		}
		if rec, _ := rawSegmentReceiptAt(ctx, b.dataDir, target); rec != nil {
			t.Fatal("inspection duplicated body")
		}
	}
	b.settings.NetworkDisabled = true
	if got, err := b.tableOpenBlock(ctx, target, true); err != nil || got.storage != "table-segment-block" {
		t.Fatal(got.storage, err)
	}
	wrong := target
	wrong.HashDisplay = genesisHashDisplay
	if _, e := b.fetchAndDecodeTargetContext(ctx, wrong); e == nil {
		t.Fatal("accepted wrong hash")
	}
	var damaged bool
	e = filepath.Walk(b.dataDir, func(p string, i os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if filepath.Ext(p) == ".bin" && len(i.Name()) == 68 {
			damaged = true
			return os.WriteFile(p, []byte("invalid"), 0600)
		}
		return nil
	})
	if e != nil || !damaged {
		t.Fatal("missing fixture", e)
	}
	if _, e := b.fetchAndDecodeTargetContext(ctx, target); e == nil {
		t.Fatal("trusted broken segment")
	}
	if _, err := b.tableOpenBlock(ctx, target, true); err == nil {
		t.Fatal("cached withdrawn Table body")
	}
}
