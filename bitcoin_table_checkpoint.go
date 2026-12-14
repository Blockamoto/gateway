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
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"./internal/updateapply"
)

const (
	tableCheckpointRoute  = "/api/v1/table/checkpoints"
	tableCheckpointFormat = "gateway.table-state-checkpoint/1"
	tableCheckpointLimit  = 32 << 20
	tableCheckpointPrefix = 65 // SHA-256 hex digest, then LF
)

// A restart image is never a saved result. It is private to the selected
// source, its exact revision, and the worker's canonical rule fingerprint.
// The worker checks the full image before making restored state accessible.
type tableCheckpointKey struct {
	source, revision, rules string
}

type tableCheckpointInfo struct {
	State    string          `json:"state"`
	Version  string          `json:"version"`
	Checksum string          `json:"checksum,omitempty"`
	Head     json.RawMessage `json:"head,omitempty"`
	Bytes    int             `json:"bytes,omitempty"`
}

type tableCheckpointTip struct {
	Height    *int64 `json:"height"`
	BlockHash string `json:"block_hash"`
	Previous  string `json:"previous_hash"`
	Rules     string `json:"recipe_revision"`
}

func (k tableCheckpointKey) name() string {
	return recipeStoreHash([]byte(tableCheckpointFormat + "/" + k.source + "/" + k.revision + "/" + k.rules))
}

func (k tableCheckpointKey) seal(checksum string) string {
	return recipeStoreHash([]byte(k.name() + "/" + checksum))
}

func parseCheckpointQuery(raw string, save bool) (tableCheckpointKey, string, string, error) {
	q, err := url.ParseQuery(raw)
	var bad = fmt.Errorf("select one saved source, revision and state recipe")
	if err != nil {
		return tableCheckpointKey{}, "", "", bad
	}
	key := tableCheckpointKey{q.Get("source_id"), q.Get("source_revision"), q.Get("recipe")}
	if !recipeStoreHashValid(key.source) || !recipeStoreHashValid(key.revision) || !recipeStoreHashValid(key.rules) {
		return key, "", "", bad
	}
	for name, vals := range q {
		if len(vals) != 1 {
			return key, "", "", bad
		}
		switch name {
		case "source_id", "source_revision", "recipe":
		case "previous", "checksum":
			if !save {
				return key, "", "", bad
			}
		case "version":
			if save || !recipeStoreHashValid(vals[0]) {
				return key, "", "", bad
			}
		default:
			return key, "", "", bad
		}
	}
	if save {
		prev, checksum := q.Get("previous"), q.Get("checksum")
		if (prev != "none" && !recipeStoreHashValid(prev)) || !recipeStoreHashValid(checksum) {
			return key, "", "", fmt.Errorf("provide the previous checkpoint version and the new checksum")
		}
		return key, prev, checksum, nil
	}
	return key, q.Get("version"), "", nil
}

func (k tableCheckpointKey) decode(data []byte) (tableCheckpointInfo, tableCheckpointTip, error) {
	var tip tableCheckpointTip
	var info tableCheckpointInfo
	bad := fmt.Errorf("invalid or incompatible state checkpoint")
	meta, rows, ok := bytes.Cut(data, []byte{'\n'})
	var first struct {
		Format   string          `json:"format"`
		Revision string          `json:"revision"`
		Head     json.RawMessage `json:"head"`
	}
	if !ok || len(meta) > 4096 || len(rows) < 3 || rows[len(rows)-1] != '\n' ||
		recipeValidateJSON(meta) != nil || json.Unmarshal(meta, &first) != nil || first.Format != tableCheckpointFormat ||
		first.Revision != k.revision || json.Unmarshal(first.Head, &tip) != nil || tip.Rules != k.rules ||
		tip.Height == nil || *tip.Height < 0 || !recipeStoreHashValid(tip.BlockHash) || !recipeStoreHashValid(tip.Previous) {
		return info, tip, bad
	}
	// Limit the parser's working set to one line. The worker owns the typed
	// tables and undo log schema. This layer never evaluates a recipe.
	for len(rows) > 0 {
		var row []byte
		row, rows, _ = bytes.Cut(rows, []byte{'\n'})
		if len(row) < 2 || row[0] != '[' || !json.Valid(row) {
			return info, tip, bad
		}
	}
	return tableCheckpointInfo{State: "ready", Head: first.Head, Bytes: len(data), Checksum: recipeStoreHash(data)}, tip, nil
}

func (s *tableSegments) checkTip(tip tableCheckpointTip, h *tableSegmentHead) error {
	if *tip.Height > h.Plan.To {
		return fmt.Errorf("checkpoint is outside the selected range")
	}
	cur, err := s.app.blockHashTargetLocked(*tip.Height)
	if err != nil || !cur.LocalHeader || cur.HashDisplay != tip.BlockHash {
		return fmt.Errorf("checkpoint block is missing or has changed")
	}
	if *tip.Height == 0 {
		if tip.Previous != strings.Repeat("0", 64) {
			return fmt.Errorf("invalid Genesis parent")
		}
	} else {
		prev, err := s.app.blockHashTargetLocked(*tip.Height - 1)
		if err != nil || !prev.LocalHeader || prev.HashDisplay != tip.Previous {
			return fmt.Errorf("checkpoint parent is missing or has changed")
		}
	}
	return nil
}

func checkpointSpace(dir string) error {
	if err := updateapply.CheckPath(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	count := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".checkpoint") {
			count++
		}
	}
	if count >= tableRunMaxFiles {
		return fmt.Errorf("this profile already has %d restart points", tableRunMaxFiles)
	}
	return nil
}

// Take the same slot as the range reader, then lock the header selection
// and index folder in this order. No HTTP reads or writes hold these locks.
func (s *tableSegments) checkpoint(ctx context.Context, key tableCheckpointKey, want string, pin tableStorePin, image []byte, fresh tableCheckpointInfo, tip tableCheckpointTip) (tableCheckpointInfo, []byte, int, error) {
	var info tableCheckpointInfo
	fail := func(code int, err error) (tableCheckpointInfo, []byte, int, error) {
		return tableCheckpointInfo{}, nil, code, err
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return fail(503, ctx.Err())
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	if image != nil {
		gatewayIndexFolderMu.Lock()
		defer gatewayIndexFolderMu.Unlock()
	} else {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	}
	if err := pin.check(); err != nil {
		return fail(503, err)
	}
	h, err := pin.readHead(key.source)
	if err != nil || h.Checksum != key.revision || h.Plan.From != 0 {
		return fail(409, fmt.Errorf("use the same saved source starting at Genesis"))
	}
	if status := s.status(pin, &h); status.State != "ready" {
		return fail(409, fmt.Errorf("recheck the saved range before using a restart point. %s", status.Message))
	}
	if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
		return fail(409, err)
	}
	dir := filepath.Join(pin.segmentsDir(), "checkpoints")
	path := filepath.Join(dir, key.name()+".checkpoint")
	raw, err := recipeStoreReadBounded(path, tableCheckpointLimit+tableCheckpointPrefix)
	var current tableCheckpointTip
	var body []byte
	if errors.Is(err, os.ErrNotExist) {
		info.State, info.Version = "none", "none"
	} else if err != nil {
		return fail(503, err)
	} else {
		version := recipeStoreHash(raw)
		info.State = "damaged"
		if len(raw) > tableCheckpointPrefix && raw[tableCheckpointPrefix-1] == '\n' {
			body = raw[tableCheckpointPrefix:]
			found, head, e := key.decode(body)
			if e == nil && string(raw[:tableCheckpointPrefix-1]) == key.seal(found.Checksum) {
				if e = s.checkTip(head, &h); e != nil {
					return fail(409, e)
				}
				info, current = found, head
			}
		}
		info.Version = version
	}
	if want != "" && want != info.Version {
		return fail(409, fmt.Errorf("another window changed this restart point. Check again"))
	}
	if image == nil {
		if want == "" {
			return info, nil, 200, nil
		}
		if info.State != "ready" {
			return fail(409, fmt.Errorf("no intact checkpoint to reopen. Recalculate from Genesis"))
		}
		return info, body, 200, nil
	}
	if err = s.checkTip(tip, &h); err != nil {
		return fail(409, err)
	}
	if current.Height != nil {
		if *current.Height > *tip.Height {
			return fail(409, fmt.Errorf("a later restart point is already saved at block %d", *current.Height))
		}
		if *current.Height == *tip.Height {
			if info.Checksum != fresh.Checksum {
				return fail(409, fmt.Errorf("the same rules produced different restart data at block %d", *current.Height))
			}
			return info, nil, 200, nil
		}
	}
	if info.State == "none" {
		if err = checkpointSpace(dir); err != nil {
			return fail(409, err)
		}
	}
	// The slot remains held through atomic publication, including the
	// compare above. An interrupted save cannot destroy the previous image.
	raw = append([]byte(key.seal(fresh.Checksum)+"\n"), image...)
	if err = pin.save(ctx, path, raw); err != nil {
		return fail(503, err)
	}
	fresh.Version = recipeStoreHash(raw)
	return fresh, nil, 200, nil
}

func (s *tableSegments) handleCheckpoint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	save := r.Method == http.MethodPost
	if !save && r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	key, want, checksum, err := parseCheckpointQuery(r.URL.RawQuery, save)
	if err != nil {
		jsonError(w, 400, err)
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
	var image []byte
	var fresh tableCheckpointInfo
	var tip tableCheckpointTip
	if save {
		if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/octet-stream" {
			jsonError(w, 415, fmt.Errorf("send checkpoint bytes as application/octet-stream"))
			return
		}
		if r.ContentLength > tableCheckpointLimit {
			jsonError(w, 413, fmt.Errorf("checkpoint exceeds 32 MiB"))
			return
		}
		limited := http.MaxBytesReader(w, r.Body, tableCheckpointLimit)
		defer limited.Close()
		image, err = io.ReadAll(limited)
		if err != nil {
			var size *http.MaxBytesError
			if errors.As(err, &size) {
				jsonError(w, 413, fmt.Errorf("checkpoint exceeds 32 MiB"))
				return
			}
			jsonError(w, 400, fmt.Errorf("incomplete checkpoint upload"))
			return
		}
		fresh, tip, err = key.decode(image)
		if err != nil || fresh.Checksum != checksum {
			jsonError(w, 400, fmt.Errorf("state checkpoint format, source, rules or checksum differ"))
			return
		}
	}
	info, body, code, err := s.checkpoint(ctx, key, want, pin, image, fresh, tip)
	if err != nil {
		jsonError(w, code, err)
		return
	}
	if body != nil {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=state.checkpoint")
		w.Write(body)
		return
	}
	writeJSON(w, info)
}
