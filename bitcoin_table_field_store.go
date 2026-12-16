package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"reflect"

	"./internal/updateapply"
)

const (
	tableFieldDirectory = "table-fields-v1"
	tableBlockHashFile  = "block-hash.bin"
	tableFieldMaxRows   = 4096
	tableFieldMaxBytes  = 1 << 20
)

// The workbook contains formulas and custom functions. This file contains a
// materialized column only. Never accept code to execute or a client-provided
// storage path. The calculation runs in Table and is independently checked
// against the selected header for every height before a column is published.
type tableFieldSpec struct {
	Schema      int    `json:"schema"`
	Network     string `json:"network"`
	Genesis     string `json:"genesis"`
	Scope       string `json:"scope"`
	Field       string `json:"field"`
	Source      string `json:"source"`
	Fingerprint string `json:"fingerprint"`
	Expressions string `json:"expressions"`
	Runtime     string `json:"runtime"`
}

func tableBlockHashSpec() tableFieldSpec {
	// This is the field's dependency fingerprint, not a specific workbook's.
	// The expression fingerprint includes the byte reversal and the complete
	// double-hash call chain. An earlier unbound file must be rebuilt.
	return tableFieldSpec{
		Schema: 1, Network: "mainnet", Genesis: genesisHashDisplay,
		Scope: "blocks", Field: "block_hash",
		Source:      "Block hash = REVERSE_BYTES(HASH256(header_hex))",
		Fingerprint: "5b7c8ff143707f5e3732f12112f293d48d3fd0e611defbcb9e26190d16bbd1ff",
		Expressions: "table-expression-v1", Runtime: "quickjs-wasm-0.32.0/table-js-1",
	}
}

type tableFieldRange struct {
	tableFieldSpec
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

func (d tableFieldRange) valid() bool {
	return d.From >= 0 && d.To >= d.From && d.To <= math.MaxInt32 && d.To-d.From < tableFieldMaxRows
}

type tableHashRow struct {
	Height *int64 `json:"height"`
	Value  string `json:"value"`
}
type tableHashRequest struct {
	From        *int64         `json:"from"`
	To          *int64         `json:"to"`
	Source      string         `json:"source"`
	Fingerprint string         `json:"fingerprint"`
	Previous    *string        `json:"previous"`
	Rows        []tableHashRow `json:"rows"`
}
type tableHashResponse struct {
	tableFieldRange
	State    string         `json:"state"`
	Message  string         `json:"message"`
	Revision string         `json:"revision"`
	Bytes    int            `json:"bytes"`
	Rows     []tableHashRow `json:"rows"`
}

func (in *tableHashRequest) column() (tableFieldRange, []byte, error) {
	d := tableFieldRange{tableFieldSpec: tableBlockHashSpec()}
	if in.From == nil || in.To == nil || in.Previous == nil {
		return d, nil, fmt.Errorf("provide both block heights and the previous revision")
	}
	d.From, d.To = *in.From, *in.To
	if !d.valid() || int64(len(in.Rows)) != d.To-d.From+1 {
		return d, nil, fmt.Errorf("provide one row per height in a continuous range of 1 to %d blocks", tableFieldMaxRows)
	}
	if in.Source != d.Source || in.Fingerprint != d.Fingerprint {
		return d, nil, fmt.Errorf("Block hash formula changed. Use the current Bitcoin field definition")
	}
	values := make([]byte, 0, len(in.Rows)*sha256.Size)
	for i, r := range in.Rows {
		h := d.From + int64(i)
		if r.Height == nil || *r.Height != h {
			return d, nil, fmt.Errorf("expected the original block position %d in ascending order", h)
		}
		if !recipeStoreHashValid(r.Value) {
			return d, nil, fmt.Errorf("expected a lowercase block hash at height %d", h)
		}
		raw, _ := hex.DecodeString(r.Value)
		values = append(values, raw...)
	}
	return d, values, nil
}

// One canonical JSON line describes the column. For a continuous range the
// original height is implicit at From+i. Pack each digest once in display
// order. A checksum covers both the descriptor and the exact payload bytes.
func encodeTableField(d tableFieldRange, values []byte) ([]byte, error) {
	buf, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	buf = append(buf, '\n')
	buf = append(buf, values...)
	sum := sha256.Sum256(buf)
	return append(buf, sum[:]...), nil
}

func decodeTableField(raw []byte, width int) (tableFieldRange, []byte, error) {
	var d tableFieldRange
	if len(raw) < sha256.Size {
		return d, nil, fmt.Errorf("saved field is truncated")
	}
	n := len(raw) - sha256.Size
	sum := sha256.Sum256(raw[:n])
	if !bytes.Equal(sum[:], raw[n:]) {
		return d, nil, fmt.Errorf("saved field failed its checksum")
	}
	desc, values, ok := bytes.Cut(raw[:n], []byte{'\n'})
	if !ok || json.Unmarshal(desc, &d) != nil || !d.valid() || len(values) != int(d.To-d.From+1)*width {
		return d, nil, fmt.Errorf("saved field has an invalid range or incomplete values")
	}
	canonical, err := json.Marshal(d)
	if err != nil || !bytes.Equal(desc, canonical) {
		return d, nil, fmt.Errorf("saved field has an invalid descriptor")
	}
	return d, values, nil
}

// Call with gatewayIndexFolderMu held through publication. Missing removable
// storage or an inaccessible profile must never appear to be an empty index.
func (a *app) tableIndexRoot() (string, error) {
	if a.dataDir == "" {
		return "", fmt.Errorf("missing Gateway profile")
	}
	profile, err := filepath.Abs(a.dataDir)
	if err != nil {
		return "", err
	}
	root, err := gatewayIndexRoot(profile)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("Gateway index folder is unavailable")
	}
	return root, updateapply.CheckPath(root)
}

func (a *app) tableHashPath() (string, error) {
	root, err := a.tableIndexRoot()
	if err != nil {
		return "", err
	}
	namespace, err := tableNamespace(root)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, namespace, tableFieldDirectory, tableBlockHashFile)
	return path, updateapply.CheckPath(path)
}

// Validate every source row. A matching tip alone cannot detect a damaged
// middle header. The standard header checker also needs up to one difficulty
// period before the interval, so read this bounded window once. A shipped
// hash without local header bytes cannot be used as a formula input.
func (a *app) verifyTableHashesLocked(ctx context.Context, d tableFieldRange, values []byte) (string, error) {
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return "unavailable", fmt.Errorf("selected headers unavailable: %w", err)
	}
	defer v.close()
	if d.To >= v.headerCount {
		return "unavailable", fmt.Errorf("local header bytes are missing at height %d", max(d.From, v.headerCount))
	}
	genesis, err := v.at(0)
	if err != nil || genesis.HashDisplay != d.Genesis {
		return "stale", fmt.Errorf("selected headers have a different Genesis block")
	}
	first := max(int64(0), d.From-2016)
	buf := make([]byte, (d.To+1-first)*80)
	if _, err = v.headers.ReadAt(buf, first*80); err != nil {
		return "unavailable", fmt.Errorf("could not read the selected headers: %w", err)
	}
	read := func(h int64) ([]byte, error) {
		if h < first || h > d.To {
			return nil, fmt.Errorf("missing header at height %d", h)
		}
		offset := (h - first) * 80
		return buf[offset : offset+80], nil
	}
	for h := d.From; h <= d.To; h++ {
		if err = ctx.Err(); err != nil {
			return "unavailable", err
		}
		header, _ := read(h)
		hash := hash256(header)
		offset := int(h-d.From) * sha256.Size
		for j, b := range hash {
			if values[offset+sha256.Size-1-j] != b {
				return "stale", fmt.Errorf("Block hash differs from the selected header at height %d", h)
			}
		}
		if err = verifyConnectedHeaderWithReader(read, h, header); err != nil {
			return "unavailable", fmt.Errorf("cannot verify the selected header at height %d: %w", h, err)
		}
	}
	return "ready", nil
}

// The index folder lock fences folder selection and serializes the first
// creation / compare-and-replace across all requests for this local profile.
// Release the locks before sending the response to a potentially slow client.
func (a *app) tableBlockHashes(ctx context.Context, in *tableHashRequest) (tableHashResponse, int, error) {
	out := tableHashResponse{
		tableFieldRange: tableFieldRange{tableFieldSpec: tableBlockHashSpec(), To: -1},
		Rows:            []tableHashRow{},
	}
	var d tableFieldRange
	var values []byte
	var err error
	if in != nil {
		d, values, err = in.column()
		if err != nil {
			return out, 400, err
		}
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	if in != nil {
		gatewayIndexFolderMu.Lock()
		defer gatewayIndexFolderMu.Unlock()
	} else {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	}
	path, err := a.tableHashPath()
	if err != nil {
		return out, 503, err
	}
	raw, err := recipeStoreReadBounded(path, tableFieldMaxBytes)
	switch {
	case err == nil:
		out.Revision = recipeStoreHash(raw)
		out.Bytes = len(raw)
	case errors.Is(err, os.ErrNotExist):
		if in == nil {
			out.State, out.Message = "empty", "No Block hash values saved yet."
			return out, 200, nil
		}
	default:
		return out, 503, fmt.Errorf("cannot read the Block hash index: %w", err)
	}
	if in != nil {
		if *in.Previous != out.Revision {
			return out, 409, fmt.Errorf("the saved Block hash range changed. Reload it before saving")
		}
	} else {
		d, values, err = decodeTableField(raw, sha256.Size)
		if err != nil {
			out.State, out.Message = "damaged", err.Error()
			return out, 200, nil
		}
		if d.tableFieldSpec != out.tableFieldSpec {
			out.State, out.Message = "stale", "The saved field definition, runtime or network has changed."
			return out, 200, nil
		}
	}
	out.tableFieldRange = d
	out.State, err = a.verifyTableHashesLocked(ctx, d, values)
	if err != nil {
		if in != nil {
			return out, 409, err
		}
		out.Message = err.Error()
		return out, 200, nil
	}
	if in != nil {
		buf, err := encodeTableField(d, values)
		if err != nil {
			return out, 500, err
		}
		if err = ctx.Err(); err != nil {
			return out, 409, err
		}
		if !bytes.Equal(buf, raw) {
			pin, err := a.pinTableStoreLocked()
			if err != nil {
				return out, 503, err
			}
			if err = pin.save(ctx, path, buf); err != nil {
				return out, 500, fmt.Errorf("cannot save the Block hash index: %w", err)
			}
			_ = a.refreshSavedSecondaries(ctx, pin, secondarySource{Kind: "hashes", Revision: recipeStoreHash(buf)})
		}
		out.Revision = recipeStoreHash(buf)
		out.Bytes = len(buf)
	}
	out.Message = "Verified against the selected local headers."
	for h := d.From; h <= d.To; h++ {
		height := h
		out.Rows = append(out.Rows, tableHashRow{Height: &height, Value: hex.EncodeToString(values[:sha256.Size])})
		values = values[sha256.Size:]
	}
	return out, 200, nil
}

func (a *app) handleTableBlockHashes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("the saved Block hash field takes no query parameters"))
		return
	}
	var in *tableHashRequest
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			jsonError(w, 415, fmt.Errorf("application/json required"))
			return
		}
		// Reject ambiguous keys such as repeated previous revisions or
		// height/Height aliases before Go can silently take the last value.
		var raw json.RawMessage
		if !boundedIndexRequestBody(w, r, &raw, tableFieldMaxBytes) {
			return
		}
		in = new(tableHashRequest)
		if err := recipeValidateJSON(raw); err != nil {
			jsonError(w, 400, fmt.Errorf("invalid Table request: %w", err))
			return
		}
		if err := recipeCheckJSONShape(raw, reflect.TypeOf(*in), ""); err != nil {
			jsonError(w, 400, fmt.Errorf("invalid Table field or row shape: %w", err))
			return
		}
		if err := json.Unmarshal(raw, in); err != nil {
			jsonError(w, 400, fmt.Errorf("invalid Table request: %w", err))
			return
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	out, status, err := a.tableBlockHashes(r.Context(), in)
	if err != nil {
		jsonError(w, status, err)
		return
	}
	writeJSON(w, out)
}
