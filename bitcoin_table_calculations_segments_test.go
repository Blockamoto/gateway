package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requestSegmentRun(r runExample, previous string, source tableSegmentStatus) string {
	return fmt.Sprintf("{\"source_id\":%q,", source.ID) + r.request(previous, source.Revision)[1:]
}

func TestTableRunsSegmentSourceIsolation(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	selected := createSegment(t, h, 0, 1, []string{"header", "transactions", "outputs", "value_sats"})
	example := makeRunExample("fields", "amount", selected.ToHash, 1)
	first := segmentCall(t, h, segmentLimit(selected, 1), 200)
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", first), 409)
	full := segmentCall(t, h, segmentLimit(first, 1), 200)
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", first), 409)
	other := createSegment(t, h, 0, 1, []string{"header"})
	other = segmentCall(t, h, other.step("advance"), 200)
	wrong := full
	wrong.ID = other.ID
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", wrong), 409)
	wrong.ID = "../unexpected"
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", wrong), 400)
	wrong.ID = full.ID
	wrong.Revision = primary.Revision
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", wrong), 409)
	runCall(t, h, tableRunsRoute, example.request("", full.Revision), 409)
	runCall(t, h, tableRunsRoute, requestSegmentRun(makeRunExample("fields", "wrong anchor", full.FromHash, 1), "", full), 409)
	runCall(t, h, tableRunsRoute, requestSegmentRun(makeRunExample("fields", "out of range", full.ToHash, 2), "", full), 409)
	saved := runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", full), 200)
	if saved.SourceID != full.ID || saved.SourceRevision != full.Revision || saved.State != "ready" {
		t.Fatal(saved)
	}
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, "", other), 409)
	if same := runCall(t, h, tableRunsRoute, requestSegmentRun(example, saved.Revision, full), 200); same.Revision != saved.Revision {
		t.Fatal("unstable segmented record")
	}
	plain := makeRunExample("fields", "single", full.ToHash, 1)
	single := runCall(t, h, tableRunsRoute, plain.request("", primary.Revision), 200)
	if single.SourceID != "" || single.State != "ready" {
		t.Fatal("single range changed")
	}
	if len(runList(t, h)) != 2 {
		t.Fatal("both storage types must appear")
	}

	// Explicit bounded resume is required after a new session even if the
	// primary snapshot contains the same heights or has newer coverage.
	b := withoutNativeSources(t, a, 0, 1)
	h = indexInterfaceHandler(b)
	if got := runCall(t, h, saved.route(), "", 200); got.State == "ready" || got.SourceID != full.ID {
		t.Fatal("missing cross-session verification")
	}
	if got := runCall(t, h, single.route(), "", 200); string(got.Values) != plain.values {
		t.Fatal("unrelated primary calculation blocked")
	}
	segmentCall(t, h, full.step("resume"), 200)
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, saved.Revision, full), 409)
	segmentCall(t, h, full.step("resume"), 200)
	if got := runCall(t, h, saved.route(), "", 200); string(got.Values) != example.values {
		t.Fatal("saved calculation failed to reopen")
	}
	bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, primary.Revision), 200)
	if got := runCall(t, h, saved.route(), "", 200); string(got.Values) != example.values {
		t.Fatal("replacement of another source invalidated long calculation")
	}
	if got := runCall(t, h, single.route(), "", 200); got.State == "ready" {
		t.Fatal("stale single result")
	}

	// The anchor chunk survives. Lose the first chunk while the browser is open.
	pin, err := b.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(full.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(pin.segmentBlobPath(head.Tail[0].Hash)); err != nil {
		t.Fatal(err)
	}
	if got := runCall(t, h, saved.route(), "", 200); got.State == "ready" {
		t.Fatal("lost an earlier chunk")
	}
	runCall(t, h, tableRunsRoute, requestSegmentRun(example, saved.Revision, full), 409)
	scanRequest(t, h, full, "&scope=scan&height=1", 409)
}

func TestTableRunsSegmentLongFormat(t *testing.T) {
	// Exercise the range bound beyond a single 512-block snapshot without
	// needing a developer header archive in a clean checkout.
	example := makeRunExample("state", "large range", genesisHashDisplay, 1029)
	full := tableSegmentStatus{ID: genesisHashDisplay, Revision: strings.Repeat("b", 64)}
	if _, _, err := parseTableRun([]byte(example.request("", full.Revision))); err == nil {
		t.Fatal("legacy bound changed")
	}
	parsed, _, err := parseTableRun([]byte(requestSegmentRun(example, "", full)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := parsed.encode()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, parsed.ID+".bin")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := readTableRun(dir, parsed.ID, true)
	if err != nil || reopened.To != 1029 || reopened.SourceID != full.ID || !bytes.Equal(reopened.Values, parsed.Values) {
		t.Fatal("invalid long format", err)
	}
	data[binary.Size(tableRunHeader{})] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if broken, err := readTableRun(dir, parsed.ID, true); err != nil || broken.State != "damaged" || broken.Values != nil {
		t.Fatal("changed source ID accepted", err)
	}
}
