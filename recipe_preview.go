package main

// Preview is a proposal-only host for the installed compiler/interpreter. It
// deliberately has no scheduler, acquisition, generation or publication API.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"sort"
	"time"
)

const recipePreviewDraftBytes = 128 << 10
const recipePreviewBlockBytes = 4 << 20
const recipePreviewRows = 100
const recipePreviewRowBytes = 64 << 10
const recipePreviewOutputBytes = 256 << 10
const recipePreviewEvents = 4096
const recipePreviewWork = 100000
const recipePreviewDuration = 2 * time.Second
const recipePreviewInventoryDuration = 8 * time.Second

var errRecipePreviewMissingBody = errors.New("no supported retained local block body")
var errRecipePreviewBound = errors.New("preview resource limit reached")
var recipePreviewExecutionGate = make(chan struct{}, 1)

type recipePreviewInput struct {
	Kind            string `json:"kind"`
	ID              string `json:"id,omitempty"`
	Height          int64  `json:"height"`
	Label           string `json:"label,omitempty"`
	Hash            string `json:"hash,omitempty"`
	Source          string `json:"source,omitempty"`
	HashSource      string `json:"hash_source,omitempty"`
	SerializedBytes int    `json:"serialized_bytes,omitempty"`
}
type recipePreviewRequest struct {
	Action     string             `json:"action"`
	RecipeJSON string             `json:"recipe_json"`
	Input      recipePreviewInput `json:"input"`
	Count      int                `json:"count,omitempty"`
}
type recipePreviewRow struct {
	Table     string          `json:"table"`
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	ValueJSON string          `json:"value_json"`
}
type recipePreviewStats struct {
	Blocks    int   `json:"blocks"`
	Events    int   `json:"events"`
	Rows      int   `json:"rows"`
	Bytes     int   `json:"bytes"`
	ElapsedMS int64 `json:"elapsed_ms"`
}
type recipePreviewResponse struct {
	missingBody     *recipePreviewInput
	Version         int                  `json:"version"`
	Action          string               `json:"action"`
	Status          string               `json:"status"`
	JSONSHA256      string               `json:"json_sha256,omitempty"`
	SemanticHash    string               `json:"semantic_hash,omitempty"`
	Source          string               `json:"source,omitempty"`
	History         string               `json:"history,omitempty"`
	Storage         string               `json:"storage,omitempty"`
	Diagnostics     []string             `json:"diagnostics"`
	Explanation     string               `json:"explanation"`
	Schema          []recipePreviewTable `json:"schema"`
	Rows            []recipePreviewRow   `json:"rows"`
	Inputs          []recipePreviewInput `json:"inputs"`
	AvailableInputs []recipePreviewInput `json:"available_inputs,omitempty"`
	Stats           recipePreviewStats   `json:"stats"`
	Limits          map[string]int       `json:"limits"`
	Truncated       bool                 `json:"truncated"`
	Scope           string               `json:"scope"`
}

func recipePreviewBase(action string) recipePreviewResponse {
	return recipePreviewResponse{Version: 1, Action: action, Diagnostics: []string{}, Schema: []recipePreviewTable{}, Rows: []recipePreviewRow{}, Inputs: []recipePreviewInput{},
		Scope:  "Private in-memory proposals only; no saved output, coverage, consensus validation or indexing authority.",
		Limits: map[string]int{"draft_bytes": recipePreviewDraftBytes, "blocks": 2, "block_bytes": recipePreviewBlockBytes, "events": recipePreviewEvents, "rows": recipePreviewRows, "row_bytes": recipePreviewRowBytes, "output_bytes": recipePreviewOutputBytes, "response_bytes": 1 << 20, "schema_bytes": recipePreviewDraftBytes, "example_bytes": recipePreviewRowBytes, "intermediate_value_bytes": 8 << 20, "work_per_event": recipePreviewWork, "work_total": 1000000, "concurrent_tests": 1, "timeout_ms": 2000, "inventory_timeout_ms": 8000, "inventory_headers": 1000000}}
}
func (a *app) handleRecipePreview(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("recipe preview is local only"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("preview accepts no query parameters"))
		return
	}
	duration := recipePreviewDuration
	if r.Method == http.MethodGet {
		duration = recipePreviewInventoryDuration
	}
	ctx, cancel := context.WithTimeout(r.Context(), duration)
	defer cancel()
	if r.Method == http.MethodGet {
		result := recipePreviewBase("inventory")
		result.Status = "available"
		result.AvailableInputs, result.Diagnostics = a.recipePreviewInventory(ctx)
		result.Explanation = "Choose local input explicitly, or a labelled bundled Bitcoin sample. Only a bounded retained-body/header inventory is listed; other local header heights may be entered directly. Samples never replace a missing requested height."
		writeJSON(w, result)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, fmt.Errorf("GET or POST required"))
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 6*recipePreviewDraftBytes+4096))
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	if err = recipeValidateJSON(raw); err != nil {
		jsonError(w, 400, err)
		return
	}
	var req recipePreviewRequest
	if err = recipeCheckJSONShape(raw, reflect.TypeOf(req), ""); err != nil {
		jsonError(w, 400, err)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&req); err != nil {
		jsonError(w, 400, err)
		return
	}
	if req.Action != "describe" && req.Action != "test" {
		jsonError(w, 400, fmt.Errorf("action must be describe or test"))
		return
	}
	result := a.recipePreview(ctx, req)
	encoded, err := json.Marshal(result)
	if err != nil {
		jsonError(w, 500, err)
		return
	}
	// Includes duplicated lossless value_json, schema and diagnostics, not just rows.
	if len(encoded) > 1<<20 {
		result.Rows = []recipePreviewRow{}
		result.Schema = []recipePreviewTable{}
		result.Status = "bounded"
		result.Truncated = true
		result.Diagnostics = append(result.Diagnostics, "Preview response exceeded 1 MiB; rows and schema were withheld.")
		encoded, _ = json.Marshal(result)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(encoded)
}

func (a *app) recipePreview(ctx context.Context, req recipePreviewRequest) recipePreviewResponse {
	return recipePreviewWithInput(ctx, req, a.recipePreviewBlock)
}

func recipePreviewWithInput(ctx context.Context, req recipePreviewRequest, readBlock func(context.Context, recipePreviewInput, bool) (blockView, recipePreviewInput, error)) (out recipePreviewResponse) {
	ctx, cancel := context.WithTimeout(ctx, recipePreviewDuration)
	defer cancel()
	started := time.Now()
	out = recipePreviewBase(req.Action)
	defer func() { out.Stats.ElapsedMS = time.Since(started).Milliseconds(); out.Stats.Rows = len(out.Rows) }()
	digest := sha256.Sum256([]byte(req.RecipeJSON))
	out.JSONSHA256 = hex.EncodeToString(digest[:])
	fail := func(status string, err error) {
		out.Status = status
		out.Diagnostics = append(out.Diagnostics, err.Error())
	}
	if err := ctx.Err(); err != nil {
		fail("cancelled", err)
		return
	}
	select {
	case recipePreviewExecutionGate <- struct{}{}:
		defer func() { <-recipePreviewExecutionGate }()
	case <-ctx.Done():
		fail("cancelled", ctx.Err())
		return
	}
	if len(req.RecipeJSON) > recipePreviewDraftBytes {
		fail("bounded", fmt.Errorf("draft exceeds preview's %d-byte admission limit", recipePreviewDraftBytes))
		return
	}
	d, err := parseRecipe([]byte(req.RecipeJSON))
	if err != nil {
		fail("invalid", err)
		return
	}
	if err = ctx.Err(); err != nil {
		fail("cancelled", err)
		return
	}
	p, err := compileRecipe(d)
	if err != nil {
		fail("invalid", err)
		return
	}
	if err = ctx.Err(); err != nil {
		fail("cancelled", err)
		return
	}
	d = p.definition
	out.SemanticHash = p.semanticHash()
	out.Source = d.Source
	out.History = d.History
	out.Storage = d.Storage
	out.Schema = recipePreviewSchema(p)
	out.Explanation = "These columns come from the writes in your draft. Conditional writes may produce different rows. Dynamic shapes or very large schemas may be incomplete under preview limits. Examples are illustrative, not test results. Test an input to see its values."
	if req.Action == "describe" {
		out.Status = "described"
		return
	}
	if req.Count == 0 {
		req.Count = 1
	}
	if req.Count < 1 || req.Count > 2 {
		fail("bounded", fmt.Errorf("preview supports one or two consecutive blocks"))
		return
	}
	if req.Input.Kind != "sample" && req.Input.Kind != "local" {
		fail("invalid", fmt.Errorf("choose an explicit local or sample input"))
		return
	}
	if req.Input.Kind == "sample" {
		height, ok := recipePreviewSampleHeight(req.Input.ID)
		if !ok {
			fail("missing_input", fmt.Errorf("unknown bundled sample"))
			return
		}
		req.Input.Height = height
	}
	if req.Input.Height < 0 || req.Input.Height > int64(1<<53-2) {
		fail("invalid", fmt.Errorf("invalid input height"))
		return
	}
	if d.History == "projection" {
		message := "this recipe needs an authenticated state snapshot; block bytes alone are insufficient"
		if len(d.Dependencies) > 0 {
			dep := d.Dependencies[0]
			message += fmt.Sprintf(" (dependency %q: %s/%s, revision %s)", dep.Name, dep.Instance, dep.Export, dep.Revision)
		}
		fail("snapshot_required", fmt.Errorf("%s", message))
		return
	}
	if len(d.Dependencies) > 0 || len(d.Lookups) > 0 {
		if len(d.Dependencies) > 0 {
			dep := d.Dependencies[0]
			fail("dependency_required", fmt.Errorf("dependency %q requires pinned %s/%s at revision %s; this isolated preview does not admit dependency readers", dep.Name, dep.Instance, dep.Export, dep.Revision))
		} else {
			lookup := d.Lookups[0]
			fail("dependency_required", fmt.Errorf("lookup %q requires %s from provider %q at revision %s; this isolated preview does not admit lookup readers", lookup.Name, lookup.Source, lookup.Provider, lookup.Revision))
		}
		return
	}
	if req.Input.Height < d.Origin {
		fail("before_origin", fmt.Errorf("input height %d precedes declared origin %d", req.Input.Height, d.Origin))
		return
	}
	if d.History == "ordered" && req.Input.Height != d.Origin {
		fail("prefix_required", fmt.Errorf("ordered execution needs the complete prefix from origin %d, or an admitted snapshot; preview will not invent prior state", d.Origin))
		return
	}
	if d.ExecutionProfile == recipeOrderedStreamingProfile {
		fail("unsupported", fmt.Errorf("streaming-v2 builder allocation is outside this narrow preview host; schema remains available"))
		return
	}
	if d.History == "ordered" && d.Storage != recipeTablesStorage {
		fail("unsupported", fmt.Errorf("this native state contract requires its dedicated admitted state adapter; isolated block preview is unavailable"))
		return
	}
	state := &recipePreviewState{values: map[recipeStateKey]recipeOrderedValue{}, work: 1000000, valueBytes: 8 << 20}
	previousHash := ""
	for index := 0; index < req.Count; index++ {
		input := req.Input
		input.Height += int64(index)
		if input.Kind == "sample" {
			input.ID = recipePreviewSampleID(input.Height)
		}
		block, provenance, e := readBlock(ctx, input, d.Source == recipeHeaderSource)
		if e != nil {
			fail("missing_input", e)
			if errors.Is(e, errRecipePreviewMissingBody) {
				out.missingBody = &provenance
			}
			if len(out.Rows) > 0 {
				out.Truncated = true
				out.Explanation = "The requested inputs were not all available. Displayed rows are partial proposals from earlier inputs only."
			}
			if errors.Is(e, errRecipePreviewBound) {
				out.Status = "bounded"
			}
			if ctx.Err() != nil {
				out.Status = "cancelled"
			}
			return
		}
		provenance.SerializedBytes = len(block.verifiedRaw)
		out.Inputs = append(out.Inputs, provenance)
		if d.History == "ordered" && previousHash != "" && block.PreviousBlockHash != previousHash {
			fail("prefix_required", fmt.Errorf("selected local inputs do not form a continuous prefix; nothing was saved"))
			out.Rows = []recipePreviewRow{}
			return
		}
		previousHash = block.Hash
		e = recipePreviewEvaluate(ctx, p, block, state, &out)
		if e != nil {
			fail("evaluation_error", e)
			if errors.Is(e, errRecipePreviewBound) || errors.Is(e, errRecipeStateBudget) || errors.Is(e, context.DeadlineExceeded) {
				out.Status = "bounded"
				out.Truncated = true
			} else {
				out.Rows = []recipePreviewRow{}
			}
			if errors.Is(e, context.Canceled) {
				out.Status = "cancelled"
			}
			out.Explanation = "Evaluation did not complete. Any displayed rows are partial proposals only and must not be treated as a complete result."
			return
		}
		out.Stats.Blocks++
	}
	if d.History == "ordered" {
		keys := make([]recipeStateKey, 0, len(state.values))
		for key := range state.values {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].Table != keys[j].Table {
				return keys[i].Table < keys[j].Table
			}
			return keys[i].Key < keys[j].Key
		})
		for _, key := range keys {
			value, e := recipeOrderedPlainRowValue(state.values[key], map[string]recipeBytes{})
			if e == nil {
				e = recipePreviewAddRow(&out, key.Table, key.Key, value)
			}
			if e != nil {
				fail("bounded", e)
				out.Truncated = true
				return
			}
		}
	}
	out.Status = "ok"
	if len(out.Rows) == 0 {
		out.Status = "empty"
	}
	out.Explanation = "Real compiler/interpreter output for only the explicitly selected input. Ordered table rows are the final private state after this short prefix, starting empty at the declared origin. Nothing was saved or indexed."
	return
}

func recipePreviewAddRow(out *recipePreviewResponse, table, key string, value any) error {
	raw, err := recipePreviewEncode(context.Background(), value)
	if err != nil {
		return err
	}
	if len(out.Rows) >= recipePreviewRows || len(raw) > recipePreviewRowBytes || len(raw) > recipePreviewOutputBytes-out.Stats.Bytes {
		return errRecipePreviewBound
	}
	out.Stats.Bytes += len(raw)
	out.Rows = append(out.Rows, recipePreviewRow{Table: table, Key: key, Value: raw, ValueJSON: string(raw)})
	return nil
}

// This tiny typed state adapter is private to one invocation. It has no path,
// file, generation, checkpoint, commit, snapshot or network capability.
// Size-check before encoding so repeating a large source value cannot build an
// oversized temporary JSON allocation before the response cap is observed.
func recipePreviewValueBudget(ctx context.Context, value any, budgets ...*int) error {
	remaining := recipePreviewRowBytes
	var visit func(reflect.Value, int) error
	spend := func(n int) error {
		if n < 0 || n > remaining {
			return errRecipePreviewBound
		}
		remaining -= n
		return nil
	}
	visit = func(v reflect.Value, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 32 {
			return errRecipePreviewBound
		}
		if err := spend(32); err != nil {
			return err
		}
		if !v.IsValid() {
			return nil
		}
		if v.CanInterface() {
			switch special := v.Interface().(type) {
			case recipeOrderedRowObject:
				return recipeResumeValueBudget(special.value, depth, &remaining)
			case *recipeRevealRecord:
				if special == nil {
					return nil
				}
				return visit(reflect.ValueOf(special.occurrence), depth+1)
			case json.Marshaler:
				return errRecipePreviewBound
			}
		}
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !v.IsNil() {
				return visit(v.Elem(), depth+1)
			}
		case reflect.String:
			return spend(v.Len())
		case reflect.Slice, reflect.Array:
			if v.Type().Elem().Kind() == reflect.Uint8 {
				return spend(v.Len())
			}
			for i := 0; i < v.Len(); i++ {
				if err := visit(v.Index(i), depth+1); err != nil {
					return err
				}
			}
		case reflect.Map:
			iter := v.MapRange()
			for iter.Next() {
				if err := visit(iter.Key(), depth+1); err != nil {
					return err
				}
				if err := visit(iter.Value(), depth+1); err != nil {
					return err
				}
			}
		case reflect.Struct:
			typ := v.Type()
			for i := 0; i < v.NumField(); i++ {
				field := typ.Field(i)
				if field.PkgPath != "" || field.Tag.Get("json") == "-" {
					continue
				}
				if err := spend(len(field.Name)); err != nil {
					return err
				}
				if err := visit(v.Field(i), depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(reflect.ValueOf(value), 0); err != nil {
		return err
	}
	if len(budgets) > 0 {
		used := recipePreviewRowBytes - remaining
		if used > *budgets[0] {
			return errRecipePreviewBound
		}
		*budgets[0] -= used
	}
	return nil
}

type recipePreviewWriter struct{ bytes.Buffer }

func (w *recipePreviewWriter) Write(data []byte) (int, error) {
	if len(data) > recipePreviewRowBytes-w.Len() {
		return 0, errRecipePreviewBound
	}
	return w.Buffer.Write(data)
}
func recipePreviewEncode(ctx context.Context, value any) ([]byte, error) {
	if err := recipePreviewValueBudget(ctx, value); err != nil {
		return nil, err
	}
	var writer recipePreviewWriter
	var err error
	if row, ok := value.(map[string]any); ok {
		err = recipeWriteRowJSON(ctx, &writer, row)
	} else {
		err = recipeWriteJSONValue(ctx, &writer, value)
	}
	if err != nil {
		return nil, err
	}
	return writer.Bytes(), nil
}

type recipePreviewState struct {
	values                              map[recipeStateKey]recipeOrderedValue
	bytes, operations, work, valueBytes int
}

func (s *recipePreviewState) ReadOrdered(ctx context.Context, k recipeStateKey) (recipeOrderedValue, error) {
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	s.operations++
	if s.operations > 4096 {
		return recipeOrderedValue{}, errRecipePreviewBound
	}
	if v, ok := s.values[k]; ok {
		return v, nil
	}
	return recipeOrderedValue{Kind: "missing"}, nil
}
func (s *recipePreviewState) PutOrdered(ctx context.Context, k recipeStateKey, v recipeOrderedValue) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.operations++
	remaining := recipePreviewRowBytes
	if err := recipeResumeValueBudget(v, 0, &remaining); err != nil {
		return errRecipePreviewBound
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, exists := s.values[k]
	if len(raw) > recipePreviewRowBytes || !exists && len(s.values) >= recipePreviewRows || s.operations > 4096 || len(raw) > recipePreviewOutputBytes-s.bytes {
		return errRecipePreviewBound
	}
	// Charge cumulative write bytes, including overwritten values, to bound work.
	s.bytes += len(raw)
	s.values[k] = v
	return nil
}
func (s *recipePreviewState) DeleteOrdered(ctx context.Context, k recipeStateKey) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.operations++
	if s.operations > 4096 {
		return errRecipePreviewBound
	}
	delete(s.values, k)
	return nil
}
func (s *recipePreviewState) AbortOrdered() { s.values = map[recipeStateKey]recipeOrderedValue{} }

func recipePreviewEvaluate(ctx context.Context, p *recipeProgram, block blockView, state *recipePreviewState, out *recipePreviewResponse) error {
	sink := func(row recipeRowProposal) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return recipePreviewAddRow(out, row.Table, row.Key, row.Value)
	}
	if p.ordered == nil {
		stream := newRecipeRowStream(p.definition, sink)
		scalarSink := func(row recipeRowProposal) error {
			raw, err := recipePreviewEncode(ctx, row.Value)
			if err != nil {
				return err
			}
			row.Encoded = raw
			return stream.add(row)
		}
		spool := recipePreviewSpool{ctx: ctx, remaining: &state.work, valueBytes: &state.valueBytes}
		if len(block.Transactions) > recipePreviewEvents-out.Stats.Events {
			return errRecipePreviewBound
		}
		switch p.definition.Source {
		case "bitcoin.transaction":
			out.Stats.Events += len(block.Transactions)
			source, err := recipeTransactionSourceFromBlock(ctx, block)
			if err != nil {
				return err
			}
			return p.evaluateTransactionSourceInto(ctx, block, source, nil, scalarSink, spool)
		case "bitcoin.reveal":
			inventory, err := extractInscriptionOccurrencesContext(ctx, block)
			if err != nil {
				return err
			}
			if len(inventory.Occurrences) > recipePreviewEvents-out.Stats.Events {
				return errRecipePreviewBound
			}
			out.Stats.Events += len(inventory.Occurrences)
			return p.evaluateInscriptionSourceInto(ctx, block, &inventory, nil, scalarSink, spool)
		default:
			return fmt.Errorf("source has no isolated preview adapter")
		}
	}
	var reader recipeOrderedState = recipeOrderedNoState{}
	if p.definition.History == "ordered" {
		reader = state
	}
	stream := newRecipeRowStream(p.definition, sink)
	m := recipeOrderedMachine{ctx: ctx, orderedState: reader, vars: map[string]recipeOrderedValue{}, maxWork: recipePreviewWork, remainingWork: &state.work, remainingValueBytes: &state.valueBytes}
	m.emit = func(table, key string, value recipeOrderedValue) error {
		remaining := recipePreviewRowBytes
		if err := recipeResumeValueBudget(value, 0, &remaining); err != nil {
			return fmt.Errorf("%w: a row exceeds the %d KiB preview budget", errRecipePreviewBound, recipePreviewRowBytes/1024)
		}
		plain, err := recipeOrderedRowValue(value)
		if err != nil {
			return err
		}
		raw, err := recipePreviewEncode(ctx, plain)
		if err != nil {
			return err
		}
		return stream.add(recipeRowProposal{Table: table, Key: key, Value: plain.(map[string]any), Encoded: raw})
	}
	m.source = func(emit func(map[string]recipeOrderedValue) error) error {
		bounded := func(event map[string]recipeOrderedValue) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if out.Stats.Events >= recipePreviewEvents {
				return errRecipePreviewBound
			}
			out.Stats.Events++
			return emit(event)
		}
		switch p.definition.Source {
		case recipeHeaderSource:
			event, err := recipeHeaderSourceFromBlock(ctx, block)
			if err != nil {
				return err
			}
			return bounded(event)
		case recipeBlockSource:
			event, err := recipeBlockSourceEvent(ctx, block)
			if err != nil {
				return err
			}
			return bounded(event)
		case recipeBlockBodySource:
			event, err := recipeBlockBodySourceEvent(ctx, block)
			if err != nil {
				return err
			}
			return bounded(event)
		case recipeBitcoinEventsSource:
			return recipeBitcoinEventsWalk(ctx, block, bounded)
		case "bitcoin.ordered":
			return recipeVerifiedWalk(ctx, block, bounded)
		case "bitcoin.reveal":
			return recipeRevealTablesWalk(ctx, block, bounded)
		default:
			return fmt.Errorf("source has no isolated typed preview adapter")
		}
	}
	return m.exec(p.ordered.Steps, 0)
}

type recipePreviewSpool struct {
	ctx        context.Context
	remaining  *int
	valueBytes *int
}

func (s recipePreviewSpool) rowContext() context.Context               { return s.ctx }
func (s recipePreviewSpool) evaluationBudget() (context.Context, *int) { return s.ctx, s.remaining }
func (s recipePreviewSpool) validateRow(row map[string]any) error {
	_, err := recipePreviewEncode(s.ctx, row)
	return err
}
func (s recipePreviewSpool) validateValue(value any) error {
	return recipePreviewValueBudget(s.ctx, value, s.valueBytes)
}
func (s recipePreviewSpool) rowsEqual(a, b map[string]any) (bool, error) {
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	x, err := recipePreviewEncode(s.ctx, a)
	if err != nil {
		return false, err
	}
	y, err := recipePreviewEncode(s.ctx, b)
	return bytes.Equal(x, y), err
}
