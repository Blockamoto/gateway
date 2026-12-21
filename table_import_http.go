package main

// Local-only access to an already published import. This route accepts
// table identities, never paths, program text, filenames or import commands.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"sort"
	"time"
)

const import079Route = "/api/v1/table/imports"

type import079Query struct {
	Action   string          `json:"action"`
	ID       string          `json:"id"`
	Revision string          `json:"revision"`
	Start    int64           `json:"start"`
	Limit    int             `json:"limit"`
	Key      string          `json:"key,omitempty"`
	Match    *secondaryValue `json:"match,omitempty"`
	Cursor   string          `json:"cursor,omitempty"`
}
type import079Result struct {
	Rows      [][]any `json:"rows"`
	Positions []int64 `json:"positions"`
	More      bool    `json:"more"`
	Cursor    string  `json:"cursor,omitempty"`
	Mode      string  `json:"mode"`
	Total     int64   `json:"total"`
}

func (t import079Table) pageRef(root string, row int64) (import079PageRef, error) {
	empty := import079PageRef{}
	if row < 0 || row >= t.Rows {
		return empty, fmt.Errorf("outside this imported table")
	}
	g := sort.Search(len(t.Groups), func(i int) bool { return t.Groups[i].First+t.Groups[i].Count > row })
	refs, e := t.refs(root, g)
	if e != nil {
		return empty, e
	}
	p := sort.Search(len(refs), func(i int) bool { return refs[i].First+refs[i].Count > row })
	if p >= len(refs) {
		return empty, fmt.Errorf("missing imported page")
	}
	return refs[p], nil
}
func (t import079Table) results(ctx context.Context, pin tableStorePin, q import079Query) (import079Result, error) {
	file := pin.path
	out := import079Result{Total: t.Rows, Rows: [][]any{}, Positions: []int64{}, Mode: "page"}
	if t.ID != q.ID || q.Revision != t.Revision {
		return out, fmt.Errorf("the imported selection changed. Reopen Tables")
	}
	if q.Start < 0 || q.Start > t.Rows || q.Limit < 1 || q.Limit > 100 {
		return out, fmt.Errorf("choose a page of 1–100 rows")
	}
	var rowIDs []int64
	if q.Match != nil {
		if !slices.Contains(t.Keys, q.Key) || q.Start != 0 {
			return out, fmt.Errorf("choose a saved exact lookup")
		}
		src := t.source()
		d := t.secondaryData(file)
		f := secondaryManifest{Source: src, Table: t.Layer, Field: q.Key}
		current, e := loadSecondaryIndex(pin, src, f.id())
		if e != nil {
			return out, e
		}
		if current.tag == "" || current.info(src, d).State != "ready" {
			return out, fmt.Errorf("this imported lookup is unavailable. Check the source in Secondary indexes")
		}
		req := secondaryRequest{Action: "filter", Source: src, Table: t.Layer, Field: q.Key, Lower: q.Match, Upper: q.Match, Cursor: q.Cursor, Limit: q.Limit}
		if e = req.validate(); e != nil {
			return out, e
		}
		result, e := req.filter(ctx, pin, d, &current.manifest)
		if e != nil {
			return out, e
		}
		for _, item := range result.Rows {
			pos, ok := item.Location["import_row"].(int64)
			if !ok || pos < 0 || pos >= t.Rows {
				return out, fmt.Errorf("lookup position unavailable")
			}
			rowIDs = append(rowIDs, pos)
		}
		out.Mode = result.Mode
		out.Total = result.Total
		out.Cursor = result.Next
		out.More = result.Next != ""
	} else {
		if q.Cursor != "" || q.Key != "" {
			return out, fmt.Errorf("unexpected query options")
		}
		for n := q.Start; n < t.Rows && len(rowIDs) < q.Limit; n++ {
			rowIDs = append(rowIDs, n)
		}
		out.More = q.Start+int64(len(rowIDs)) < t.Rows
	}
	var p import079Page
	totalBytes := 0
	for _, n := range rowIDs {
		if e := ctx.Err(); e != nil {
			return out, e
		}
		if n < p.First || n >= p.First+p.Count {
			ref, e := t.pageRef(file, n)
			if e != nil {
				return out, e
			}
			p, e = t.openPage(ctx, file, ref)
			if e != nil {
				return out, e
			}
		}
		line := make([]any, len(t.Columns))
		rowBytes := 0
		for col, values := range p.Values {
			raw := values[n-p.First]
			v, e := import079Cell(raw)
			if e != nil {
				return out, e
			}
			if number, ok := v.(json.Number); ok {
				v = number.String()
			}
			line[col] = v
			rowBytes += len(raw)
		}
		if totalBytes+rowBytes > 2<<20 && len(out.Rows) != 0 {
			if q.Match != nil {
				// Retain a correct continuation cursor for a byte-limited lookup.
				q.Limit = len(out.Rows)
				return t.results(ctx, pin, q)
			}
			out.More = true
			break
		}
		totalBytes += rowBytes
		out.Rows = append(out.Rows, line)
		out.Positions = append(out.Positions, n)
	}
	return out, nil
}
func (s *tableSegments) importQuery(ctx context.Context, q import079Query) (any, error) {
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, e := s.app.pinTableStoreLocked()
	if e != nil {
		return nil, e
	}
	m, e := s.app.importedTablesLocked(ctx, pin.path)
	if e != nil {
		return nil, e
	}
	if q.Action == "list" {
		if m == nil {
			return map[string]any{"present": false}, nil
		}
		if m.Tables == nil {
			m.Tables = []import079Table{}
		}
		for i := range m.Tables {
			m.Tables[i].Groups = nil
		}
		sort.Slice(m.Tables, func(i, k int) bool { return m.Tables[i].Name < m.Tables[k].Name })
		return map[string]any{"present": true, "tables": m.Tables, "height": m.Height, "raw": m.Raw, "notes": m.Notes, "segments": m.Segments}, nil
	}
	if q.Action == "page" && m != nil {
		for _, t := range m.Tables {
			if t.ID == q.ID {
				return t.results(ctx, pin, q)
			}
		}
	}
	return nil, fmt.Errorf("reopen a saved imported table")
}
func (s *tableSegments) handleImportTable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("this is a local Table view"))
		return
	}
	if r.Method != http.MethodPost || r.URL.RawQuery != "" {
		jsonError(w, 405, fmt.Errorf("use a local POST"))
		return
	}
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("send a JSON request"))
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if e != nil {
		jsonError(w, 413, e)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var q import079Query
	if !json.Valid(raw) || dec.Decode(&q) != nil {
		jsonError(w, 400, fmt.Errorf("invalid page selection"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	v, e := s.importQuery(ctx, q)
	if e != nil {
		jsonError(w, 409, e)
		return
	}
	writeJSON(w, v)
}
