package main

import "testing"

func TestSetupSharedRawBlocks(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	zero := int64(0)
	start := a.indexRunSnapshot()
	start.Prepared = indexRunRequest{In: &zero, Consumers: []indexRunSelection{{Index: "my-recipe", Recipe: true, Armed: true}}}
	a.indexRunState = start
	var err error
	if err = a.saveSetupRetention(true, start.Revision); err != nil {
		t.Fatal(err)
	}
	if err = a.saveSetupRetention(false, start.Revision); err == nil {
		t.Fatal("stale setup overwrote timeline")
	}
	restarted := &app{dataDir: a.dataDir}
	d := restarted.indexRunSnapshot()
	r := setupRetentionFor(d)
	if !r.Enabled || r.Locked || d.Prepared.In == nil || *d.Prepared.In != 0 {
		t.Fatalf("lost saved intent: %+v", d)
	}
	if h, ok := runSelection(d.Prepared, "my-recipe"); !ok || !h.Armed {
		t.Fatal("lost recipe")
	}
	if err = restarted.saveSetupRetention(false, r.Revision); err != nil {
		t.Fatal(err)
	}
	d = restarted.indexRunSnapshot()
	if setupRetentionFor(d).Enabled {
		t.Fatal("did not disarm")
	}
	d.Run = &indexRunRecord{State: "paused", Request: start.Prepared}
	restarted.indexRunState = d
	if err = restarted.saveSetupRetention(true, d.Revision); err == nil {
		t.Fatal("edited a paused run")
	}
}
