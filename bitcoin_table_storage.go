package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"./internal/updateapply"
)

type bitcoinFieldRequest struct {
	Mode     string   `json:"mode,omitempty"`
	From     *int64   `json:"from"`
	To       *int64   `json:"to"`
	FromHash string   `json:"from_hash,omitempty"`
	ToHash   string   `json:"to_hash,omitempty"`
	Fields   []string `json:"fields"`
	Previous *string  `json:"previous"`
}

// Bound concurrent rebuilds and cold reads independently of browser tabs.
// A checked, immutable projection may be reused only when the digest of all
// bytes on disk is identical. Re-check the selected headers on every read.
var bitcoinFieldReaders = make(chan struct{}, 2)
var bitcoinFieldWriter = make(chan struct{}, 1)
var bitcoinFieldCache struct {
	sync.Mutex
	revision string
	set      *bitcoinFieldSet
}

func (a *app) bitcoinFieldPath() (string, error) {
	first, err := a.tableHashPath()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(first), bitcoinFieldFile)
	return path, updateapply.CheckPath(path)
}

// Use the file content hash as the compare-and-replace revision even when
// the payload cannot be decoded. An I/O error never means "empty".
func openBitcoinFieldFile(path string) (*os.File, string, int, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", 0, nil
	}
	if err != nil {
		return nil, "", 0, err
	}
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 0 || st.Size() > bitcoinFieldMaxBytes {
		file.Close()
		return nil, "", 0, fmt.Errorf("invalid Bitcoin field index size or type")
	}
	digest := sha256.New()
	n, err := io.Copy(digest, io.LimitReader(file, st.Size()+1))
	if err != nil || n != st.Size() {
		file.Close()
		return nil, "", 0, fmt.Errorf("unable to read the complete Bitcoin field index")
	}
	return file, hex.EncodeToString(digest.Sum(nil)), int(n), nil
}

func checkBitcoinFieldRevision(path, previous string) error {
	file, revision, _, err := openBitcoinFieldFile(path)
	if err != nil {
		return err
	}
	if file != nil {
		file.Close()
	}
	if previous != revision {
		return fmt.Errorf("the saved Bitcoin fields changed. Reload before replacing the saved range")
	}
	return nil
}

func loadBitcoinFieldSnapshot(ctx context.Context, file io.ReaderAt, revision string, n int) (*bitcoinFieldSet, error) {
	bitcoinFieldCache.Lock()
	defer bitcoinFieldCache.Unlock()
	if revision == bitcoinFieldCache.revision && bitcoinFieldCache.set != nil {
		return bitcoinFieldCache.set, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw := make([]byte, n)
	if _, err := file.ReadAt(raw, 0); err != nil {
		return nil, err
	}
	if recipeStoreHash(raw) != revision {
		return nil, fmt.Errorf("Bitcoin fields changed during read")
	}
	snapshot, err := decodeBitcoinFields(ctx, raw)
	if err != nil {
		return nil, err
	}
	bitcoinFieldCache.revision, bitcoinFieldCache.set = revision, snapshot
	return snapshot, nil
}

func (a *app) previousBitcoinFields(ctx context.Context, original, previous string) (*bitcoinFieldSet, error) {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return nil, err
	}
	if path != original {
		return nil, fmt.Errorf("the index folder changed")
	}
	file, revision, n, err := openBitcoinFieldFile(path)
	if err != nil {
		return nil, err
	}
	if file != nil {
		defer file.Close()
	}
	if file == nil || revision != previous {
		return nil, fmt.Errorf("the saved Bitcoin fields changed")
	}
	s, err := loadBitcoinFieldSnapshot(ctx, file, revision, n)
	if errors.Is(err, errBitcoinSnapshot) || errors.Is(err, errBitcoinVersion) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (a *app) readBitcoinFields(ctx context.Context, q bitcoinFieldQuery) (bitcoinFieldResult, int, error) {
	out := emptyBitcoinResult()
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return out, 503, err
	}
	file, revision, n, err := openBitcoinFieldFile(path)
	if err != nil {
		return out, 503, err
	}
	if file != nil {
		defer file.Close()
	}
	if q.revision != "" && q.revision != revision {
		return out, 409, fmt.Errorf("Bitcoin fields changed. Reload this range before reading more rows")
	}
	if file == nil {
		return out, 200, nil
	}
	out.Revision, out.Bytes = revision, n
	s, err := loadBitcoinFieldSnapshot(ctx, file, revision, n)
	if err != nil {
		switch {
		case errors.Is(err, errBitcoinSnapshot):
			out.State = "damaged"
		case errors.Is(err, errBitcoinVersion):
			out.State = "stale"
		default:
			return out, 503, err
		}
		out.Message = err.Error()
		return out, 200, nil
	}
	state, err := s.verifyLocked(ctx, a)
	if err != nil {
		out.State, out.Message = state, err.Error()
		return out, 200, nil
	}
	s.summary(&out)
	if err = s.query(q, &out); err != nil {
		return out, 400, err
	}
	return out, 200, nil
}

func (a *app) saveBitcoinFields(ctx context.Context, in *bitcoinFieldRequest) (bitcoinFieldResult, int, error) {
	out := emptyBitcoinResult()
	if in.From == nil || in.To == nil || !bitcoinFieldBounds(*in.From, *in.To) {
		return out, 400, fmt.Errorf("choose 1–512 consecutive nonnegative heights")
	}
	if in.Previous == nil || *in.Previous != "" && !recipeStoreHashValid(*in.Previous) {
		return out, 400, fmt.Errorf("supply the current revision, or an empty string for a new index")
	}
	if in.FromHash != "" && !recipeStoreHashValid(in.FromHash) || in.ToHash != "" && !recipeStoreHashValid(in.ToHash) {
		return out, 400, fmt.Errorf("invalid Timeline marker hash")
	}
	if in.Mode != "" && in.Mode != "replace" && in.Mode != "backfill" {
		return out, 400, fmt.Errorf("unknown Bitcoin fields save mode")
	}
	fields, err := parseBitcoinFields(in.Fields)
	if fields.columnar() {
		return out, 400, fmt.Errorf("select individual columns on Timeline")
	}
	if err != nil {
		return out, 400, err
	}
	// The body sources take their own locks. Never hold the folder or chain
	// lock during acquisition. Repeat both the revision and selected-chain
	// checks inside the final publication boundary.
	select {
	case bitcoinFieldWriter <- struct{}{}:
		defer func() { <-bitcoinFieldWriter }()
	default:
		return out, 409, fmt.Errorf("another Bitcoin field save is in progress. Reload when it has finished")
	}
	gatewayIndexFolderMu.RLock()
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		gatewayIndexFolderMu.RUnlock()
		return out, 503, err
	}
	original, err := a.bitcoinFieldPath()
	if err == nil {
		err = checkBitcoinFieldRevision(original, *in.Previous)
	}
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return out, 409, err
	}
	m := newBitcoinFieldMeta(*in.From, *in.To, fields)
	var s *bitcoinFieldSet
	if in.Mode == "backfill" {
		s, err = a.backfillBitcoinFields(ctx, m, original, *in.Previous)
	} else {
		var saved *bitcoinFieldSet
		if *in.Previous != "" && (fields.has("transactions") || fields.has("block")) {
			saved, err = a.previousBitcoinFields(ctx, original, *in.Previous)
			if err != nil {
				return out, 409, err
			}
		}
		s, err = a.collectBitcoinFields(ctx, m, saved)
	}
	if errors.Is(err, errBitcoinFieldSize) {
		return out, 413, err
	}
	if err != nil {
		return out, 409, err
	}
	buf, err := s.encode()
	if errors.Is(err, errBitcoinFieldSize) {
		return out, 413, err
	}
	if err != nil {
		return out, 500, err
	}
	revision := recipeStoreHash(buf)
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return out, 503, err
	}
	if path != original {
		return out, 409, fmt.Errorf("the index folder changed. Reopen the saved range")
	}
	if err = checkBitcoinFieldRevision(path, *in.Previous); err != nil {
		return out, 409, err
	}
	if _, err = s.verifyLocked(ctx, a); err != nil {
		return out, 409, err
	}
	for _, mark := range []struct {
		slot int
		hash string
	}{{int(m.From - s.meta.From), in.FromHash}, {int(m.To - s.meta.From), in.ToHash}} {
		if mark.hash != "" {
			actual := hash256(s.headers[mark.slot].Header[:])
			if reverseHex(actual[:]) != mark.hash {
				return out, 409, fmt.Errorf("a Timeline marker belongs to another chain. Reset the saved range")
			}
		}
	}
	if err = ctx.Err(); err != nil {
		return out, 409, err
	}
	if revision != *in.Previous {
		if err = pin.save(ctx, path, buf); err != nil {
			return out, 500, fmt.Errorf("cannot save Bitcoin fields: %w", err)
		}
		_ = a.refreshSavedSecondaries(ctx, pin, secondarySource{Kind: "bitcoin", Revision: revision})
	}
	out.Revision, out.Bytes = revision, len(buf)
	s.summary(&out)
	return out, 200, nil
}

func (a *app) handleBitcoinFields(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	var result bitcoinFieldResult
	var status int
	var err error
	switch r.Method {
	case http.MethodGet:
		q, e := parseBitcoinFieldQuery(r.URL.RawQuery)
		if e != nil {
			jsonError(w, 400, e)
			return
		}
		select {
		case bitcoinFieldReaders <- struct{}{}:
			defer func() { <-bitcoinFieldReaders }()
		case <-ctx.Done():
			jsonError(w, 503, ctx.Err())
			return
		}
		result, status, err = a.readBitcoinFields(ctx, q)
	case http.MethodPost:
		if r.URL.RawQuery != "" {
			jsonError(w, 400, fmt.Errorf("a Bitcoin field save takes no query parameters"))
			return
		}
		media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if parseErr != nil || media != "application/json" {
			jsonError(w, 415, fmt.Errorf("application/json required"))
			return
		}
		var raw json.RawMessage
		if !boundedIndexRequestBody(w, r, &raw, 4096) {
			return
		}
		var req bitcoinFieldRequest
		if err = recipeValidateJSON(raw); err == nil {
			err = recipeCheckJSONShape(raw, reflect.TypeOf(req), "")
		}
		if err == nil {
			err = json.Unmarshal(raw, &req)
		}
		if err != nil {
			jsonError(w, 400, fmt.Errorf("invalid Bitcoin field selection: %w", err))
			return
		}
		result, status, err = a.saveBitcoinFields(ctx, &req)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	if err != nil {
		jsonError(w, status, err)
		return
	}
	writeJSON(w, result)
}
