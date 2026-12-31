package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"./internal/updateapply"
)

// Private, immutable receipts use the existing segmented calculation format.
// No Live append takes a finite source slot or replaces a saved workbook.
// Bound both the bytes read for a complete catalogue and the definitions
// retained in memory. Values are streamed for lists, never returned in bulk.
const (
	tableLiveMaxRuns        = 4096
	tableLiveMaxDefinitions = 16 << 20
	tableLiveMaxReceipts    = 256 << 20
)

type tableLiveRun struct {
	tableRunSummary
	Live                  bool   `json:"live"`
	CurrentSourceRevision string `json:"current_source_revision,omitempty"`
}

type tableLiveCatalogue struct {
	Sources []tableSegmentStatus `json:"sources"`
	Runs    []tableLiveRun       `json:"runs"`
}

func (p tableStorePin) liveRunsDir() string {
	return filepath.Join(p.segmentsDir(), tableRunsDirectory)
}

func (p tableStorePin) liveRunIDs(ctx context.Context) ([]string, int64, error) {
	dir := p.liveRunsDir()
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, 0, err
	}
	f, err := os.Open(dir)
	if errors.Is(err, os.ErrNotExist) {
		return p.resultIDs(nil, 0, tableLiveMaxRuns)
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	var ids []string
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		files, err := f.ReadDir(128)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		for _, file := range files {
			id, ok := strings.CutSuffix(file.Name(), ".bin")
			if !ok || !recipeStoreHashValid(id) {
				continue
			}
			info, err := file.Info()
			if err != nil {
				return nil, 0, err
			}
			if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > tableRunRequestBytes+1024 ||
				info.Size() > tableLiveMaxReceipts-total || len(ids) >= tableLiveMaxRuns {
				return nil, 0, fmt.Errorf("invalid Live receipt file or catalogue exceeds limits")
			}
			total += info.Size()
			ids = append(ids, id)
		}
	}
	return p.resultIDs(ids, total, tableLiveMaxRuns)
}

func tableLiveDefinition(row tableRunSummary) bool {
	var d struct {
		Mode string `json:"mode"`
	}
	return row.SourceID != "" && json.Unmarshal(row.Definition, &d) == nil && d.Mode == "fields"
}

// A rolling result explicitly binds the field's owner to one height.
// Referencing a window as an input alone does not grant release authority.
func (w *tableLiveWindow) owns(row tableRunSummary) bool {
	var d struct {
		Name string `json:"name"`
	}
	return row.From == row.To && json.Unmarshal(row.Definition, &d) == nil &&
		d.Name == fmt.Sprintf("%s@%d", w.Owner, row.From)
}

// Reject an occupied definition even when a second writer offers identical
// bytes. The caller can explicitly reopen and verify that receipt instead.
func (p tableStorePin) admitLiveRun(ctx context.Context, row tableRunSummary) (int, error) {
	ids, total, err := p.liveRunIDs(ctx)
	if err != nil {
		return 503, err
	}
	if index := sort.SearchStrings(ids, row.ID); index < len(ids) && ids[index] == row.ID {
		return 409, fmt.Errorf("this Live calculation already exists. Reopen the saved result")
	}
	if len(ids) >= tableLiveMaxRuns || total+row.Bytes > tableLiveMaxReceipts {
		return 409, fmt.Errorf("this profile has reached the Live limit of %d results or %d MiB", tableLiveMaxRuns, tableLiveMaxReceipts>>20)
	}
	// All definition bytes are included in the file sizes. In the common
	// case the upper bound alone admits the next result.
	n := len(row.Definition)
	if total+int64(n) > tableLiveMaxDefinitions {
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return 503, err
			}
			old, err := p.openRun(p.liveRunsDir(), id, false)
			if err != nil || old.State == "damaged" {
				return 409, fmt.Errorf("cannot check the size of an existing Live calculation")
			}
			n += len(old.Definition)
			if n > tableLiveMaxDefinitions {
				return 409, fmt.Errorf("this profile has reached the %d MiB Live definition limit", tableLiveMaxDefinitions>>20)
			}
		}
	}
	return 200, nil
}

func (s *tableSegments) saveLiveRun(ctx context.Context, row tableRunSummary, previous string, pin tableStorePin) (any, int, error) {
	if !tableLiveDefinition(row) || previous != "" {
		return nil, 400, fmt.Errorf("supply a new fields calculation with a Live source and empty previous revision")
	}
	data, err := row.encode()
	if err != nil {
		return nil, 500, err
	}
	row.Values = nil
	row.Revision, row.Bytes = recipeStoreHash(data), int64(len(data))
	pin.live = true
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, 503, ctx.Err()
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	if err := pin.check(); err != nil {
		return nil, 503, err
	}
	h, err := pin.readHead(row.SourceID)
	if err != nil {
		return nil, 409, fmt.Errorf("the Live source is missing or damaged")
	}
	if h.Window != nil && !h.Window.owns(row) {
		return nil, 400, fmt.Errorf("a rolling field requires one calculation per block named owner@height")
	}
	if code, err := pin.admitLiveRun(ctx, row); err != nil {
		return nil, code, err
	}
	s.bindSegmentRunLocked(&row, s.progress(ctx, pin, &h))
	if row.State != "ready" {
		return nil, 409, errors.New(row.Message)
	}
	pin.expiring = h.Window != nil && h.rangeColumns()
	if err = pin.saveRun(ctx, pin.liveRunsDir(), row, data, h.Window != nil && !h.rangeColumns()); err != nil {
		return nil, 503, err
	}
	return tableLiveRun{row, true, h.Live}, 200, nil
}

// Recompute only the requested prefix proofs from immutable reference pages.
// The same series ID, ordering, bytes and height boundaries must produce the
// acknowledged revision and end at the fully checked present-day head.
func (h *tableSegmentHead) livePrefixes(ctx context.Context, pin tableStorePin, wanted map[string]int64) error {
	digest := h.liveSeed()
	next := h.Plan.From
	for page := 0; page <= len(h.Pages); page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		refs, err := h.refs(pin, page)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if ref.From != next {
				return errTableSegmentDamage
			}
			next = ref.To + 1
			digest = tableLiveNext(digest, ref)
			if _, ok := wanted[digest]; ok {
				wanted[digest] = ref.To
			}
		}
	}
	if digest != h.Live || next != h.Through+1 {
		return errTableSegmentDamage
	}
	return nil
}

func (s *tableSegments) readLiveRun(ctx context.Context, query string) (any, int, error) {
	return s.readLiveRunMode(ctx, query, true)
}
func (s *tableSegments) readLiveRunMode(ctx context.Context, query string, values bool) (any, int, error) {
	params, err := url.ParseQuery(query)
	if err != nil || len(params) != 2 || len(params["id"]) != 1 || len(params["revision"]) != 1 ||
		!recipeStoreHashValid(params.Get("id")) || !recipeStoreHashValid(params.Get("revision")) {
		return nil, 400, fmt.Errorf("open a Live calculation using its identifier and exact revision")
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, 503, ctx.Err()
	}
	return s.readLiveMode(ctx, params.Get("id"), params.Get("revision"), values)
}

// All Live operations hold the segment slot. A directory scan and result
// validation consume no chain lock until the caller needs current status.
func (s *tableSegments) readLive(ctx context.Context, id, revision string) (any, int, error) {
	return s.readLiveMode(ctx, id, revision, true)
}
func (s *tableSegments) readLiveMode(ctx context.Context, id, revision string, values bool) (any, int, error) {
	gatewayIndexFolderMu.RLock()
	pin, err := s.app.pinTableStoreLocked()
	pin.live = true
	receiptPin := pin
	if err == nil {
		err = receiptPin.pinTransactions()
	}
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return nil, 503, err
	}
	pin.live = true
	ids := []string{id}
	if id == "" {
		ids, _, err = receiptPin.liveRunIDs(ctx)
		if err != nil {
			return nil, 503, err
		}
	}
	out := tableLiveCatalogue{Sources: []tableSegmentStatus{}, Runs: make([]tableLiveRun, 0, len(ids))}
	wanted := make(map[string]map[string]int64)
	var definitions int
	for _, key := range ids {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		row, err := receiptPin.openRun(pin.liveRunsDir(), key, values && id != "")
		if errors.Is(err, os.ErrNotExist) {
			return nil, 404, fmt.Errorf("the Live calculation is missing")
		}
		if err != nil {
			return nil, 503, err
		}
		if id != "" && row.Revision != revision {
			return nil, 409, fmt.Errorf("the Live calculation changed. Reopen the saved result")
		}
		definitions += len(row.Definition)
		if definitions > tableLiveMaxDefinitions {
			return nil, 503, fmt.Errorf("the Live calculation catalogue exceeds the definition limit")
		}
		if !tableLiveDefinition(row) {
			row.State, row.Message, row.Values = "damaged", "The Live calculation is incomplete or invalid.", nil
		} else {
			if wanted[row.SourceID] == nil {
				wanted[row.SourceID] = make(map[string]int64)
			}
			wanted[row.SourceID][row.SourceRevision] = -1
		}
		out.Runs = append(out.Runs, tableLiveRun{row, true, ""})
	}

	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if err := pin.check(); err != nil {
		return nil, 503, err
	}
	var sources []string
	if id == "" {
		sources, err = pin.listHeads()
		if err != nil {
			return nil, 503, err
		}
	} else if out.Runs[0].State != "damaged" {
		sources = []string{out.Runs[0].SourceID}
	}
	statuses := make(map[string]tableSegmentStatus)
	for _, key := range sources {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		h, err := pin.readHead(key)
		var status tableSegmentStatus
		if err != nil {
			status = tableSegmentStatus{ID: key, Live: true, State: "damaged", Fields: []string{}, Through: -1, VerifiedThrough: -1, Message: "The Live source is missing or damaged."}
		} else {
			status = s.progress(ctx, pin, &h)
			if revisions := wanted[key]; status.State == "ready" && len(revisions) > 0 {
				if err = h.livePrefixes(ctx, pin, revisions); err != nil {
					status.State, status.Message = "damaged", err.Error()
				}
			}
		}
		statuses[key] = status
		out.Sources = append(out.Sources, status)
	}
	for i := range out.Runs {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		row := &out.Runs[i]
		status, ok := statuses[row.SourceID]
		if !ok {
			status.State, status.Message = "unavailable", "The Live source is missing."
		}
		current := status.Revision
		if status.State == "ready" {
			through, found := wanted[row.SourceID][row.SourceRevision]
			if !found || through < status.From {
				status.State, status.Message = "stale", "The saved revision is no longer a prefix of the Live source."
			} else {
				status.Revision, status.To = row.SourceRevision, through
			}
		}
		s.bindSegmentRunLocked(&row.tableRunSummary, status)
		if row.State == "ready" {
			row.CurrentSourceRevision = current
		}
	}
	if id != "" {
		return out.Runs[0], 200, nil
	}
	return out, 200, nil
}
