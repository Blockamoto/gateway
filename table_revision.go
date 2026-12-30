package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// A revision is only a prompt to re-read visible rows. It never authorizes
// cached bytes, nor replaces any chain, manifest or block integrity checks.
type tableRevisionState struct {
	mu         sync.Mutex
	watches    map[string]*segmentWatch
	generation string
}

func (a *app) tableRevision(out *indexStatusView) string {
	state := &a.indexStatusPoll.table
	state.mu.Lock()
	defer state.mu.Unlock()
	// Observe a fixed number of storage roots, never the individual heads,
	// blocks or historical rows. Use independent signals so a UI poll cannot
	// consume a storage validator's change notification.
	next := make(map[string]*segmentWatch)
	dirty := state.generation == ""
	fallback := int64(0)
	watch := func(path string, tree bool) {
		previous := state.watches[path]
		current := previous.refresh(path, tree)
		if current != previous {
			dirty = true
		}
		if current != nil {
			next[path] = current
		} else if _, err := os.Stat(path); !os.IsNotExist(err) {
			// Platforms without native signals and transient watcher failures:
			// refresh conservatively at a bounded rate, never scan a directory.
			fallback = time.Now().Unix() / 5
		}
	}
	if a.dataDir != "" {
		watch(rawSegmentDir(a.dataDir), false)
		watch(filepath.Join(a.dataDir, "blocks", "raw"), false)
		watch(filepath.Join(a.dataDir, "indexes", "sources"), false)
		if root, err := a.tableIndexRoot(); err == nil {
			if ns, err := tableNamespace(root); err == nil {
				fields := filepath.Join(root, ns, tableFieldDirectory)
				watch(fields, runtime.GOOS == "windows")
				if runtime.GOOS == "linux" {
					x := filepath.Join(fields, transactionsDirectory)
					watch(x, false)
					watch(filepath.Join(x, "fixed"), false)
					watch(filepath.Join(x, "fixed", "data"), true)
					data := filepath.Join(x, "data")
					watch(data, false)
					if next[data] != nil {
						for _, digit := range tableLiveDigits {
							watch(filepath.Join(data, string(digit)), false)
						}
					}
				}
				if runtime.GOOS == "linux" {
					// Windows watches recursively. Linux uses the existing bounded
					// segment buckets plus the 16 Live buckets and both head directories.
					for _, name := range []string{tableSegmentDirectory, tableLiveDirectory} {
						dir := filepath.Join(fields, name)
						watch(dir, false)
						data := filepath.Join(dir, "data")
						watch(data, name == tableSegmentDirectory)
						if name == tableLiveDirectory && next[data] != nil {
							for _, digit := range tableLiveDigits {
								watch(filepath.Join(data, string(digit)), false)
							}
						}
					}
				}
			}
		}
	}
	if a.headersPath != "" {
		watch(filepath.Dir(a.headersPath), false)
	}
	for path, w := range state.watches {
		if next[path] == nil {
			w.close()
			dirty = true
		}
	}
	state.watches = next
	if dirty {
		state.generation = randomRequestID()
	}
	rawRevision, rawState := "", ""
	for _, t := range out.Timeline.Tracks {
		if t.ID == "blocks" && t.RetainedCoverage != nil {
			rawRevision, rawState = t.RetainedCoverage.Revision, t.RetainedCoverage.State
			break
		}
	}
	return indexDigest([]any{state.generation, fallback, out.Timeline.TipKnown, out.Timeline.TipHeight, out.Timeline.TipHash, rawRevision, rawState})
}
