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
	"path/filepath"
	"time"
)

// Serializing only calculation handlers bounds memory even if several tabs
// try to publish large workbooks. Source readers have their own admission.
var tableRunSlot = make(chan struct{}, 1)

type tableRunList struct {
	Runs []tableRunSummary `json:"runs"`
}

func (a *app) saveTableRun(ctx context.Context, s tableRunSummary, previous string, pin tableStorePin) (tableRunSummary, int, error) {
	data, err := s.encode()
	if err != nil {
		return s, 500, err
	}
	s.Values = nil
	s.Revision, s.Bytes = recipeStoreHash(data), int64(len(data))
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
	old, err := readTableRun(dir, s.ID, false)
	if errors.Is(err, os.ErrNotExist) {
		ids, e := listTableRunIDs(dir)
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
	s.bind(a.tableRunSourceLocked(ctx))
	if s.State != "ready" {
		return s, 409, fmt.Errorf("cannot save this calculation: %s", s.Message)
	}
	if err = ctx.Err(); err != nil {
		return s, 409, err
	}
	if s.Revision != old.Revision {
		if err = pin.save(ctx, filepath.Join(dir, s.ID+".bin"), data); err != nil {
			return s, 500, fmt.Errorf("cannot save calculation: %w", err)
		}
	}
	return s, 200, nil
}

func (a *app) readTableRuns(ctx context.Context, query string) (any, int, error) {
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
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return nil, 503, err
	}
	ids := []string{id}
	if id == "" {
		ids, err = listTableRunIDs(dir)
		if err != nil {
			return nil, 503, err
		}
	}
	list := tableRunList{Runs: make([]tableRunSummary, 0, len(ids))}
	for _, key := range ids {
		if err = ctx.Err(); err != nil {
			return nil, 503, err
		}
		row, e := readTableRun(dir, key, id != "")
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
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	current, err := a.tableRunDir()
	if err != nil || dir != current {
		return nil, 503, fmt.Errorf("the index folder changed. Reopen saved calculations")
	}
	source := a.tableRunSourceLocked(ctx)
	for i := range list.Runs {
		list.Runs[i].bind(source)
	}
	if id != "" {
		return list.Runs[0], 200, nil
	}
	return list, 200, nil
}

func (a *app) handleTableRuns(w http.ResponseWriter, r *http.Request) {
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
		response, status, err = a.readTableRuns(ctx, r.URL.RawQuery)
	case http.MethodPost:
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
		response, status, err = a.saveTableRun(ctx, run, previous, pin)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	if err != nil {
		jsonError(w, status, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// Preserve literal <, > and & in the browser's compact JSON fingerprint.
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(response)
}
