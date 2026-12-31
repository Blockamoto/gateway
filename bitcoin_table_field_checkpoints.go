package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	tableFieldPointRoute  = "/api/v1/table/field-checkpoints"
	tableFieldPointFormat = "gateway.table-field-point/1"
	tableFieldWindowSize  = 32768
)

// A calculation receipt is a finished result. A point is a private restart
// cursor, valid only for the exact input, rule graph and contiguous prefix
// that produced it. Never import it as part of a user-supplied workbook.
type fieldPointRequest struct {
	Action   string          `json:"action"`
	SourceID string          `json:"source_id"`
	Revision string          `json:"revision"`
	Rules    string          `json:"rules"`
	Version  string          `json:"version,omitempty"`
	Point    json.RawMessage `json:"point,omitempty"`
}
type fieldPointReply struct {
	Version string          `json:"version"`
	Point   json.RawMessage `json:"point"`
}
type fieldPointReceipt struct {
	ID         string `json:"id"`
	Revision   string `json:"revision"`
	ValuesHash string `json:"values_hash"`
	From       int64  `json:"from"`
	To         int64  `json:"to"`
	BlockHash  string `json:"block_hash"`
}
type fieldPoint struct {
	Format    string              `json:"format"`
	Origin    int64               `json:"origin"`
	End       int64               `json:"end"`
	Field     string              `json:"field"`
	Through   int64               `json:"through"`
	BlockHash string              `json:"block_hash"`
	Previous  string              `json:"previous_hash"`
	Carry     json.RawMessage     `json:"carry"`
	Completed []fieldPointReceipt `json:"completed"`
}

func (q *fieldPointRequest) name() string {
	return recipeStoreHash([]byte(tableFieldPointFormat + "/" + q.SourceID + "/" + q.Revision + "/" + q.Rules))
}
func (q *fieldPointRequest) seal(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(q.name()))
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

// The worker validates the packed exact arithmetic and its own digest. Here
// bind both the complete windows and the unfinished rows to one chain tip.
func (q *fieldPointRequest) parse(data []byte) (fieldPoint, error) {
	var p fieldPoint
	fail := func() (fieldPoint, error) {
		return fieldPoint{}, fmt.Errorf("invalid running field checkpoint or incomplete history")
	}
	if len(data) > tableCheckpointLimit || checkRunJSON(data) != nil {
		return fail()
	}
	if _, err := tableRunObject(data, "format", "origin", "end", "field", "through", "block_hash", "previous_hash", "carry", "completed"); err != nil {
		return fail()
	}
	if json.Unmarshal(data, &p) != nil || p.Format != tableFieldPointFormat || !tableSegmentRange(p.Origin, p.End) ||
		p.Through < p.Origin || p.Through > p.End || strings.TrimSpace(p.Field) == "" || len(p.Field) > 1024 ||
		p.Completed == nil || len(p.Completed) > tableRunMaxFiles || !recipeStoreHashValid(p.BlockHash) || !recipeStoreHashValid(p.Previous) {
		return fail()
	}
	var c struct {
		Format      string          `json:"format"`
		Field       string          `json:"field"`
		Rules       string          `json:"rules"`
		Revision    string          `json:"revision"`
		Fingerprint string          `json:"fingerprint"`
		Origin      *int64          `json:"origin"`
		End         *int64          `json:"end"`
		Through     *int64          `json:"through"`
		BlockHash   string          `json:"block_hash"`
		Previous    string          `json:"previous_hash"`
		Checksum    string          `json:"checksum"`
		Values      json.RawMessage `json:"values"`
		Window      *struct {
			From *int64            `json:"from"`
			To   *int64            `json:"to"`
			Rows []json.RawMessage `json:"rows"`
		} `json:"window"`
	}
	if json.Unmarshal(p.Carry, &c) != nil || c.Format != "gateway.table-field-carry/1" || c.Field != p.Field ||
		c.Rules != q.Rules || c.Revision != q.Revision || c.Origin == nil || *c.Origin != p.Origin || c.End == nil || *c.End != p.End ||
		c.Through == nil || *c.Through != p.Through || c.BlockHash != p.BlockHash || c.Previous != p.Previous ||
		!recipeStoreHashValid(c.Fingerprint) || !recipeStoreHashValid(c.Checksum) || !isTableObject(c.Values) {
		return fail()
	}
	next := p.Origin
	for _, r := range p.Completed {
		if r.From != next || r.To < r.From || r.To > p.Through || r.To-r.From >= tableFieldWindowSize ||
			!recipeStoreHashValid(r.ID) || !recipeStoreHashValid(r.Revision) || !recipeStoreHashValid(r.ValuesHash) || !recipeStoreHashValid(r.BlockHash) {
			return fail()
		}
		next = r.To + 1
	}
	if w := c.Window; w != nil {
		if w.From == nil || w.To == nil || *w.From != next || *w.To < p.Through || *w.To > p.End || *w.To-next >= tableFieldWindowSize ||
			int64(len(w.Rows)) != p.Through-next+1 || len(w.Rows) == 0 {
			return fail()
		}
		var pair []json.RawMessage
		var hash string
		if json.Unmarshal(w.Rows[len(w.Rows)-1], &pair) != nil || len(pair) != 2 || json.Unmarshal(pair[0], &hash) != nil || hash != p.BlockHash {
			return fail()
		}
	} else if next != p.Through+1 || len(p.Completed) == 0 || p.Completed[len(p.Completed)-1].BlockHash != p.BlockHash {
		return fail()
	}
	return p, nil
}

func (s *tableSegments) validatePoint(ctx context.Context, q *fieldPointRequest, p fieldPoint, head *tableSegmentHead, skip int) error {
	if head.Plan.From > p.Origin || head.Through < p.End {
		return fmt.Errorf("the saved input no longer covers this calculation")
	}
	if err := s.checkTip(tableCheckpointTip{Height: &p.Through, BlockHash: p.BlockHash, Previous: p.Previous}, head); err != nil {
		return err
	}
	if skip == len(p.Completed) {
		return nil
	}
	dir, err := s.app.tableRunDir()
	if err != nil {
		return err
	}
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return err
	}
	if err = pin.pinTransactions(); err != nil {
		return err
	}
	// A read verifies every receipt. When a writer extends a checked prefix
	// the immutable receipt references cannot change underneath this version.
	for _, r := range p.Completed[skip:] {
		if err = ctx.Err(); err != nil {
			return err
		}
		item, e := pin.openRun(dir, r.ID, false)
		var d struct {
			Mode string `json:"mode"`
		}
		if e != nil || item.State == "damaged" || item.From != r.From || item.To != r.To || item.BlockHash != r.BlockHash ||
			item.SourceRevision != q.Revision || item.SourceID != q.SourceID || item.Revision != r.Revision || item.ValuesHash != r.ValuesHash ||
			json.Unmarshal(item.Definition, &d) != nil || d.Mode != "fields" {
			return fmt.Errorf("saved field results changed or are missing for blocks %d to %d. Recheck the calculation", r.From, r.To)
		}
	}
	return nil
}

func (s *tableSegments) fieldPoint(ctx context.Context, q *fieldPointRequest, pin tableStorePin) (fieldPointReply, int, error) {
	fail := func(code int, e error) (fieldPointReply, int, error) {
		if tableStorageFull(e) {
			code = http.StatusInsufficientStorage
		}
		return fieldPointReply{}, code, e
	}
	save := q.Action == "save"
	var fresh fieldPoint
	var err error
	if save {
		fresh, err = q.parse(q.Point)
		if err != nil {
			return fail(400, err)
		}
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return fail(503, ctx.Err())
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	if save {
		gatewayIndexFolderMu.Lock()
		defer gatewayIndexFolderMu.Unlock()
	} else {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	}
	if err = pin.check(); err != nil {
		return fail(503, err)
	}
	h, err := pin.readHead(q.SourceID)
	if err != nil || h.Checksum != q.Revision || h.Live != "" || s.status(pin, &h).State != "ready" {
		return fail(409, fmt.Errorf("recheck the original saved range before continuing this calculation"))
	}
	if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
		return fail(409, err)
	}
	dir := filepath.Join(pin.segmentsDir(), "fields")
	path := filepath.Join(dir, q.name()+".checkpoint")
	raw, err := recipeStoreReadBounded(path, tableCheckpointLimit+sha256.Size)
	empty := errors.Is(err, os.ErrNotExist)
	if err != nil && !empty {
		return fail(503, err)
	}
	var response fieldPointReply
	if !empty {
		response.Version = recipeStoreHash(raw)
	}
	if save && response.Version != q.Version {
		return fail(409, fmt.Errorf("another window changed this running total. Reopen it before continuing"))
	}
	if empty && !save {
		return response, 200, nil
	}
	// Seal the exact JSON, including the unfinished values. The key stays in
	// the local index folder. This detects damage, not a malicious local host.
	keyPath := filepath.Join(dir, "local.key")
	key, err := recipeStoreReadBounded(keyPath, 32)
	if errors.Is(err, os.ErrNotExist) && empty {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err == nil {
			err = pin.save(ctx, keyPath, key)
		}
	}
	if err != nil || len(key) != 32 {
		if tableStorageFull(err) {
			return fail(507, err)
		}
		return fail(409, fmt.Errorf("cannot verify the local running total key"))
	}
	var old fieldPoint
	if !empty {
		if len(raw) <= sha256.Size || !hmac.Equal(raw[:sha256.Size], q.seal(key, raw[sha256.Size:])) {
			return fail(409, fmt.Errorf("damaged running field checkpoint. Recalculate from the start"))
		}
		response.Point = raw[sha256.Size:]
		old, err = q.parse(response.Point)
		if err != nil {
			return fail(409, err)
		}
	}
	if !save {
		if err = s.validatePoint(ctx, q, old, &h, 0); err != nil {
			return fail(409, err)
		}
		return response, 200, nil
	}
	if !empty {
		if old.Origin != fresh.Origin || old.End != fresh.End || old.Field != fresh.Field || old.Through > fresh.Through ||
			len(old.Completed) > len(fresh.Completed) || !slices.Equal(old.Completed, fresh.Completed[:len(old.Completed)]) ||
			old.Through == fresh.Through && len(old.Completed) == len(fresh.Completed) && !bytes.Equal(q.Point, response.Point) {
			return fail(409, fmt.Errorf("the running total does not extend its saved history"))
		}
		if err = s.checkTip(tableCheckpointTip{Height: &old.Through, BlockHash: old.BlockHash, Previous: old.Previous}, &h); err != nil {
			return fail(409, err)
		}
	} else if err = checkpointSpace(dir); err != nil {
		return fail(409, err)
	}
	if err = s.validatePoint(ctx, q, fresh, &h, len(old.Completed)); err != nil {
		return fail(409, err)
	}
	raw = append(q.seal(key, q.Point), q.Point...)
	if err = pin.save(ctx, path, raw); err != nil {
		return fail(503, err)
	}
	return fieldPointReply{Version: recipeStoreHash(raw), Point: q.Point}, 200, nil
}

func (s *tableSegments) handleFieldPoint(w http.ResponseWriter, r *http.Request) {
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
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("send JSON"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	gatewayIndexFolderMu.RLock()
	pin, err := s.app.pinTableStoreLocked()
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		jsonError(w, 503, err)
		return
	}
	body := http.MaxBytesReader(w, r.Body, tableCheckpointLimit+4096)
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			jsonError(w, 413, fmt.Errorf("running field checkpoint exceeds 32 MiB"))
			return
		}
		jsonError(w, 400, fmt.Errorf("incomplete running field checkpoint"))
		return
	}
	var q fieldPointRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if checkRunJSON(raw) != nil || dec.Decode(&q) != nil || !recipeStoreHashValid(q.SourceID) || !recipeStoreHashValid(q.Revision) ||
		!recipeStoreHashValid(q.Rules) || q.Version != "" && !recipeStoreHashValid(q.Version) ||
		q.Action != "read" && q.Action != "save" || q.Action == "read" && (q.Version != "" || len(q.Point) > 0) || q.Action == "save" && len(q.Point) == 0 {
		jsonError(w, 400, fmt.Errorf("choose a saved range, revision and running field"))
		return
	}
	response, code, err := s.fieldPoint(ctx, &q, pin)
	if err != nil {
		jsonError(w, code, err)
		return
	}
	writeTableRunJSON(w, response)
}
