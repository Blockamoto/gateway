package main

import (
	"encoding/binary"
	"fmt"
	"net/http"
)

const tableSpaceRoute = "/api/v1/table/space"

// The review and running meters share an estimate of the selected index
// volume. Never reveal its name or inspect a caller-provided path. Unknown
// space (including disconnected drives) is distinct from a full volume.
func (s *tableSegments) handleTableSpace(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("open the index space estimate without query parameters"))
		return
	}
	// A snapshot is advisory. Actual writes always recheck available space
	// at the destination and commit only a fully verified chunk.
	var free, blocksFree *uint64
	var managed *int64
	var pending int64
	budget := s.app.indexLimit()
	gatewayIndexFolderMu.RLock()
	if pin, err := s.app.pinTableStoreLocked(); err == nil {
		read := s.space
		if read == nil {
			read = tableAvailableSpace
		}
		if n, err := read(pin.path); err == nil && n != ^uint64(0) && pin.check() == nil {
			free = &n
			if pin.path == s.app.dataDir {
				blocksFree = free
			} else if count, e := read(s.app.dataDir); e == nil && count != ^uint64(0) {
				blocksFree = &count
			}
			b := &s.app.indexSpace
			b.mu.Lock()
			if budget > 0 && s.app.countIndexLocked(r.Context(), pin.path) == nil {
				used := b.used
				managed = &used
			}
			pending = b.reserved
			b.mu.Unlock()
		}
	}
	gatewayIndexFolderMu.RUnlock()
	// Keep the grouped size for existing exports. New header views cost a
	// single receipt per chunk, plus the range manifest and references.
	writeJSON(w, map[string]any{
		"blocks_free_bytes": blocksFree,
		"index_free_bytes":  free,
		"managed_bytes":     managed,
		"reserved_bytes":    pending,
		"index_limit_bytes": budget,
		"receipt_bytes":     headerViewSize,
		"header_bytes":      binary.Size(bitcoinHeaderRecord{}),
		"chunk_bytes":       (&bitcoinFieldSet{}).size(),
		"blocks_per_chunk":  bitcoinFieldMaxBlocks,
		"max_chunk_bytes":   bitcoinFieldMaxBytes,
		"headroom_bytes":    tableStoreHeadroom,
	})
}
