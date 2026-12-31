package main

import (
	"os"
	"path/filepath"
	"testing"

	"./internal/updateapply"
)

// A creation-only projection may run on a suffix. The same range cannot
// describe complete state. Apply the worker's origin rule at persistence too.
func TestTableRunsAuditStateHistory(t *testing.T) {
	_, h, saved := checkpointFixture(t)
	single := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	for _, segmented := range []bool{false, true} {
		prefix := "Single "
		if segmented {
			prefix = "Segmented "
		}
		for _, mode := range []string{"project", "state"} {
			example := makeRunExample(mode, prefix+"suffix "+mode, saved.ToHash, 1)
			example.scope = `"from":1,"to":1`
			body := example.request("", single.Revision)
			if segmented {
				body = requestSegmentRun(example, "", saved)
			}
			result := indexInterfaceCall(h, "POST", tableRunsRoute, body)
			if mode == "state" && result.Code != 400 && result.Code != 409 ||
				mode == "project" && result.Code != 200 {
				t.Errorf("segmented=%t mode=%s from=1 got %d %.160s", segmented, mode, result.Code, result.Body.String())
			}
		}
	}
}

// Previously written data can have correct byte checksums while the state
// calculation lacks its origin. Both metadata and full reads must flag it.
func TestTableRunsAuditOldSuffix(t *testing.T) {
	_, _, source := checkpointFixture(t)
	example := makeRunExample("state", "Old suffix", source.ToHash, 1)
	row, _, err := parseTableRun([]byte(requestSegmentRun(example, "", source)))
	if err != nil {
		t.Fatal(err)
	}
	row.From = 1
	data, err := row.encode()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, row.ID+".bin")
	if !recipeStoreHashValid(row.ID) || updateapply.CheckPath(path) != nil {
		t.Fatal("invalid fixture path", path)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, values := range []bool{false, true} {
		got, err := readTableRun(dir, row.ID, values)
		if err != nil || got.State != "damaged" || got.Values != nil {
			t.Fatal("previous state calculation without origin accepted", err)
		}
	}
}

func TestTableCheckpointAuditIsolatedProfiles(t *testing.T) {
	_, first, source := checkpointFixture(t)
	_, second, other := checkpointFixture(t)
	if source.ID != other.ID || source.Revision != other.Revision {
		t.Fatal("expected identical underlying fixture data")
	}
	image := checkpointSample(source, 1)
	saved := checkpointInfo(t, first, source, "none", image)
	example := makeRunExample("fields", "Independent profile", source.ToHash, 1)
	run := runCall(t, first, tableRunsRoute, requestSegmentRun(example, "", source), 200)
	if got := checkpointInfo(t, second, other, "", nil); got.State != "none" {
		t.Fatal("restart image leaked between profiles")
	}
	checkpointResponse(t, second, checkpointRequest(other, saved.Version, nil), 409)
	runCall(t, second, run.route(), "", 404)
	checkpointRead(t, first, source, saved.Version, image)
}

// Simulate silent corruption. Restoring the file time prevents relying on
// timestamp and size alone as evidence for a prefix skipped during resume.
func TestTableCheckpointAuditEarlierChunk(t *testing.T) {
	a, h, source := checkpointFixture(t)
	saved := checkpointInfo(t, h, source, "none", checkpointSample(source, 1))
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	head, err := pin.readHead(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	section := fixtureBlob(t, pin, head.Tail[0].Hash)
	path := section.path
	if rel, err := filepath.Rel(a.dataDir, path); err != nil || !filepath.IsLocal(rel) || updateapply.CheckPath(path) != nil {
		t.Fatal("invalid fixture path", path)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[section.offset+section.size/2] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if current, err := os.Stat(path); err != nil || current.Size() != st.Size() || !current.ModTime().Equal(st.ModTime()) {
		t.Fatal("failed to preserve source metadata", err)
	}
	result := checkpointRequest(source, saved.Version, nil)
	checkpointResponse(t, h, result, 409)
}
