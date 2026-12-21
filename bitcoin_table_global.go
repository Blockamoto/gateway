package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

const tableGlobalRoute = "/api/v1/table/global"

// A name on screen is never a source identity. Each binding refers to an
// immutable revision and maps a saved column to a local workbook track.
// Formula matching is performed by the local workbook. Nothing on this path
// executes a receipt, adds a track, advances a source or contacts a peer.
type globalBinding struct {
	Source  secondarySource `json:"source"`
	Table   string          `json:"table"`
	Columns []globalColumn  `json:"columns"`
}
type globalColumn struct {
	Key   string `json:"key"`
	Field string `json:"field"`
}
type globalCondition struct {
	Key   string          `json:"key"`
	Lower *secondaryValue `json:"lower,omitempty"`
	Upper *secondaryValue `json:"upper,omitempty"`
}
type globalRequest struct {
	Group   string            `json:"group"`
	Sources []globalBinding   `json:"sources"`
	Fields  []string          `json:"fields"`
	Focus   string            `json:"focus,omitempty"`
	Where   []globalCondition `json:"where,omitempty"`
	From    *int64            `json:"from,omitempty"`
	To      *int64            `json:"to,omitempty"`
	Offset  int64             `json:"offset"`
	Limit   int               `json:"limit"`
	Order   string            `json:"order"`
}
type globalRow struct {
	Position bitcoinRow `json:"position"`
	Values   bitcoinRow `json:"values"`
}
type globalPage struct {
	Group         string                   `json:"group"`
	Rows          []globalRow              `json:"rows"`
	Total         int64                    `json:"total"`
	Offset        int64                    `json:"offset"`
	Coverage      []bitcoinSpan            `json:"coverage"`
	FieldCoverage map[string][]bitcoinSpan `json:"field_coverage"`
	SearchMode    string                   `json:"search_mode,omitempty"`
	Warnings      []string                 `json:"warnings,omitempty"`
}

func (q globalRequest) bounds() bitcoinSpan {
	r := bitcoinSpan{0, 1<<32 - 1}
	if q.From != nil {
		r.From = *q.From
	}
	if q.To != nil {
		r.To = *q.To
	}
	return r
}

func (q globalRequest) check() error {
	if len(q.Sources) > 512 {
		return fmt.Errorf("more than 512 sources. Narrow the block range and try again")
	}
	r := q.bounds()
	if !slices.Contains([]string{"blocks", "headers", "transactions", "inputs", "outputs", "witnesses", "script"}, q.Group) ||
		r.From < 0 || r.To < r.From || r.To > 1<<32-1 || q.Limit < 1 || q.Limit > 100 || q.Offset < 0 || q.Offset > 1<<53-1 ||
		(q.Order != "" && q.Order != "asc" && q.Order != "desc") || len(q.Fields) > 256 || len(q.Where) > 10 {
		return fmt.Errorf("choose a valid table, block range and page of 1–100 rows")
	}
	valid := func(k string) bool { return k != "" && len(k) <= 2048 && !strings.ContainsRune(k, 0) }
	scope := q.Group
	if scope == "headers" {
		scope = "blocks"
	}
	known := map[string]bool{}
	for _, k := range q.Fields {
		if !valid(k) || known[k] {
			return fmt.Errorf("choose distinct column names")
		}
		known[k] = true
	}
	if q.Focus != "" && !known[q.Focus] {
		return fmt.Errorf("include the chosen field in the projection")
	}
	seen := map[string]bool{}
	for _, c := range q.Where {
		if !valid(c.Key) || seen[c.Key] || c.Lower == nil && c.Upper == nil {
			return fmt.Errorf("choose a field and a typed search value")
		}
		seen[c.Key] = true
		if _, err := (secondaryRequest{Lower: c.Lower, Upper: c.Upper}).seek(); err != nil {
			return err
		}
	}
	pins := map[secondarySource]bool{}
	for _, b := range q.Sources {
		if !b.Source.valid() || pins[b.Source] || len(b.Columns) == 0 || len(b.Columns) > 256 {
			return fmt.Errorf("choose distinct current saved sources")
		}
		pins[b.Source] = true
		table := scope
		if b.Source.Kind != "calculation" && b.Source.Kind != "live-calculation" && b.Source.Kind != "hashes" {
			if scope == "blocks" {
				table = "header"
			} else if scope == "script" {
				table = "operations"
			}
		}
		if b.Table != table || b.Source.Kind == "hashes" && scope != "blocks" {
			return fmt.Errorf("saved table does not match this level")
		}
		keys := map[string]bool{}
		for _, f := range b.Columns {
			if !valid(f.Key) || !valid(f.Field) || keys[f.Key] || len(f.Field) > 1024 {
				return fmt.Errorf("choose distinct saved fields")
			}
			keys[f.Key] = true
			if strings.HasPrefix(f.Key, "position:") {
				if f.Key != "position:"+f.Field || !slices.Contains(secondaryPositions, f.Field) {
					return fmt.Errorf("invalid parent field")
				}
			} else if !strings.HasPrefix(f.Key, scope+".") && !strings.HasPrefix(f.Key, "custom:"+scope+":") {
				return fmt.Errorf("field belongs to another row level")
			}
			if b.Source.Kind != "calculation" && b.Source.Kind != "live-calculation" && f.Key != scope+"."+f.Field && f.Key != "position:"+f.Field {
				return fmt.Errorf("wrong saved field binding")
			}
		}
	}
	return nil
}

func (s *tableSegments) handleGlobal(w http.ResponseWriter, r *http.Request) {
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
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	control := http.NewResponseController(w)
	if until, ok := ctx.Deadline(); ok && control.SetReadDeadline(until) == nil {
		defer control.SetReadDeadline(time.Time{})
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		jsonError(w, 413, fmt.Errorf("table selection must fit in 4 MiB"))
		return
	}
	var q globalRequest
	if r.URL.RawQuery != "" || recipeValidateJSON(raw) != nil || recipeCheckJSONShape(raw, reflect.TypeOf(q), "") != nil || json.Unmarshal(raw, &q) != nil {
		jsonError(w, 400, fmt.Errorf("invalid global table request"))
		return
	}
	if err = q.check(); err != nil {
		jsonError(w, 400, err)
		return
	}
	page, err := s.readGlobal(ctx, q)
	if err != nil {
		status := 409
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			status = 408
		}
		jsonError(w, status, err)
		return
	}
	writeTableRunJSON(w, page)
}

// A canceled page must relinquish both service slots even when a header
// append or folder switch holds a write lock for longer than the request.
func globalReadLock(ctx context.Context, mu *sync.RWMutex) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mu.TryRLock() {
		return nil
	}
	if ctx.Done() == nil {
		mu.RLock()
		return nil
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if mu.TryRLock() {
				return nil
			}
		}
	}
}

func (s *tableSegments) readGlobal(ctx context.Context, q globalRequest) (globalPage, error) {
	out := globalPage{Group: q.Group, Rows: []globalRow{}, Offset: q.Offset, Coverage: []bitcoinSpan{}, FieldCoverage: map[string][]bitcoinSpan{}}
	// Same lock order as secondary filter. A page can never straddle a change
	// to the active chain, index folder, rolling window or calculation receipt.
	select {
	case tableRunSlot <- struct{}{}:
		defer func() { <-tableRunSlot }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	if err := globalReadLock(ctx, &s.app.headerChainMu); err != nil {
		return out, err
	}
	defer s.app.headerChainMu.RUnlock()
	if err := globalReadLock(ctx, &gatewayIndexFolderMu); err != nil {
		return out, err
	}
	defer gatewayIndexFolderMu.RUnlock()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return out, err
	}
	plan := newGlobalPlan(ctx, q, &out, pin)
	if q.Group == "blocks" || q.Group == "headers" {
		data, close, err := s.app.globalHeadersLocked(ctx)
		if err != nil {
			return out, err
		}
		defer close()
		if data.partCount() > 0 {
			b := globalBinding{Table: "header"}
			for _, f := range data.Fields["header"] {
				header := slices.Contains([]string{"version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce"}, f)
				k := "blocks." + f
				if q.Group == "headers" && (f == "height" || f == "block_hash") {
					k = "position:" + f
				} else if header != (q.Group == "headers") {
					continue
				}
				b.Columns = append(b.Columns, globalColumn{k, f})
			}
			if err = plan.include(b, data, nil); err != nil {
				return out, err
			}
		}
	}
	for _, binding := range q.Sources {
		if err = ctx.Err(); err != nil {
			return out, err
		}
		open := func() (secondaryData, error) { return s.secondaryOpenLocked(ctx, pin, binding.Source) }
		data, err := open()
		if err != nil {
			return out, err
		}
		if err = plan.include(binding, data, open); err != nil {
			return out, err
		}
	}
	if err = plan.run(); err != nil {
		return out, err
	}
	if err = pin.check(); err != nil {
		return out, err
	}
	return out, ctx.Err()
}
