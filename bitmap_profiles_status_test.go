package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBitmapSavedProfilesStayOutsideCurrentStatusAndTimeline(t *testing.T) {
	a, _, _ := timelineFixture(t, 1)
	ctx := t.Context()
	district := bitmapTestCreateProfile(t, a.dataDir, "Own-body comparison", 0, true)
	rules := bitmapReferenceAnswers("district")
	rules["burns"] = 1
	if _, err := bitmapSaveStoredProfile(ctx, a.dataDir, bitmapProfileRequest{Action: "save_draft", Kind: "district", Label: "Unimplemented burn policy", Rules: rules}); err != nil {
		t.Fatal(err)
	}
	// A saved interpretation remains identifiable for compatibility. Its
	// presence on disk cannot add a consumer to the current Timeline.
	before, err := bitmapProfileInstances(ctx, a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	custom := 0
	for _, i := range before {
		if !bitmapCustomConsumerID(i.ID) {
			continue
		}
		custom++
		if i.Kind != "district" && i.DistrictInstance != district.ID {
			t.Fatal("wrong parent in saved profile", i)
		}
	}
	if custom != 3 {
		t.Fatal("fixture must include the district and both linked profiles", custom)
	}
	status := a.indexStatus()
	after, err := bitmapProfileInstances(ctx, a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("reading current status modified saved profiles")
	}
	seen := make(map[string]bool)
	for _, d := range status.Definitions {
		if !releaseFeatureAvailable(d.ID) || seen[d.ID] {
			t.Fatal("unexpected or duplicate definition", d.ID)
		}
		seen[d.ID] = true
		timelineTrack(t, status.Timeline, d.ID)
	}
	if len(seen) != len(indexDefinitions()) || len(status.Timeline.Tracks) != len(seen) {
		t.Fatal("saved profiles displaced current tracks", status.Timeline.Tracks)
	}
	for _, i := range status.Instances {
		if !seen[i.Definition] {
			t.Fatal("status exposed a hidden instance", i.Definition)
		}
	}
	for _, i := range before {
		if bitmapCustomConsumerID(i.ID) {
			if _, err := os.Stat(bitmapDevelopmentDir(a.dataDir, i.ID)); !os.IsNotExist(err) {
				t.Fatal("reading status created a derived store", i.ID, err)
			}
		}
	}
	if a.indexCancel != nil || a.indexJob.ID != "" || status.Run.Run != nil || status.Run.Configured || len(status.Jobs) != 0 {
		t.Fatal("reading saved profiles started work", status.Run, status.Jobs)
	}
	for _, name := range []string{"run.json", "job.json", "queue.json"} {
		if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", name)); !os.IsNotExist(err) {
			t.Fatal("reading status persisted an index job", name, err)
		}
	}
}

func TestBitmapDamagedRegistryIsIsolatedFromCurrentStatus(t *testing.T) {
	a, _, _ := timelineFixture(t, 1)
	before := a.indexStatus()
	bitmapTestCreateProfile(t, a.dataDir, "Saved custom track", 1, false)
	path := bitmapProfilePath(a.dataDir)
	const damaged = "damaged registry"
	if err := os.WriteFile(path, []byte(damaged), 0600); err != nil {
		t.Fatal(err)
	}
	// The compatibility reader must reject the damaged registry. The current
	// catalogue has no dependency on that reader, even for a damaged profile.
	if _, err := bitmapProfileInstances(t.Context(), a.dataDir); err == nil {
		t.Fatal("invalid profile registry was accepted")
	}
	after := a.indexStatus()
	if len(before.Definitions) == 0 || !reflect.DeepEqual(before.Definitions, after.Definitions) ||
		!reflect.DeepEqual(before.Timeline.Tracks, after.Timeline.Tracks) || !reflect.DeepEqual(before.Errors, after.Errors) {
		t.Fatal("an unused registry affected current Timeline status", after.Errors)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != damaged {
		t.Fatal("status rewrote an unrelated registry", err)
	}
}
