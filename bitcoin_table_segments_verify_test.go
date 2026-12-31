package main

import (
	"bytes"

	"strings"
	"testing"
)

// Verify warms the checked cursor for browsing, even if a previous save
// did not finish refreshing its secondary. It never advances that lookup.
func TestTableVerifySavedRangesReadOnly(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	fields := []string{"header", "transactions", "outputs", "value_sats"}
	r := createSegment(t, h, 0, 1, fields)
	r = segmentCall(t, h, segmentLimit(r, 1), 200)
	q := secondaryRequest{Source: secondarySource{"segments", r.ID, r.Revision}, Table: "outputs", Field: "value_sats"}
	secondaryBuildTest(t, h, q, "")
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	path := (secondaryManifest{Source: q.Source, Table: q.Table, Field: q.Field}).indexKey()
	first, err := pin.resultBytes(path, secondaryMaxManifest)
	if err != nil {
		t.Fatal(err)
	}
	next := segmentCall(t, h, r.step("advance"), 200)
	if next.State != "ready" || next.Segments != 2 {
		t.Fatal(next)
	}
	// Leave the lookup at its preceding revision, as after interruption.
	if err := pin.storeResult(t.Context(), path, 0, first); err != nil {
		t.Fatal(err)
	}
	window := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
	windowReceipt(t, h, window)
	cold := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	for _, extra := range []string{",\"max_chunks\":0", ",\"max_chunks\":33", ",\"max_blocks\":1", ",\"allow_peers\":true", ",\"keep\":1"} {
		segmentCall(t, cold, strings.TrimSuffix(next.step("verify"), "}")+extra+"}", 400)
		liveCall(t, cold, strings.TrimSuffix(window.step("verify"), "}")+extra+"}", 400)
	}
	segmentCall(t, cold, r.step("verify"), 409)
	one := segmentCall(t, cold, next.step("verify"), 200)
	if one.State != "resume" || one.Checked != 1 {
		t.Fatal(one)
	}
	last := segmentCall(t, cold, strings.TrimSuffix(next.step("verify"), "}")+",\"max_chunks\":32}", 200)
	if last.State != "ready" || last.Revision != next.Revision || last.Checked != 2 {
		t.Fatal(last)
	}
	if b, err := pin.resultBytes(path, secondaryMaxManifest); err != nil || !bytes.Equal(b, first) {
		t.Fatal("verification changed a stale lookup", err)
	}
	got := liveCall(t, cold, window.step("verify"), 200)
	if got.State != "ready" || got.Revision != window.Revision || got.Keep != 1 {
		t.Fatal(got)
	}
	if list := liveList(t, cold); len(list.Runs) != 1 || list.Runs[0].State != "ready" {
		t.Fatal("Live calculation is unavailable after verification", list)
	}
}
