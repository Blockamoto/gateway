package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strings"
	"time"
)

const tableSecondaryRoute = "/api/v1/table/secondary"
const tableLookupsRoute = "/api/v1/table/lookups"

// Reading the list has no request parameters and cannot trigger a build.
// Provide a separate route so read-only clients never send a write command.
func (s *tableSegments) handleLookups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("local management required"))
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		jsonError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET required"))
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("the lookup list takes no parameters"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	// Use the same ordering as source publication when inspecting revisions.
	select {
	case tableRunSlot <- struct{}{}:
		defer func() { <-tableRunSlot }()
	case <-ctx.Done():
		jsonError(w, http.StatusServiceUnavailable, ctx.Err())
		return
	}
	report, err := s.secondaryInventory(ctx)
	if err != nil {
		jsonError(w, http.StatusConflict, err)
		return
	}
	writeTableRunJSON(w, report)
}

type secondaryDescription struct {
	secondaryCoverage
	Source        secondarySource          `json:"source"`
	From          int64                    `json:"from"`
	To            int64                    `json:"to"`
	Fields        map[string][]string      `json:"fields"`
	FieldCoverage map[string][]bitcoinSpan `json:"field_coverage,omitempty"`
	Indexes       []secondaryInfo          `json:"indexes"`
}

func secondaryDescribe(ctx context.Context, pin tableStorePin, src secondarySource, d secondaryData) (secondaryDescription, error) {
	out := secondaryDescription{secondaryCoverage: d.coverage("", ""), Source: src, From: d.From, To: d.To,
		Fields: d.Fields, FieldCoverage: d.FieldCoverage, Indexes: []secondaryInfo{}}
	ids, err := secondaryIndexIDs(pin, src)
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		index, err := loadSecondaryIndex(pin, src, id)
		if err != nil {
			return out, err
		}
		if index.tag == "" {
			continue
		}
		if index.broken {
			// Recover the name only from the original saved fields and the
			// derived file name. Never trust an unreadable manifest.
			for table, fields := range d.Fields {
				for _, field := range fields {
					m := secondaryManifest{Source: src, Table: table, Field: field}
					if m.id() == id {
						index.manifest = m
						break
					}
				}
				if index.manifest.Field != "" {
					break
				}
			}
			if index.manifest.Field == "" {
				continue
			}
		}
		out.Indexes = append(out.Indexes, index.info(src, d))
	}
	return out, nil
}

func (q secondaryRequest) validate() error {
	hasFilter := q.Lower != nil || q.Upper != nil || q.LowerOpen || q.UpperOpen || q.Reverse || q.Cursor != "" || q.Limit != 0 ||
		q.Sort != "" || len(q.Where) > 0 || q.Export
	if q.Action != "filter" && hasFilter || q.Repair && q.Action != "build" ||
		q.Manual && q.Action != "build" && q.Action != "policy" || q.Previous != "" && (q.Action != "build" && q.Action != "remove" && q.Action != "policy" || !recipeStoreHashValid(q.Previous)) {
		return fmt.Errorf("unexpected index options")
	}
	if q.Action == "sources" {
		if q.Source != (secondarySource{}) || q.Table != "" || q.Field != "" {
			return fmt.Errorf("a source list takes no selection")
		}
		return nil
	}
	if !q.Source.valid() {
		return fmt.Errorf("select a saved source at its exact revision")
	}
	if q.Action == "describe" {
		if q.Table != "" || q.Field != "" {
			return fmt.Errorf("describe a source before selecting a field")
		}
		return nil
	}
	if q.Table == "" || q.Field == "" || len(q.Table) > 1024 || len(q.Field) > 1024 {
		return fmt.Errorf("choose a saved field")
	}
	switch q.Action {
	case "filter":
		_, err := q.seek()
		return err
	case "build", "remove", "policy":
		if (q.Action == "remove" || q.Action == "policy" || q.Repair) && q.Previous == "" {
			return fmt.Errorf("refresh the index before changing it")
		}
	default:
		return fmt.Errorf("unknown index action")
	}
	return nil
}

func (s *tableSegments) secondary(ctx context.Context, q secondaryRequest) (any, error) {
	if q.Action == "sources" {
		return s.secondarySources(ctx)
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	if q.Action == "filter" || q.Action == "describe" {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	} else {
		gatewayIndexFolderMu.Lock()
		defer gatewayIndexFolderMu.Unlock()
	}
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return nil, err
	}
	if q.Action == "filter" || q.Action == "describe" {
		if err = pin.pinTransactions(); err != nil {
			return nil, err
		}
	}
	data, err := s.secondaryOpenLocked(ctx, pin, q.Source)
	if err != nil {
		return nil, err
	}
	if q.Action == "describe" {
		return secondaryDescribe(ctx, pin, q.Source, data)
	}
	field := secondaryManifest{Source: q.Source, Table: q.Table, Field: q.Field}
	if !data.allows(q.Table, q.Field) && q.Action != "remove" {
		return nil, fmt.Errorf("the selected field is missing. Check its saved coverage")
	}
	index, err := loadSecondaryIndex(pin, q.Source, field.id())
	if err != nil {
		return nil, err
	}
	if q.Action == "filter" {
		var current *secondaryManifest
		if index.tag != "" {
			switch index.info(q.Source, data).State {
			case "damaged":
				return nil, fmt.Errorf("the index is damaged. Rebuild this lookup")
			case "ready":
				current = &index.manifest
			}
		}
		return q.filter(ctx, pin, data, current)
	}
	if index.tag != q.Previous {
		return nil, fmt.Errorf("another window changed this index. Refresh and review the selection")
	}
	switch q.Action {
	case "remove":
		if index.broken {
			index.manifest = field
		}
		err = index.manifest.drop(ctx, pin)
	case "build":
		field.Manual = q.Manual
		err = field.build(ctx, pin, data, index, q.Repair)
	case "policy":
		if index.broken || index.tag == "" {
			return nil, errSecondaryShard
		}
		if index.manifest.Manual != q.Manual {
			index.manifest.Manual = q.Manual
			err = index.manifest.save(ctx, pin)
		}
	}
	if err != nil {
		return nil, err
	}
	return secondaryDescribe(ctx, pin, q.Source, data)
}

// Local queries are POSTed so values and search cursors are not written to
// browser history. Treat the selected field as data, never a file name or JS.
func (s *tableSegments) handleSecondary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		jsonError(w, 405, fmt.Errorf("POST required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("index parameters belong in the request body"))
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	control := http.NewResponseController(w)
	if deadline, ok := ctx.Deadline(); ok && control.SetReadDeadline(deadline) == nil {
		defer control.SetReadDeadline(time.Time{})
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		jsonError(w, 413, fmt.Errorf("the filter must fit in 1 MiB"))
		return
	}
	var q secondaryRequest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || recipeCheckJSONShape(raw, reflect.TypeOf(q), "") != nil || decoder.Decode(&q) != nil {
		jsonError(w, 400, fmt.Errorf("invalid index request"))
		return
	}
	if err = q.validate(); err != nil {
		jsonError(w, 400, err)
		return
	}
	// Lock order matches calculation saves. Never reserve either slot while
	// waiting on the request body. Primary writers take the folder write lock.
	select {
	case tableRunSlot <- struct{}{}:
		defer func() { <-tableRunSlot }()
	case <-ctx.Done():
		jsonError(w, 503, ctx.Err())
		return
	}
	out, err := s.secondary(ctx, q)
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusRequestTimeout
		}
		if strings.Contains(err.Error(), "insufficient free space") {
			status = http.StatusInsufficientStorage
		}
		jsonError(w, status, err)
		return
	}
	writeTableRunJSON(w, out)
}
