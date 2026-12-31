package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"./internal/updateapply"
)

const (
	tableRunsRoute          = "/api/v1/table/calculations"
	tableRunsDirectory      = "calculations"
	tableRunRequestBytes    = 56 << 20
	tableRunDefinitionBytes = 1 << 20
	tableRunMaxFiles        = 128
	tableRunMagic           = "GWTCAL01"
	tableRunSegmentsMagic   = "GWTCAL02"
)

type tableRunSummary struct {
	ID             string          `json:"id"`
	State          string          `json:"state"`
	Message        string          `json:"message,omitempty"`
	From           int64           `json:"from"`
	To             int64           `json:"to"`
	BlockHash      string          `json:"block_hash"`
	SourceID       string          `json:"source_id,omitempty"`
	SourceRevision string          `json:"source_revision"`
	Revision       string          `json:"revision"`
	ValuesHash     string          `json:"values_hash"`
	Bytes          int64           `json:"bytes"`
	Definition     json.RawMessage `json:"definition,omitempty"`
	Values         json.RawMessage `json:"values,omitempty"`
}

// Hash the compact UTF-8 document supplied by the worker, preserving both
// object key order and the original spelling of values. Never decode numbers
// into float64 or run JavaScript from an imported definition.
func compactTableJSON(raw []byte) (json.RawMessage, error) {
	// json.RawMessage already owns this slice. The common worker payload
	// is compact, and copying it again can briefly double its memory.
	quoted := false
	for i := 0; i < len(raw); i++ {
		if quoted && raw[i] == '\\' {
			i++
			continue
		}
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted && raw[i] <= ' ' {
			var buf bytes.Buffer
			buf.Grow(len(raw))
			if err := json.Compact(&buf, raw); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		}
	}
	return raw, nil
}

// Bound the number of names simultaneously held by duplicate-key
// validation. Rows belong in arrays, whose size is already byte-limited.
func checkRunJSON(raw []byte) error {
	var count [129]int
	depth, keys := 0, 0
	quoted := false
	for i := 0; i < len(raw); i++ {
		if quoted && raw[i] == '\\' {
			i++
			continue
		}
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch raw[i] {
		case '{', '[':
			depth++
			if depth >= len(count) {
				return fmt.Errorf("JSON nesting exceeds limit")
			}
			count[depth] = 0
		case '}', ']':
			if depth == 0 {
				return fmt.Errorf("invalid JSON nesting")
			}
			keys -= count[depth]
			depth--
		case ':':
			keys++
			count[depth]++
			if keys > 65536 {
				return fmt.Errorf("too many simultaneous object keys. Use arrays for calculation rows")
			}
		}
	}
	return recipeValidateJSON(raw)
}

func tableRunObject(raw []byte, keys ...string) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, fmt.Errorf("a calculation object is required")
	}
	if len(keys) > 0 {
		if len(keys) != len(object) {
			return nil, fmt.Errorf("expected calculation properties %s", strings.Join(keys, ", "))
		}
		for _, key := range keys {
			if object[key] == nil {
				return nil, fmt.Errorf("missing calculation property %s", key)
			}
		}
	}
	return object, nil
}
func isTableObject(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '{' }
func tableRunString(raw json.RawMessage) (string, error) {
	var value string
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &value) != nil {
		return "", fmt.Errorf("expected a string")
	}
	return value, nil
}
func checkRunDefinition(raw []byte, from int64) error {
	if len(raw) > tableRunDefinitionBytes {
		return fmt.Errorf("calculation definition exceeds 1 MiB")
	}
	o, err := tableRunObject(raw, "format", "runtime", "mode", "name", "recipe")
	if err != nil {
		return err
	}
	format, _ := tableRunString(o["format"])
	runtime, _ := tableRunString(o["runtime"])
	name, _ := tableRunString(o["name"])
	mode, _ := tableRunString(o["mode"])
	if format != "gateway.table-run/1" || runtime != "table-scan/1" {
		return fmt.Errorf("unsupported Table calculation format or runtime")
	}
	switch mode {
	case "state":
		// A state snapshot depends on every preceding spend. This applies to
		// saved runs opened without their row data as well as new requests.
		if from != 0 {
			return fmt.Errorf("a state calculation requires history from Genesis")
		}
	case "fields", "project", "match":
	default:
		return fmt.Errorf("unknown Table calculation mode")
	}
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 80 {
		return fmt.Errorf("enter a calculation name of up to 80 characters")
	}
	if !isTableObject(o["recipe"]) {
		return fmt.Errorf("expected a recipe object")
	}
	return nil
}
func (s tableRunSummary) checkValues() error {
	o, err := tableRunObject(s.Values, "head", "tables", "summary")
	if err != nil {
		return err
	}
	if !isTableObject(o["tables"]) || !isTableObject(o["summary"]) {
		return fmt.Errorf("expected calculation tables and summary objects")
	}
	head, err := tableRunObject(o["head"])
	if err != nil {
		return fmt.Errorf("missing calculation head")
	}
	var through *int64
	hash, _ := tableRunString(head["block_hash"])
	if err = json.Unmarshal(head["height"], &through); err != nil || through == nil || *through != s.To || hash != s.BlockHash {
		return fmt.Errorf("the calculation head does not match its final height and block hash")
	}
	return nil
}
func parseTableRun(raw []byte) (tableRunSummary, string, error) {
	var s tableRunSummary
	if err := checkRunJSON(raw); err != nil {
		return s, "", fmt.Errorf("invalid calculation JSON: %w", err)
	}
	obj, err := tableRunObject(raw)
	if err != nil {
		return s, "", err
	}
	if id, ok := obj["source_id"]; ok {
		s.SourceID, err = tableRunString(id)
		if err != nil || !recipeStoreHashValid(s.SourceID) {
			return s, "", fmt.Errorf("invalid saved long run identifier")
		}
		delete(obj, "source_id")
	}
	if len(obj) != 7 {
		return s, "", fmt.Errorf("unexpected calculation properties")
	}
	previous, err := tableRunString(obj["previous"])
	if err != nil || previous != "" && !recipeStoreHashValid(previous) {
		return s, "", fmt.Errorf("supply the saved calculation revision or an empty string for a new definition")
	}
	s.SourceRevision, _ = tableRunString(obj["source_revision"])
	s.BlockHash, _ = tableRunString(obj["block_hash"])
	if !recipeStoreHashValid(s.SourceRevision) || !recipeStoreHashValid(s.BlockHash) {
		return s, "", fmt.Errorf("invalid Bitcoin data revision or block hash")
	}
	var from, to *int64
	if json.Unmarshal(obj["from"], &from) != nil || json.Unmarshal(obj["to"], &to) != nil || from == nil || to == nil || !tableRunBounds(s.SourceID, *from, *to) {
		return s, "", fmt.Errorf("choose a complete range inside the saved Bitcoin fields")
	}
	s.From, s.To = *from, *to
	s.Definition, err = compactTableJSON(obj["definition"])
	if err != nil {
		return s, "", err
	}
	if err = checkRunDefinition(s.Definition, s.From); err != nil {
		return s, "", err
	}
	s.Values, err = compactTableJSON(obj["values"])
	if err != nil {
		return s, "", err
	}
	if err = s.checkValues(); err != nil {
		return s, "", err
	}
	s.ID, s.ValuesHash = recipeStoreHash(s.Definition), recipeStoreHash(s.Values)
	return s, previous, nil
}

// The header commits to both JSON sections separately. Listing a folder
// streams the values into a digest rather than retaining them all in memory.
type tableRunHeader struct {
	Magic                          [8]byte
	Genesis                        [32]byte
	From, To                       int64
	DefinitionBytes, ValuesBytes   uint32
	ID, Source, Anchor, ValuesHash [32]byte
}

func tableRunBounds(sourceID string, from, to int64) bool {
	if sourceID != "" {
		return tableSegmentRange(from, to)
	}
	return bitcoinFieldBounds(from, to)
}

func (s tableRunSummary) encode() ([]byte, error) {
	h := tableRunHeader{Magic: [8]byte([]byte(tableRunMagic)), From: s.From, To: s.To, DefinitionBytes: uint32(len(s.Definition)), ValuesBytes: uint32(len(s.Values))}
	for _, p := range []struct {
		dst  *[32]byte
		text string
	}{{&h.Genesis, genesisHashDisplay}, {&h.ID, s.ID}, {&h.Source, s.SourceRevision}, {&h.Anchor, s.BlockHash}, {&h.ValuesHash, s.ValuesHash}} {
		n, err := hex.Decode(p.dst[:], []byte(p.text))
		if err != nil || n != 32 {
			return nil, fmt.Errorf("invalid calculation identity")
		}
	}
	// The source plan, when present, and any compact payload digest are
	// covered by the same seal as the original values hash.
	var sourceID []byte
	if s.SourceID != "" {
		if !recipeStoreHashValid(s.SourceID) {
			return nil, fmt.Errorf("invalid long run identifier")
		}
		sourceID, _ = hex.DecodeString(s.SourceID)
		h.Magic = [8]byte([]byte(tableRunSegmentsMagic))
	}
	values := s.Values
	var storedHash []byte
	if packed := s.compactOutputs(); packed != nil {
		values = packed.data
		sum := sha256.Sum256(values)
		storedHash = sum[:]
		h.ValuesBytes = uint32(len(values))
		single, segmented := tableRunOutputMagic, tableRunSegmentOutputMagic
		if packed.withIDs {
			single, segmented = tableRunOutputIDsMagic, tableRunSegmentOutputIDsMagic
		}
		if len(sourceID) > 0 {
			h.Magic = [8]byte([]byte(segmented))
		} else {
			h.Magic = [8]byte([]byte(single))
		}
	}
	size := binary.Size(h) + len(sourceID) + len(storedHash) + sha256.Size + len(s.Definition) + len(values)
	b, err := binary.Append(make([]byte, 0, size), binary.LittleEndian, h)
	if err != nil {
		return nil, err
	}
	b = append(b, sourceID...)
	b = append(b, storedHash...)
	digest := sha256.Sum256(b)
	b = append(b, digest[:]...)
	b = append(b, s.Definition...)
	b = append(b, values...)
	return b, nil
}

func readTableRun(dir, id string, withValues bool) (tableRunSummary, error) {
	var s tableRunSummary
	if !recipeStoreHashValid(id) {
		return s, fmt.Errorf("invalid calculation identifier")
	}
	path := filepath.Join(dir, id+".bin")
	if err := updateapply.CheckPath(path); err != nil {
		return s, err
	}
	f, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer f.Close()
	return readOpenTableRun(f, id, withValues)
}

// The caller has checked the path and owns the open handle. Keep the same
// size, identity, header and content checks for single and catalogue reads.
func readOpenTableRun(f *os.File, id string, withValues bool) (tableRunSummary, error) {
	var s tableRunSummary
	st, err := f.Stat()
	if err != nil {
		return s, err
	}
	if !st.Mode().IsRegular() || st.Size() > tableRunRequestBytes+1024 || st.Size() < 0 {
		return s, fmt.Errorf("invalid saved calculation file size or type")
	}
	return decodeTableRun(f, st.Size(), id, withValues)
}
func decodeTableRun(f io.Reader, size int64, id string, withValues bool) (tableRunSummary, error) {
	var s tableRunSummary
	var err error
	all := sha256.New()
	input := io.TeeReader(io.LimitReader(f, size+1), all)
	var h tableRunHeader
	header := make([]byte, binary.Size(h))
	var seal [32]byte
	damaged := func() (tableRunSummary, error) {
		if _, err := io.Copy(io.Discard, input); err != nil {
			return tableRunSummary{}, err
		}
		return tableRunSummary{ID: id, State: "damaged", Message: "The saved calculation is incomplete or damaged.", Bytes: size, Revision: hex.EncodeToString(all.Sum(nil))}, nil
	}
	if _, err = io.ReadFull(input, header); err != nil {
		return damaged()
	}
	if _, err = binary.Decode(header, binary.LittleEndian, &h); err != nil {
		return damaged()
	}
	magic := string(h.Magic[:])
	withIDs := magic == tableRunOutputIDsMagic || magic == tableRunSegmentOutputIDsMagic
	packed := withIDs || magic == tableRunOutputMagic || magic == tableRunSegmentOutputMagic
	switch magic {
	case tableRunMagic, tableRunOutputMagic, tableRunOutputIDsMagic:
	case tableRunSegmentsMagic, tableRunSegmentOutputMagic, tableRunSegmentOutputIDsMagic:
		var sourceID [32]byte
		if _, err = io.ReadFull(input, sourceID[:]); err != nil {
			return damaged()
		}
		header = append(header, sourceID[:]...)
		s.SourceID = hex.EncodeToString(sourceID[:])
	default:
		return damaged()
	}
	storedHash := h.ValuesHash
	if packed {
		if _, err = io.ReadFull(input, storedHash[:]); err != nil {
			return damaged()
		}
		header = append(header, storedHash[:]...)
	}
	if _, err = io.ReadFull(input, seal[:]); err != nil || sha256.Sum256(header) != seal {
		return damaged()
	}
	if hex.EncodeToString(h.Genesis[:]) != genesisHashDisplay || hex.EncodeToString(h.ID[:]) != id ||
		!tableRunBounds(s.SourceID, h.From, h.To) || h.DefinitionBytes > tableRunDefinitionBytes || h.DefinitionBytes == 0 || h.ValuesBytes == 0 ||
		int64(len(header)+sha256.Size)+int64(h.DefinitionBytes)+int64(h.ValuesBytes) != size {
		return damaged()
	}
	s.Definition = make(json.RawMessage, h.DefinitionBytes)
	if _, err = io.ReadFull(input, s.Definition); err != nil || sha256.Sum256(s.Definition) != h.ID ||
		recipeValidateJSON(s.Definition) != nil || checkRunDefinition(s.Definition, h.From) != nil {
		return damaged()
	}
	s.From, s.To = h.From, h.To
	s.BlockHash = hex.EncodeToString(h.Anchor[:])
	s.SourceRevision = hex.EncodeToString(h.Source[:])
	s.ValuesHash = hex.EncodeToString(h.ValuesHash[:])
	if withValues {
		s.Values = make(json.RawMessage, h.ValuesBytes)
		if _, err = io.ReadFull(input, s.Values); err != nil || sha256.Sum256(s.Values) != storedHash {
			return damaged()
		}
		if packed {
			s.Values = restoreOutputGroups(s.Values, h.From, h.To, withIDs)
			if s.Values == nil || sha256.Sum256(s.Values) != h.ValuesHash {
				return damaged()
			}
		}
		if checkRunJSON(s.Values) != nil || s.checkValues() != nil {
			return damaged()
		}
	} else {
		hash := sha256.New()
		if _, err = io.CopyN(hash, input, int64(h.ValuesBytes)); err != nil || !bytes.Equal(hash.Sum(nil), storedHash[:]) {
			return damaged()
		}
	}
	if n, err := io.Copy(io.Discard, input); err != nil || n != 0 {
		return tableRunSummary{}, fmt.Errorf("saved calculation changed while reading")
	}
	s.ID, s.Bytes, s.Revision = id, size, hex.EncodeToString(all.Sum(nil))
	return s, nil
}

// Read only under the header and index location locks, in that order.
// The browser must independently re-run its calculation before presenting
// user-defined numerical results as verified.
type tableRunSource struct {
	fields                   *bitcoinFieldSet
	revision, state, message string
}

func (a *app) tableRunSourceLocked(ctx context.Context) tableRunSource {
	unavailable := func(message string) tableRunSource { return tableRunSource{state: "unavailable", message: message} }
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return unavailable(err.Error())
	}
	file, rev, n, err := openBitcoinFieldFile(path)
	if err != nil {
		return unavailable(err.Error())
	}
	if file == nil {
		return unavailable("The saved Bitcoin fields are missing.")
	}
	defer file.Close()
	fields, err := loadBitcoinFieldSnapshot(ctx, file, rev, n)
	if err != nil {
		return unavailable("The saved Bitcoin fields could not be verified.")
	}
	state, err := fields.verifyLocked(ctx, a)
	if err != nil {
		return tableRunSource{state: state, message: err.Error()}
	}
	return tableRunSource{fields: fields, revision: rev, state: "ready"}
}
func (s *tableRunSummary) bind(src tableRunSource) {
	if s.State == "damaged" {
		return
	}
	switch {
	case src.state != "ready":
		s.State, s.Message = src.state, src.message
	case src.revision != s.SourceRevision:
		s.State, s.Message = "stale", "The saved Bitcoin data revision changed."
	case s.From < src.fields.meta.From || s.To > src.fields.meta.To:
		s.State, s.Message = "stale", "The calculation range is outside the saved Bitcoin fields."
	default:
		digest := hash256(src.fields.headers[s.To-src.fields.meta.From].Header[:])
		if reverseHex(digest[:]) != s.BlockHash {
			s.State, s.Message = "stale", "The final selected block differs from the saved calculation."
		} else {
			s.State, s.Message = "ready", "The saved calculation and source match. Recalculate before using the results."
		}
	}
	if s.State != "ready" {
		s.Values = nil
	}
}

func (a *app) tableRunDir() (string, error) {
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(path), tableRunsDirectory)
	return dir, updateapply.CheckPath(dir)
}
func listTableRunIDs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".bin")
		if !ok || !recipeStoreHashValid(id) {
			continue
		}
		if len(ids) >= tableRunMaxFiles {
			return nil, fmt.Errorf("more than 128 saved calculations in this profile")
		}
		ids = append(ids, id)
	}
	return ids, nil
}
