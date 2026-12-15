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
	var free *uint64
	gatewayIndexFolderMu.RLock()
	if pin, err := s.app.pinTableStoreLocked(); err == nil {
		read := s.space
		if read == nil {
			read = tableAvailableSpace
		}
		if n, err := read(pin.path); err == nil && n != ^uint64(0) && pin.check() == nil {
			free = &n
		}
	}
	gatewayIndexFolderMu.RUnlock()
	// This predicts encoded header-only chunks. Once the selection needs
	// transaction data, estimates come from the run's own committed bytes.
	writeJSON(w, map[string]any{
		"index_free_bytes": free,
		"header_bytes":     binary.Size(bitcoinHeaderRecord{}),
		"chunk_bytes":      (&bitcoinFieldSet{}).size(),
		"blocks_per_chunk": bitcoinFieldMaxBlocks,
		"max_chunk_bytes":  bitcoinFieldMaxBytes,
		"headroom_bytes":   tableStoreHeadroom,
	})
}
