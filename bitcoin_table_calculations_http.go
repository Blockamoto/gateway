package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"

	"time"
)

// Serializing only calculation handlers bounds memory even if several tabs
// try to publish large workbooks. Source readers have their own admission.
var tableRunSlot = make(chan struct{}, 1)

type tableRunList struct {
	Runs []tableRunSummary `json:"runs"`
}

func (service *tableSegments) saveTableRun(ctx context.Context, s tableRunSummary, previous string, pin tableStorePin) (tableRunSummary, int, error) {
	a := service.app
	data, err := s.encode()
	if err != nil {
		return s, 500, err
	}
	s.Values = nil
	s.Revision, s.Bytes = recipeStoreHash(data), int64(len(data))
	if s.SourceID != "" {
		select {
		case service.slot <- struct{}{}:
			defer func() { <-service.slot }()
		case <-ctx.Done():
			return s, 503, ctx.Err()
		}
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err := pin.check(); err != nil {
		return s, 503, err
	}
	dir, err := a.tableRunDir()
	if err != nil {
		return s, 503, err
	}
	old, err := pin.openRun(dir, s.ID, false)
	if errors.Is(err, os.ErrNotExist) {
		ids, e := pin.runIDs(dir)
		if e != nil {
			return s, 503, e
		}
		if len(ids) >= tableRunMaxFiles {
			return s, 409, fmt.Errorf("this profile has reached its 128 calculation limit")
		}
	} else if err != nil {
		return s, 503, err
	}
	if old.Revision != previous {
		return s, 409, fmt.Errorf("this calculation changed. Review the current saved revision before replacing it")
	}
	if s.SourceID != "" {
		service.bindSegmentRunLocked(&s, service.segmentRunStatusLocked(ctx, s.SourceID, true))
	} else {
		s.bind(a.tableRunSourceLocked(ctx))
	}
	if s.State != "ready" {
		return s, 409, fmt.Errorf("cannot save this calculation: %s", s.Message)
	}
	if err = ctx.Err(); err != nil {
		return s, 409, err
	}
	if s.Revision != old.Revision {
		if err = pin.saveRun(ctx, dir, s, data, false); err != nil {
			return s, 500, fmt.Errorf("cannot save calculation: %w", err)
		}
		if old.Revision != "" {
			_ = a.refreshSavedSecondaries(ctx, pin, secondarySource{Kind: "calculation", ID: s.ID, Revision: s.Revision})
		}
	}
	return s, 200, nil
}

func (service *tableSegments) readTableRuns(ctx context.Context, query string) (any, int, error) {
	return service.readTableRunsMode(ctx, query, true)
}
func (service *tableSegments) readTableRunsMode(ctx context.Context, query string, values bool) (any, int, error) {
	a := service.app
	id, revision := "", ""
	if query != "" {
		params, err := url.ParseQuery(query)
		if err != nil || len(params) != 2 || len(params["id"]) != 1 || len(params["revision"]) != 1 ||
			!recipeStoreHashValid(params.Get("id")) || !recipeStoreHashValid(params.Get("revision")) {
			return nil, 400, fmt.Errorf("open a saved calculation using its identifier and exact revision")
		}
		id, revision = params.Get("id"), params.Get("revision")
	}
	// Read definitions without holding the chain lock across a directory scan.
	// No other calculation request can replace a file until this scan finishes.
	gatewayIndexFolderMu.RLock()
	dir, err := a.tableRunDir()
	var pin tableStorePin
	if err == nil {
		pin, err = a.pinTableStoreLocked()
	}
	if err == nil {
		err = pin.pinTransactions()
	}
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return nil, 503, err
	}
	ids := []string{id}
	if id == "" {
		ids, err = pin.runIDs(dir)
		if err != nil {
			return nil, 503, err
		}
	}
	list := tableRunList{Runs: make([]tableRunSummary, 0, len(ids))}
	for _, key := range ids {
		if err = ctx.Err(); err != nil {
			return nil, 503, err
		}
		row, e := pin.openRun(dir, key, values && id != "")
		if errors.Is(e, os.ErrNotExist) {
			return nil, 404, fmt.Errorf("the saved calculation is missing")
		}
		if e != nil {
			return nil, 503, e
		}
		if id != "" && row.Revision != revision {
			return nil, 409, fmt.Errorf("the calculation changed. Reload the saved list")
		}
		list.Runs = append(list.Runs, row)
	}
	if len(ids) == 0 {
		return list, 200, nil
	}
	// Take the segment slot before the chain and folder locks, exactly
	// like advance/resume. Never hold it while reading a request body.
	for i := range list.Runs {
		if list.Runs[i].SourceID == "" {
			continue
		}
		select {
		case service.slot <- struct{}{}:
			defer func() { <-service.slot }()
		case <-ctx.Done():
			return nil, 503, ctx.Err()
		}
		break
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	current, err := a.tableRunDir()
	if err != nil || dir != current {
		return nil, 503, fmt.Errorf("the index folder changed. Reopen saved calculations")
	}
	var source tableRunSource
	segments := map[string]tableSegmentStatus{}
	for i := range list.Runs {
		if err = ctx.Err(); err != nil {
			return nil, 503, err
		}
		row := &list.Runs[i]
		if row.SourceID == "" {
			if source.state == "" {
				source = a.tableRunSourceLocked(ctx)
			}
			row.bind(source)
		} else {
			status, ok := segments[row.SourceID]
			if !ok {
				status = service.segmentRunStatusLocked(ctx, row.SourceID, id != "")
				segments[row.SourceID] = status
			}
			service.bindSegmentRunLocked(row, status)
		}
	}
	if id != "" {
		return list.Runs[0], 200, nil
	}
	return list, 200, nil
}

func (service *tableSegments) handleRuns(w http.ResponseWriter, r *http.Request) {
	a := service.app
	live := r.URL.Path == tableLiveRunsRoute
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	select {
	case tableRunSlot <- struct{}{}:
		defer func() { <-tableRunSlot }()
	case <-ctx.Done():
		jsonError(w, 503, ctx.Err())
		return
	}
	var response any
	var status int
	var err error
	switch r.Method {
	case http.MethodGet:
		read := service.readTableRuns
		if live {
			read = service.readLiveRun
		}
		response, status, err = readCalculationSelection(ctx, r.URL.RawQuery, read)
	case http.MethodPost:
		if !live && r.URL.RawQuery == "child=page" {
			control := http.NewResponseController(w)
			if deadline, ok := ctx.Deadline(); ok && control.SetReadDeadline(deadline) == nil {
				defer control.SetReadDeadline(time.Time{})
			}
			response, status, err = service.childPage(ctx, r)
			break
		}
		if r.URL.RawQuery != "" {
			jsonError(w, 400, fmt.Errorf("a calculation save takes no query parameters"))
			return
		}
		media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if parseErr != nil || media != "application/json" {
			jsonError(w, 415, fmt.Errorf("application/json required"))
			return
		}
		if r.ContentLength > tableRunRequestBytes {
			jsonError(w, 413, fmt.Errorf("calculations must fit in 56 MiB"))
			return
		}
		gatewayIndexFolderMu.RLock()
		pin, pinErr := a.pinTableStoreLocked()
		gatewayIndexFolderMu.RUnlock()
		if pinErr != nil {
			jsonError(w, 503, pinErr)
			return
		}
		// The browser sends a Blob with a known length. Avoid growing a
		// second 56 MiB buffer a few kilobytes at a time. Bound chunked
		// clients separately, and do not let a stalled upload hold the slot.
		control := http.NewResponseController(w)
		deadline, _ := ctx.Deadline()
		if control.SetReadDeadline(deadline) == nil {
			defer control.SetReadDeadline(time.Time{})
		}
		reader := http.MaxBytesReader(w, r.Body, tableRunRequestBytes)
		var raw []byte
		var e error
		if r.ContentLength >= 0 {
			raw = make([]byte, int(r.ContentLength))
			if _, e = io.ReadFull(reader, raw); e == nil {
				var extra [1]byte
				if n, tailErr := reader.Read(extra[:]); n != 0 || tailErr != io.EOF {
					e = fmt.Errorf("calculation size differs from Content-Length")
				}
			}
		} else {
			raw, e = io.ReadAll(reader)
		}
		if e != nil {
			var large *http.MaxBytesError
			if errors.As(e, &large) {
				jsonError(w, 413, fmt.Errorf("calculations must fit in 56 MiB"))
			} else {
				jsonError(w, 400, e)
			}
			return
		}
		if ctx.Err() != nil {
			jsonError(w, 408, ctx.Err())
			return
		}
		run, previous, e := parseTableRun(raw)
		if e != nil {
			jsonError(w, 400, e)
			return
		}
		if ctx.Err() != nil {
			jsonError(w, 408, ctx.Err())
			return
		}
		if live {
			response, status, err = service.saveLiveRun(ctx, run, previous, pin)
		} else {
			response, status, err = service.saveTableRun(ctx, run, previous, pin)
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	if err != nil {
		jsonError(w, status, err)
		return
	}
	writeTableRunJSON(w, response)
}

func writeTableRunJSON(w http.ResponseWriter, response any) {
	w.Header().Set("Content-Type", "application/json")
	// Preserve literal <, > and & in the browser's compact JSON fingerprint.
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(response)
}
