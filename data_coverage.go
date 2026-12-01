package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Bounded filesystem metadata only: detection is not an archival scan and does
// not open or modify Core's LevelDB files or require its daemon to be running.
func mountedPreparationInfo(s appSettings) map[string]any {
	selected := s
	selected.CoreMountDisabled = false
	dir := resolveCoreBlocksDir(selected)
	found, readable := false, false
	if dir != "" {
		if f, e := os.Open(dir); e == nil {
			readable = true
			for batch := 0; batch < 16; batch++ {
				names, e := f.Readdirnames(128)
				for _, name := range names {
					if strings.HasPrefix(name, "blk") && strings.HasSuffix(name, ".dat") {
						found = true
						break
					}
				}
				if found || e != nil {
					break
				}
			}
			f.Close()
		}
	}
	enabled := !s.CoreMountDisabled && readable && found
	note := "Select readable Bitcoin block files to prepare local block locators. Core RPC is not required."
	if enabled {
		note = "Build Gateway-owned block locators without copying block bodies. Core can remain stopped."
	}
	return map[string]any{"directory": dir, "readable": readable, "block_files_found": found, "selected": !s.CoreMountDisabled, "available": enabled, "record_bytes": coreIndexRecordSize, "note": note}
}
func (a *app) handleDataCoverage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	a.cacheMu.RLock()
	cacheRanges := []heightInterval{}
	publicRanges := []heightInterval{}
	privateCount := 0
	cacheCount := len(a.cacheIndex.Blocks)
	for _, e := range a.cacheIndex.Blocks {
		if e.Height >= 0 {
			cacheRanges = append(cacheRanges, heightInterval{From: e.Height, To: e.Height})
			if !e.Private && settings.ShareCache {
				publicRanges = append(publicRanges, heightInterval{From: e.Height, To: e.Height})
			}
		}
		if e.Private {
			privateCount++
		}
	}
	a.cacheMu.RUnlock()
	// This is possession metadata. Serving retains its own integrity gates.
	cached, truncated := limitRanges(cacheRanges)
	shared, sharedTruncated := limitRanges(publicRanges)
	sidecarBytes := int64(0)
	// Count only Gateway's own locator sidecar, never the Core block bodies.
	store := a.coreStoreStatusView()
	if st, e := os.Stat(a.coreStoreIndexPath()); e == nil {
		sidecarBytes = st.Size()
	}
	writeJSON(w, map[string]any{
		"headers": a.getStatus(), "core": inspectCore(settings), "mounted": store,
		"mounted_preparation": mountedPreparationInfo(settings), "mounted_locator_bytes": sidecarBytes,
		"cache": map[string]any{
			"blocks": cacheCount, "private_blocks": privateCount, "ranges": cached, "truncated": truncated,
			"sharing_eligible_ranges": shared, "sharing_ranges_truncated": sharedTruncated,
		},
		"serving":  map[string]any{"enabled": false, "locked": true, "reason": releaseLockReason("gateway-peerhood")},
		"settings": settings.public(), "data_directory": filepath.Clean(a.dataDir),
		"notes": []string{
			"Local cache ranges describe retained metadata, not a fresh audit of every block file.",
			"Header coverage, retained block bodies and full consensus validation are separate.",
			"Storage shows mounted locator and downloaded cache coverage separately.",
		},
	})
}
