package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"time"
)

const locatorRoute = "/api/v1/table/locators"

type locatorStatus struct {
	ID          string                   `json:"id"`
	State       string                   `json:"state"`
	Message     string                   `json:"message,omitempty"`
	Coverage    []bitcoinSpan            `json:"coverage"`
	Permanent   []bitcoinSpan            `json:"permanent"`
	Windows     map[string][]bitcoinSpan `json:"windows,omitempty"`
	Rows        int64                    `json:"rows"`
	Bytes       int64                    `json:"bytes"`
	SearchBytes int64                    `json:"search_bytes"`
	OffsetBytes int64                    `json:"offset_bytes"`
	Revision    string                   `json:"revision,omitempty"`
}

func (h locatorHead) coverage() []bitcoinSpan {
	spans := make([]bitcoinSpan, 0, len(h.Pieces))
	for _, r := range h.Pieces {
		spans = append(spans, bitcoinSpan{r.From, r.To})
	}
	slices.SortFunc(spans, func(a, b bitcoinSpan) int { return int(a.From - b.From) })
	out := spans[:0]
	for _, span := range spans {
		if n := len(out); n != 0 && out[n-1].To+1 >= span.From {
			out[n-1].To = max(out[n-1].To, span.To)
		} else {
			out = append(out, span)
		}
	}
	return out
}

func (h locatorHead) status() locatorStatus {
	id := h.ID
	s := locatorStatus{ID: id, State: "empty", Coverage: []bitcoinSpan{}, Permanent: []bitcoinSpan{}, Windows: make(map[string][]bitcoinSpan)}
	if len(h.Pieces) > 0 {
		s.Revision = h.Revision
		s.SearchBytes = h.searchSize()
		s.Bytes = s.SearchBytes
		for _, r := range h.Pieces {
			s.Bytes += r.bytes(id)
			s.Rows += r.Rows
			s.SearchBytes += r.searchBytes(id)
			if id != locatorSpenders {
				s.OffsetBytes += r.Rows * locatorStride
			}
		}

		s.State = "ready"
		s.Coverage = h.coverage()
	}
	return s
}

// A recovered Spends range has a checked, continuous permanent prefix.
// Byte and row counts describe the retained files, including later data.
func (h locatorHead) recoveredStatus(tip int64) locatorStatus {
	s := h.status()
	s.Coverage = []bitcoinSpan{{0, tip}}
	s.Permanent = []bitcoinSpan{{0, tip}}
	s.Message = fmt.Sprintf("Recovered through block %d. Stored totals include later history.", tip)
	return s
}

func (a *app) locatorInventory(ctx context.Context) ([]locatorStatus, error) {
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, err := a.pinTableStoreLocked()
	if err != nil {
		return nil, err
	}
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return nil, err
	}
	defer v.close()
	out := make([]locatorStatus, 0, len(locatorIDs))
	for _, id := range locatorIDs {
		h, err := readLocatorHead(p, id)
		s := locatorHead{ID: id}.status()
		if err == nil {
			err = h.checkCoverage(ctx, p, v)
			if err == nil {
				s = h.status()
			} else if errors.Is(err, errLocatorStale) && p.sharedSpends(id) {
				if err = p.pinTransactions(); err == nil {
					err = p.withUndoPrefix(ctx, v, func(u undoColumnView) error {
						s = h.recoveredStatus(u.through)
						return nil
					})
					if err == nil {
						out = append(out, s)
						continue
					}
				}
			}
		}
		if err != nil {
			s.State = "unavailable"
			s.Message = err.Error()
		} else if len(h.Pieces) > 0 {
			s.Permanent = append(s.Permanent, h.spans("")...)
			for _, r := range h.Pieces {
				if r.Owner != "" && s.Windows[r.Owner] == nil {
					s.Windows[r.Owner] = h.spans(r.Owner)
				}
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func (a *app) handleLocators(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("no URL parameters expected"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		tracks, err := a.locatorInventory(ctx)
		if err != nil {
			jsonError(w, 409, err)
			return
		}
		writeJSON(w, map[string]any{"tracks": tracks, "stride": locatorStride})
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, 4096) {
		return
	}
	var q locatorQuery
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || decoder.Decode(&q) != nil || q.validate() != nil {
		jsonError(w, 400, fmt.Errorf("check the selected lookup, transaction ID or zero-based position"))
		return
	}
	if q.TxID != "" {
		rows, h, err := a.locatorSearch(ctx, q.ID, q.TxID, q.Vout)
		if err != nil {
			jsonError(w, 409, err)
			return
		}
		state := "found"
		message := "Saved positions on the selected chain."
		if len(rows) > 1 {
			state = "multiple"
			message = "Multiple matches. Inspect each position before linking the transactions."
		}
		if len(rows) == 0 {
			state = "unknown"
			message = "No matching transaction in the saved lookup ranges."
			if q.ID == locatorSpenders {
				message = "No matching spend in the saved ranges. The output’s spend status is unknown."
			}
		}
		writeJSON(w, map[string]any{"state": state, "id": q.ID, "coverage": h.Coverage, "message": message, "matches": rows})
		return
	}
	result, err := a.readLocator(ctx, q)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}
