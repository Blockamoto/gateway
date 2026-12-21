package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

// Windows will not rename an ancestor of an open change notification.
// Releasing a completed import must never require the garbage collector.
func TestTableImportPublicationReleasesWatches(t *testing.T) {
	j := import079FixtureWriter(t, import079TestRequest(t, 9))
	import079TestMust(t, j.convertRaw())
	j.flags[9] |= import079TX
	old := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(old)
	import079TestMust(t, j.convertFields())
	if len(j.manifest.Segments) != 1 || len(j.manifest.Segments[0].Keys) == 0 {
		t.Fatal("expected a checked native projection and lookup")
	}
	published := filepath.Join(filepath.Dir(j.root), "published")
	import079TestMust(t, os.Rename(j.root, published))
	j.app.dataDir = published
	j.app.headersPath = filepath.Join(published, "headers", "headers.bin")
	import079TestMust(t, import079VerifySources(j.ctx, j.app, j.manifest.Segments[0]))
	import079TestMust(t, os.Rename(published, j.root))
}

// A real independent reader should still block the handoff. A later Resume
// must revalidate and reuse the copy after the other reader closes.
func TestTableImportPublicationBusyCanResume(t *testing.T) {
	req := import079TestRequest(t, 0, 1, 2, 9)
	req.Action = "stage"
	pending := filepath.Join(req.Destination, import079Stage)
	var file *os.File
	_, err := import079Run(context.Background(), req, func(p import079Progress) {
		if p.Step == "Compare" && file == nil {
			var e error
			file, e = os.Open(filepath.Join(pending, "headers", "headers.bin"))
			import079TestMust(t, e)
		}
	})
	if file == nil {
		t.Fatal("did not reach publication", err)
	}
	// Capture the volume and file index from the handle. A pathname
	// stat can defer the lookup until after its old parent has moved.
	old, statErr := file.Stat()
	import079TestMust(t, file.Close())
	import079TestMust(t, statErr)
	if err == nil || !strings.Contains(err.Error(), "choose Resume with the same folders") {
		t.Fatal("missing recovery guidance", err)
	}
	import079TestMust(t, import079Absent(filepath.Join(req.Destination, import079Folder)))
	resumed := import079TestRun(t, req, "resume")
	current, err := os.Stat(filepath.Join(resumed.Profile, "headers", "headers.bin"))
	import079TestMust(t, err)
	if resumed.Raw != 4 || !os.SameFile(old, current) {
		t.Fatal("resume replaced the retained source")
	}
	import079TestRun(t, req, "verify")
}
