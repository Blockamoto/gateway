package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAlchemyInterpreterCompatibility(t *testing.T) {
	if got := bTrackInterpreter(); got != singleVialInterpreter {
		t.Fatalf("review the new interpreter for compatibility before updating the pin: %s", got)
	}
	for _, version := range []string{priorTableInterpreter, sparseTableInterpreter, blockFieldsInterpreter,
		alchemyInterpreter, extendedAlchemyInterpreter, bottleInterpreter, structureInterpreter, ledgerInterpreter, parseInterpreter, progressInterpreter, sourceSpanInterpreter, instructionInterpreter, instructionFieldInterpreter, sharedScriptInterpreter, opcodeSetInterpreter, operationInterpreter, rangeInterpreter, colourInterpreter, allocationInterpreter, positionInterpreter, counterInterpreter, portableCounterInterpreter, directFieldInterpreter, savedFieldInterpreter, memoryInterpreter, registrationInterpreter, linkedClaimsInterpreter, outputStepsInterpreter, directOutputsInterpreter, rawAlchemyInterpreter, scriptParentInterpreter, singleVialInterpreter} {
		prior := bTrackEntry{ID: "sample", Runnable: true, Interpreter: version}
		if !prior.canRun() {
			t.Fatalf("previous recipes must remain runnable: %s", version)
		}
	}
	unknown := bTrackEntry{ID: "sample", Runnable: true, Interpreter: "unreviewed"}
	if unknown.canRun() {
		t.Fatal("unrecognized interpreter must stay read-only")
	}
}

func TestAlchemyTrackBranchesAndCheckpoint(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	installBlockOneHeader063(t, a)
	const text = `blocks
state from 0
ingredient value_sats
sum by tx
collect per_tx
sum by block
collect per_block
collect period every 1
collect running_total running
branch per_tx
btc
collect btc_total
ingredient output_opcode
collect opcodes`
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "alchemy-totals", Recipe: text, Title: "Test branches"}, "")
	if err != nil || e.Kind != "alchemy" || e.State == nil || len(e.State.Slots) != 2 {
		t.Fatal(e, err)
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	lo, hi := int64(0), int64(1)
	req := indexRunRequest{In: &lo, Out: &hi, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err := a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	if done := waitRun(t, a); done.Run.State != "complete" {
		t.Fatal(done.Run)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	genesis, first := bStateTestRead(t, store, blocks[0])
	second, _ := bStateTestRead(t, store, blocks[1])
	if len(genesis.Rows) != 7 || len(second.Rows) != 7 || genesis.Rows[0].Tx == nil || genesis.Rows[1].Tx != nil ||
		genesis.Rows[5].Output == nil || *genesis.Rows[5].Output != 0 || string(genesis.Rows[5].Fields["value"]) != "65" {
		t.Fatal("incorrect Alchemy projections", genesis.Rows)
	}
	if second.Checkpoint.ParentUnit != first || second.Checkpoint.Values["running_total"] != 10000000000 ||
		second.Checkpoint.Values["period"] != 5000000000 || string(second.Rows[4].Fields["value"]) != `"50.00000000"` {
		t.Fatal("incorrect Alchemy totals", second.Checkpoint)
	}
	a.indexRunSourceBlock = nil
	resp := indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?height=1&index="+e.ID, "")
	var saved struct {
		State    string      `json:"state"`
		RowCount int         `json:"row_count"`
		Rows     []bTrackRow `json:"rows"`
	}
	if err = json.Unmarshal(resp.Body.Bytes(), &saved); err != nil || saved.State != "covered" || saved.RowCount != 7 || len(saved.Rows) != 3 || string(saved.Rows[2].Fields["value"]) != "10000000000" {
		t.Fatal("saved bottles unavailable without raw data", err, resp.Body.String())
	}
}

func TestAlchemyStructureTrackAgainstMainnet(t *testing.T) {
	raw, err := os.ReadFile("experiment-b/fixtures/908657.raw")
	if os.IsNotExist(err) {
		t.Skip("optional mainnet body, see experiment-b/fixtures/README.md")
	}
	if err != nil {
		t.Fatal(err)
	}
	const hash = "00000000000000000001d253a31be91698f02d4851078e3cd5b4e29048219d26"
	if len(raw) < 80 {
		t.Fatal("truncated reference block")
	}
	block, err := parseBlockDetailed(908657, hash, raw[:80], raw, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := extractInscriptionOccurrences(block)
	if err != nil || len(expected.Occurrences) != 56 {
		t.Fatal("invalid inscription fixture", err)
	}
	ctx := context.Background()
	a, _ := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	const reader = `{"name":"Extract inscriptions","start":[{"op":0},{"op":99},{"push":"6f7264"}],"end":104,"separator":"","fields":[{"tag":"01","name":"content_type","type":"utf8"}]}`
	recipe := "blocks\ningredient decoded_witness_script\nstructure " + base64.RawURLEncoding.EncodeToString([]byte(reader)) + "\ncollect reveals\nfield body_length\nsum by block\ncollect total_bytes"
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "test-structure", Title: "Example reader", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := readBTrackFile(a.dataDir, e.ID, e.Revision)
	if err != nil || reopened.Recipe != recipe || !reopened.canRun() {
		t.Fatal("saved reader changed", err)
	}
	payload, err := a.evaluateBTrack(ctx, reopened, block)
	if err != nil {
		t.Fatal(err)
	}
	var result bTrackResult
	if err = json.Unmarshal(payload, &result); err != nil || len(result.Rows) != len(expected.Occurrences)+1 {
		t.Fatal("incorrect worker records", err, len(result.Rows))
	}
	for i, occurrence := range expected.Occurrences {
		row := result.Rows[i]
		var value string
		var record struct {
			Body   string
			Match  uint32 `json:"match_index"`
			Offset int    `json:"script_offset"`
		}
		if json.Unmarshal(row.Fields["value"], &value) != nil || json.Unmarshal([]byte(value), &record) != nil ||
			row.Tx == nil || *row.Tx != occurrence.TxIndex || row.Input == nil || *row.Input != occurrence.InputIndex ||
			row.Item == nil || *row.Item != occurrence.WitnessScriptIndex || record.Match != occurrence.Index ||
			record.Offset != occurrence.ScriptOffset || record.Body != hex.EncodeToString(occurrence.Body) {
			t.Fatalf("record %d differs from built-in reveal", i)
		}
	}
	if string(result.Rows[len(result.Rows)-1].Fields["value"]) != "1041" {
		t.Fatal("wrong joined body total")
	}
}

func TestAlchemyBranchHeightCheckpoints(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	installBlockOneHeader063(t, a)
	const text = `blocks
state from 0
ingredient txid
sequence up
collect numbers
between 0 0
collect early
branch numbers
between 1 *
collect late
ingredient txid
between 0 0
sequence down
collect negative
ingredient txid
between 824544 *
collect future
ingredient txid
sequence up 101
collect manual`
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "alchemy-ranges", Recipe: text, Title: "Test branches"}, "")
	if err != nil || e.Kind != "alchemy" || e.State == nil || !e.State.Keyed {
		t.Fatal(e, err)
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	lo, hi := int64(0), int64(1)
	req := indexRunRequest{In: &lo, Out: &hi, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err := a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	if done := waitRun(t, a); done.Run.State != "complete" {
		t.Fatal(done.Run)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	genesis, first := bStateTestRead(t, store, blocks[0])
	second, _ := bStateTestRead(t, store, blocks[1])
	if len(genesis.Rows) != 4 || len(second.Rows) != 3 || second.Checkpoint.ParentUnit != first ||
		string(genesis.Rows[3].Fields["value"]) != "101" || string(second.Rows[2].Fields["value"]) != "102" ||
		string(genesis.Rows[2].Fields["value"]) != "-1" || string(second.Rows[1].Fields["value"]) != "1" ||
		string(second.Rows[1].Fields["bottle"]) != "\"late\"" {
		t.Fatal("incorrect shared numbering or range persistence", genesis.Rows, second.Rows)
	}
}

func TestAlchemyRetiredSteps(t *testing.T) {
	ctx := context.Background()
	a, _ := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	for _, op := range []string{"inputs", "outputs", "creation_status", "derive_address", "assign_ranges", "remove_spent", "movements", "ledger utxo", "track brc20_events", "resolve stamps", "mark", "propagate", "number_positions", "link_claims", "commit by district"} {
		text := "blocks\r\nstate from 0\ringredient decoded_tx\n  " + op + "\ncollect result"
		entry := bTrackEntry{ID: "retired-check", Title: "Earlier draft", Recipe: text, Kind: "alchemy", Interpreter: directOutputsInterpreter, Runnable: true}
		if entry.canRun() || entry.retiredStep() != strings.Fields(op)[0] {
			t.Fatalf("older track should stay read-only for %s", op)
		}
		if _, err := a.saveBTrack(ctx, entry, ""); err == nil || !strings.Contains(err.Error(), "Retired Alchemy step") {
			t.Fatalf("save must reject %s before writing a revision, got %v", op, err)
		}
	}
	entries, err := a.bTrackHeads(ctx)
	if err != nil || len(entries) != 0 {
		t.Fatalf("rejected drafts changed the library: %v %v", entries, err)
	}
	e := bTrackEntry{ID: "still-valid", Kind: "alchemy", Recipe: "blocks\ningredient value_sats\ncollect ledger", Interpreter: directOutputsInterpreter, Runnable: true}
	if !e.canRun() {
		t.Fatal("a bottle name is not an operation")
	}
	e.Kind, e.Recipe = "outputs", "blocks\ntransactions\noutputs"
	if !e.canRun() {
		t.Fatal("ordinary Bitcoin output projection must remain available")
	}
}

func TestAlchemyRuntimeBoundary(t *testing.T) {
	a := independentTestApp(t)
	mux := http.NewServeMux()
	defer a.registerBRecipeRoutes(mux)()
	for _, path := range []string{"/api/run", "/api/save", "/api/validate", "/api/run-saved-field", "/api/catalog", "/recipe-workbench/"} {
		if _, pattern := mux.Handler(httptest.NewRequest("GET", path, nil)); pattern != "" {
			t.Fatal(pattern)
		}
	}
}
