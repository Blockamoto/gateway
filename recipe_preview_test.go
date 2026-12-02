package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func recipePreviewTestApp(t *testing.T) *app {
	t.Helper()
	root := t.TempDir()
	return &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin")}
}
func recipePreviewOutputsJSON(t *testing.T) []byte {
	t.Helper()
	raw, err := recipeAIExampleSources.ReadFile("recipes/builtins/output-values.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func recipePreviewTestRequest(raw string) recipePreviewRequest {
	return recipePreviewRequest{Action: "test", RecipeJSON: raw, Input: recipePreviewInput{Kind: "sample", ID: "bitcoin-mainnet-genesis"}, Count: 1}
}
func recipePreviewDocument(t *testing.T, p *recipeProgram) string {
	t.Helper()
	raw, err := recipeMarshalDocument(p.definition)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func recipePreviewFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			files[path] = "directory"
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[path] = fmt.Sprintf("%x/%d/%d", sha256.Sum256(raw), info.Mode(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRecipePreviewVerifiedSamplesAndRealInterpreter(t *testing.T) {
	a := recipePreviewTestApp(t)
	before := recipePreviewFiles(t, a.dataDir)
	for _, source := range []string{"bitcoin.ordered", "bitcoin.events"} {
		raw := strings.Replace(string(recipePreviewOutputsJSON(t)), `"bitcoin.ordered"`, fmt.Sprintf("%q", source), 1)
		req := recipePreviewTestRequest(raw)
		req.Count = 2
		out := a.recipePreview(context.Background(), req)
		if out.Status != "ok" || len(out.Rows) != 2 || out.Stats.Blocks != 2 || len(out.Inputs) != 2 {
			t.Fatalf("%s %+v", source, out)
		}
		if !strings.Contains(out.Rows[0].ValueJSON, `5000000000`) || out.Inputs[0].Hash != genesisHashDisplay || out.Inputs[0].Source != "bundled_sample" {
			t.Fatal(out)
		}
	}
	for _, tc := range []struct {
		height int64
		want   []byte
	}{{0, testGenesisBlockPayload(t)}, {1, mainnetBlockOne(t)}} {
		raw, err := recipePreviewSample(tc.height)
		if err != nil || !bytes.Equal(raw, tc.want) {
			t.Fatal("bundled bytes differ from independently tested parser fixture", tc.height, err)
		}
	}
	if after := recipePreviewFiles(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("preview modified profile", before, after)
	}
}

func TestRecipePreviewScalarManualExactJSONAndEmpty(t *testing.T) {
	a := recipePreviewTestApp(t)
	raw := strings.Replace(string(recipeHelpTransactions), `"height":{"field":["height"]}`, `"height":{"literal":18446744073709551615}`, 1)
	req := recipePreviewTestRequest(" \n" + raw + "\n")
	out := a.recipePreview(context.Background(), req)
	if out.Status != "ok" || len(out.Rows) != 1 || !strings.Contains(out.Rows[0].ValueJSON, "18446744073709551615") {
		t.Fatalf("lossless manual output %+v", out)
	}
	if out.JSONSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(req.RecipeJSON))) {
		t.Fatal("exact JSON identity lost")
	}
	req.Action = "describe"
	out = a.recipePreview(context.Background(), req)
	if out.Status != "described" || len(out.Rows) != 0 || len(out.Schema) != 1 || len(out.Schema[0].Columns) != 2 || !strings.Contains(out.Schema[0].ExampleJSON, "18446744073709551615") {
		t.Fatalf("schema/literal %+v", out)
	}
	out = a.recipePreview(context.Background(), recipePreviewTestRequest(registryRecipe))
	if out.Status != "empty" || out.Stats.Blocks != 1 || len(out.Rows) != 0 || out.Stats.Events != 0 {
		t.Fatalf("valid empty result %+v", out)
	}
}

func TestRecipePreviewContractsAndLocalHeaderOnly(t *testing.T) {
	a := recipePreviewTestApp(t)
	for _, tc := range []struct {
		raw    []byte
		status string
	}{
		{builtinAddressStateJSON, "snapshot_required"},
		{builtinSatRangesJSON, "unsupported"},
	} {
		out := a.recipePreview(context.Background(), recipePreviewTestRequest(string(tc.raw)))
		if out.Status != tc.status {
			t.Fatalf("contract status %s: %+v", tc.status, out)
		}
	}
	d := recipeLookupTestDefinition(t)
	raw, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	if out := a.recipePreview(context.Background(), recipePreviewTestRequest(string(raw))); out.Status != "dependency_required" {
		t.Fatal(out)
	}
	d, err = parseRecipe(recipePreviewOutputsJSON(t))
	if err != nil {
		t.Fatal(err)
	}
	d.ExecutionProfile = recipeOrderedStreamingProfile
	raw, err = recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	if out := a.recipePreview(context.Background(), recipePreviewTestRequest(string(raw))); out.Status != "unsupported" {
		t.Fatal(out)
	}
	genesis, _ := recipePreviewSample(0)
	one, _ := recipePreviewSample(1)
	if err = os.MkdirAll(filepath.Dir(a.headersPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.headersPath, append(append([]byte{}, genesis[:80]...), one[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	before := recipePreviewFiles(t, a.dataDir)
	req := recipePreviewTestRequest(string(builtinHeaderJSON))
	req.Input = recipePreviewInput{Kind: "local", Height: 1}
	out := a.recipePreview(context.Background(), req)
	if out.Status != "ok" || len(out.Rows) != 1 || out.Inputs[0].Source != "local_selected_header" || !strings.Contains(out.Rows[0].ValueJSON, `"height":1`) {
		t.Fatal(out)
	}
	inputs, _ := a.recipePreviewInventory(context.Background())
	found := false
	for _, input := range inputs {
		if input.Kind == "local" && input.Height == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("header-only profile missing inventory", inputs)
	}
	if after := recipePreviewFiles(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("header-only preview changed profile")
	}
	for _, raw := range [][]byte{builtinRawBlockJSON, builtinBlockHeightJSON} {
		out = a.recipePreview(context.Background(), recipePreviewTestRequest(string(raw)))
		if out.Status != "ok" || len(out.Rows) != 1 {
			t.Fatal(out)
		}
	}
}

func TestRecipePreviewSchemaUsesActualSourceContract(t *testing.T) {
	a := recipePreviewTestApp(t)
	scalar := `{"gateway":{"recipe":{"version":1,"id":"schema-reveal","name":"Schema reveal","source":"bitcoin.reveal","origin":0,"history":"sparse","dependencies":[],"tables":[{"name":"rows","key":"ref"}],"steps":[{"op":"write","table":"rows","row":{"ref":{"field":["ref"]},"height":{"field":["height"]},"content_type":{"field":["content_type"]}}}]}}}`
	p := recipeRevealTablesTestProgram(t, "schema-typed-reveal", 0)
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{{Op: "put", Table: p.definition.Tables[0].Name, Key: roField("ref"), Expr: recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"height": roField("height"), "content_type": roField("content_type")}}}}}}}
	var err error
	p.definition.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ raw, height, mime string }{{scalar, "integer", "text"}, {recipePreviewDocument(t, p), "uint", "bytes"}} {
		req := recipePreviewTestRequest(tc.raw)
		req.Action = "describe"
		out := a.recipePreview(context.Background(), req)
		if out.Status != "described" {
			t.Fatal(out)
		}
		fields := map[string]string{}
		for _, column := range out.Schema[0].Columns {
			fields[column.Name] = column.Type
		}
		if fields["height"] != tc.height || fields["content_type"] != tc.mime {
			t.Fatal("source contract type confused", fields, tc)
		}
	}
}

func TestRecipePreviewRetainedProfileReadOnly(t *testing.T) {
	root := os.Getenv("GATEWAY_PREVIEW_READONLY_PROFILE")
	if root == "" {
		t.Skip("optional explicit read-only preserved-profile integration")
	}
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin")}
	ctx, cancel := context.WithTimeout(context.Background(), recipePreviewInventoryDuration)
	defer cancel()
	inputs, notes := a.recipePreviewInventory(ctx)
	t.Log("inventory", inputs, notes)
	count := 0
	for _, input := range inputs {
		if input.Kind != "local" || input.Source != "local_retained_body" {
			continue
		}
		count++
		req := recipePreviewTestRequest(strings.Replace(string(recipePreviewOutputsJSON(t)), `"bitcoin.ordered"`, `"bitcoin.events"`, 1))
		req.Input = input
		out := a.recipePreview(context.Background(), req)
		if out.Status != "bounded" && out.Status != "ok" {
			t.Fatalf("retained block %d: %+v", input.Height, out)
		}
		if len(out.Rows) == 0 || len(out.Inputs) != 1 || out.Inputs[0].Hash != input.Hash {
			t.Fatal("retained preview did not authenticate/interpret rows", out)
		}
		t.Logf("height=%d status=%s rows=%d events=%d elapsed_ms=%d source=%s", input.Height, out.Status, len(out.Rows), out.Stats.Events, out.Stats.ElapsedMS, out.Inputs[0].Source)
		if count == 1 {
			p := recipeRevealTablesTestProgram(t, "preview-owned-reveal", input.Height)
			req.RecipeJSON = recipePreviewDocument(t, p)
			out = a.recipePreview(context.Background(), req)
			if out.Status != "ok" || len(out.Rows) == 0 || out.Stats.Events == 0 {
				t.Fatalf("ordered reveal at exact origin: %+v", out)
			}
			t.Logf("ordered_reveal height=%d status=%s rows=%d events=%d elapsed_ms=%d", input.Height, out.Status, len(out.Rows), out.Stats.Events, out.Stats.ElapsedMS)
		}
	}
	if count != 2 {
		t.Fatalf("expected two protected-profile retained bodies, found %d", count)
	}
}

type recipePreviewOpaqueTestValue struct{ called *bool }

func (v recipePreviewOpaqueTestValue) MarshalJSON() ([]byte, error) {
	*v.called = true
	return []byte(`"must not run"`), nil
}

func TestRecipePreviewPreflightExpandedValuesAndConditionalSchema(t *testing.T) {
	ctx := context.Background()
	called := false
	if _, err := recipePreviewEncode(ctx, map[string]any{"opaque": recipePreviewOpaqueTestValue{&called}}); err == nil || called {
		t.Fatal("opaque encoder ran before admission", err, called)
	}
	payload := strings.Repeat("x", 32<<10)
	row := map[string]any{}
	object := map[string]recipeOrderedValue{}
	for i := 0; i < 64; i++ {
		row[fmt.Sprint(i)] = payload
		object[fmt.Sprint(i)] = rovText(payload)
	}
	if _, err := recipePreviewEncode(ctx, row); err == nil {
		t.Fatal("repeated plain values bypassed expanded-byte preflight")
	}
	state := &recipePreviewState{values: map[recipeStateKey]recipeOrderedValue{}}
	if err := state.PutOrdered(ctx, recipeStateKey{"t", "k"}, recipeOrderedValue{Kind: "object", Object: object}); err == nil || len(state.values) != 0 {
		t.Fatal("oversized typed state admitted", err)
	}
	valueBytes := 100
	m := recipeOrderedMachine{ctx: ctx, remainingValueBytes: &valueBytes}
	if _, err := m.eval(roLit(rovText("small")), 0); err != errRecipeStateBudget {
		t.Fatal("intermediate admission ledger missing", err)
	}
	a := recipePreviewTestApp(t)
	d, err := parseRecipe(recipePreviewOutputsJSON(t))
	if err != nil {
		t.Fatal(err)
	}
	d.Source = recipeHeaderSource
	expressions := map[string]recipeOrderedExpr{"ref": roLit(rovText("row"))}
	for i := 0; i < 63; i++ {
		expressions[fmt.Sprint(i)] = roVar("payload")
	}
	body := []recipeOrderedInstruction{{Op: "let", Name: "payload", Expr: roLit(rovText(payload))}, {Op: "emit", Table: "outputs", Key: roLit(rovText("row")), Expr: recipeOrderedExpr{Object: expressions}}}
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: body}}}
	d.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	req := recipePreviewTestRequest(string(raw))
	out := a.recipePreview(ctx, req)
	if out.Status != "bounded" || len(out.Rows) != 0 {
		t.Fatal("repeated typed field was not bounded", out.Status, out.Diagnostics)
	}
	req.Action = "describe"
	out = a.recipePreview(ctx, req)
	if out.Status != "described" || len(out.Schema[0].Example) != 0 {
		t.Fatal("schema marshalled oversized repeated examples", out.Status, out.Diagnostics)
	}
	body = []recipeOrderedInstruction{{Op: "let", Name: "value", Expr: roLit(rovUint(0))}, {Op: "if", Expr: roLit(rovBool(true)), Body: []recipeOrderedInstruction{{Op: "let", Name: "value", Expr: roField("height")}}}, {Op: "emit", Table: "outputs", Key: roLit(rovText("row")), Expr: recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"ref": roLit(rovText("row")), "value": roVar("value")}}}}
	program = recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: body}}}
	d.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	req.RecipeJSON = string(raw)
	out = a.recipePreview(ctx, req)
	if out.Status != "described" {
		t.Fatal(out)
	}
	for _, column := range out.Schema[0].Columns {
		if column.Name == "value" && column.Type != "unknown" {
			t.Fatal("conditional mutation overclaimed constant type", column)
		}
	}
	if _, found := out.Schema[0].Example["value"]; found {
		t.Fatal("conditional mutation overclaimed literal zero")
	}
}

func TestRecipePreviewOrderedRevealEmptyAndPrefix(t *testing.T) {
	a := recipePreviewTestApp(t)
	p := recipeRevealTablesTestProgram(t, "preview-reveal-state", 0)
	req := recipePreviewTestRequest(recipePreviewDocument(t, p))
	out := a.recipePreview(context.Background(), req)
	if out.Status != "empty" || out.Stats.Events != 0 || out.Stats.Blocks != 1 {
		t.Fatal(out)
	}
	req.Input.ID = "bitcoin-mainnet-block-1"
	if out = a.recipePreview(context.Background(), req); out.Status != "prefix_required" {
		t.Fatal(out)
	}
}

func TestRecipePreviewCancellationDuringEvaluationAndPartialRows(t *testing.T) {
	a := recipePreviewTestApp(t)
	d, err := parseRecipe(recipePreviewOutputsJSON(t))
	if err != nil {
		t.Fatal(err)
	}
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{{Op: "for_range", Name: "i", Expr: roLit(rovUint(4096)), Body: []recipeOrderedInstruction{{Op: "for_range", Name: "j", Expr: roLit(rovUint(4096)), Body: []recipeOrderedInstruction{{Op: "let", Name: "x", Expr: roLit(rovUint(1))}}}}}}}}}
	d.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(time.Millisecond, cancel)
	defer timer.Stop()
	started := time.Now()
	out := a.recipePreview(ctx, recipePreviewTestRequest(string(raw)))
	if out.Status != "cancelled" || time.Since(started) > time.Second {
		t.Fatalf("request cancellation did not stop synchronous work: %+v %v", out, time.Since(started))
	}
	req := recipePreviewTestRequest(string(recipeHelpTransactions))
	req.Input.ID = "bitcoin-mainnet-block-1"
	req.Count = 2
	out = a.recipePreview(context.Background(), req)
	if out.Status != "missing_input" || !out.Truncated || len(out.Rows) != 1 || out.Stats.Blocks != 1 {
		t.Fatalf("partial preceding-input result %+v", out)
	}
}

func TestRecipePreviewOrderedStateOriginAndPrefix(t *testing.T) {
	a := recipePreviewTestApp(t)
	p := recipeTablesTestProgram(t, "preview-state", 0, false)
	req := recipePreviewTestRequest(recipePreviewDocument(t, p))
	req.Count = 2
	out := a.recipePreview(context.Background(), req)
	if out.Status != "ok" || len(out.Rows) != 1 || out.Rows[0].ValueJSON != "2" {
		t.Fatalf("private two-block state %+v", out)
	}
	req.Input.ID = "bitcoin-mainnet-block-1"
	req.Count = 1
	if out = a.recipePreview(context.Background(), req); out.Status != "prefix_required" || len(out.Rows) != 0 {
		t.Fatal(out)
	}
	p = recipeTablesTestProgram(t, "preview-origin-one", 1, false)
	req.RecipeJSON = recipePreviewDocument(t, p)
	if out = a.recipePreview(context.Background(), req); out.Status != "ok" || out.Rows[0].ValueJSON != "1" {
		t.Fatal(out)
	}
}

func TestRecipePreviewLocalInventoryMissingAndNoRecovery(t *testing.T) {
	a := recipePreviewTestApp(t)
	genesis, _ := recipePreviewSample(0)
	one, _ := recipePreviewSample(1)
	if err := os.MkdirAll(filepath.Dir(a.headersPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.headersPath, append(append([]byte{}, genesis[:80]...), one[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.dataDir, "indexes", "sources")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, genesisHashDisplay+".block"), genesis, 0600); err != nil {
		t.Fatal(err)
	}
	before := recipePreviewFiles(t, a.dataDir)
	inputs, _ := a.recipePreviewInventory(context.Background())
	found := false
	for _, input := range inputs {
		if input.Kind == "local" && input.Height == 0 && input.Source == "local_retained_body" {
			found = true
		}
	}
	if !found {
		t.Fatal(inputs)
	}
	req := recipePreviewTestRequest(string(recipeHelpTransactions))
	req.Input = recipePreviewInput{Kind: "local", Height: 0}
	if out := a.recipePreview(context.Background(), req); out.Status != "ok" || out.Inputs[0].Source != "local_retained_body" {
		t.Fatal(out)
	}
	req.Input.Height = 1
	if out := a.recipePreview(context.Background(), req); out.Status != "missing_input" || len(out.Rows) != 0 {
		t.Fatal("missing body silently replaced", out)
	}
	req.Input.Height = 1000000
	if out := a.recipePreview(context.Background(), req); out.Status != "missing_input" {
		t.Fatal(out)
	}
	if after := recipePreviewFiles(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("local preview changed files")
	}
	marker := headerAppendMarkerPath051(a.headersPath)
	if err := os.WriteFile(marker, []byte("deliberately invalid recovery marker"), 0600); err != nil {
		t.Fatal(err)
	}
	before = recipePreviewFiles(t, a.dataDir)
	req.Input.Height = 0
	if out := a.recipePreview(context.Background(), req); out.Status != "missing_input" {
		t.Fatal(out)
	}
	if after := recipePreviewFiles(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("preview attempted header recovery")
	}
}

func TestRecipePreviewLimitsCancellationInvalidAndHTTP(t *testing.T) {
	a := recipePreviewTestApp(t)
	req := recipePreviewTestRequest(string(recipeHelpTransactions))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if out := a.recipePreview(ctx, req); out.Status != "cancelled" {
		t.Fatal(out)
	}
	req.Count = 3
	if out := a.recipePreview(context.Background(), req); out.Status != "bounded" {
		t.Fatal(out)
	}
	req.Count = 1
	req.RecipeJSON = strings.Repeat(" ", recipePreviewDraftBytes+1)
	if out := a.recipePreview(context.Background(), req); out.Status != "bounded" {
		t.Fatal(out)
	}
	req.RecipeJSON = strings.Replace(string(recipeHelpTransactions), `"version":1`, `"version":1,"version":1`, 1)
	if out := a.recipePreview(context.Background(), req); out.Status != "invalid" {
		t.Fatal(out)
	}
	req = recipePreviewTestRequest(string(recipeHelpTransactions))
	raw, _ := json.Marshal(req)
	public := indexInterfaceHandler(a)
	if res := indexInterfaceCall(public, "GET", "/api/v1/index/recipes/preview", ""); res.Code != http.StatusNotFound {
		t.Fatal("legacy standalone recipe preview route must remain unavailable", res.Code)
	}
	h := http.NewServeMux()
	h.Handle("/api/v1/index/recipes/help-reference", public)
	h.HandleFunc("/api/v1/index/recipes/preview", a.handleRecipePreview)
	for _, path := range []string{"/api/v1/index/recipes/help-reference", "/api/v1/index/recipes/preview"} {
		response := indexInterfaceCall(h, "GET", path, "")
		if response.Code != 200 {
			t.Fatal(path, response.Code, response.Body.String())
		}
		decoder := json.NewDecoder(response.Body)
		var first any
		if err := decoder.Decode(&first); err != nil {
			t.Fatal(path, err)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			t.Fatal("route wrote more than one JSON document", path, err)
		}
	}
	response := indexInterfaceCall(h, "POST", "/api/v1/index/recipes/preview", string(raw))
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var out recipePreviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil || out.Status != "ok" {
		t.Fatal(err, out)
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{{"DELETE", "/api/v1/index/recipes/preview", "{}", http.StatusMethodNotAllowed}, {"GET", "/api/v1/index/recipes/preview?height=0", "", 400}, {"POST", "/api/v1/index/recipes/preview", `{"action":"describe","action":"test"}`, 400}, {"POST", "/api/v1/index/recipes/preview", `{"Action":"describe"}`, 400}} {
		r := indexInterfaceCall(h, tc.method, tc.path, tc.body)
		if r.Code != tc.status {
			t.Fatal(tc, r.Code, r.Body.String())
		}
	}
}

func TestRecipePreviewTypedGlobalWorkAndRowBounds(t *testing.T) {
	a := recipePreviewTestApp(t)
	d, err := parseRecipe(recipePreviewOutputsJSON(t))
	if err != nil {
		t.Fatal(err)
	}
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{{Op: "for_range", Name: "i", Expr: roLit(rovUint(4096)), Body: []recipeOrderedInstruction{{Op: "for_range", Name: "j", Expr: roLit(rovUint(4096)), Body: []recipeOrderedInstruction{{Op: "let", Name: "x", Expr: roLit(rovUint(1))}}}}}}}}}
	d.Ordered, err = recipeOrderedProgramJSON(program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	out := a.recipePreview(context.Background(), recipePreviewTestRequest(string(raw)))
	if out.Status != "bounded" || time.Since(started) > 3*time.Second {
		t.Fatalf("work cap %+v %v", out, time.Since(started))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	remaining := 10
	m := recipeOrderedMachine{ctx: ctx, remainingWork: &remaining, maxWork: 4}
	if err = m.tick(0); err != context.Canceled {
		t.Fatal(err)
	}
	m.ctx = context.Background()
	remaining = 2
	for i := 0; i < 2; i++ {
		m.work = 0
		if err = m.tick(0); err != nil {
			t.Fatal(err)
		}
	}
	m.work = 0
	if err = m.tick(0); err != errRecipeStateBudget {
		t.Fatal("per-event reset lost host ledger", err)
	}
	rows := recipePreviewBase("test")
	for i := 0; i < recipePreviewRows; i++ {
		if err = recipePreviewAddRow(&rows, "t", fmt.Sprint(i), map[string]any{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	if err = recipePreviewAddRow(&rows, "t", "overflow", nil); err != errRecipePreviewBound {
		t.Fatal(err)
	}
}
