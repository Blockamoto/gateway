package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestBTrackReviewedRunAndBrowseWithRawOff(t *testing.T) {
	if os.Getenv("GATEWAY_B_PYTHON") == "" {
		if _, err := exec.LookPath("python"); err != nil {
			t.Skip("Python interpreter unavailable")
		}
	}
	ctx := context.Background()
	a, source := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	handler := indexInterfaceHandler(a)
	call := func(method, path string, q any) map[string]any {
		t.Helper()
		body := ""
		if q != nil {
			encoded, err := json.Marshal(q)
			if err != nil {
				t.Fatal(err)
			}
			body = string(encoded)
		}
		response := indexInterfaceCall(handler, method, "/api/v1/index/"+path, body)
		if response.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	save := func(id, recipe string) bTrackEntry {
		t.Helper()
		result := call("POST", "recipe-tracks", map[string]string{"id": id, "title": id, "recipe": recipe})
		raw, _ := json.Marshal(result["entry"])
		var e bTrackEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	outputs := save("outputs-test", "blocks\ntransactions\noutputs\nselect value_sats script_pubkey")
	empty := save("empty-test", "blocks\ntransactions\noutputs\nwhere value_sats 0\nselect value_sats")
	if !outputs.Runnable || !recipeStoreHashValid(outputs.Revision) {
		t.Fatal(outputs)
	}
	virtual := save("virtual-coordinate", "blocks\ntransactions\noutputs\nnumber by block_hash from 1 as input_index\nselect input_index")
	payload, err := a.evaluateBTrack(ctx, virtual, source[0])
	if err != nil {
		t.Fatal(err)
	}
	var result bTrackResult
	if err = json.Unmarshal(payload, &result); err != nil || len(result.Rows) != 1 || result.Rows[0].Input != nil || result.Rows[0].Output == nil || *result.Rows[0].Output != 0 || string(result.Rows[0].Fields["input_index"]) != "1" {
		t.Fatal("virtual field was treated as a source coordinate", string(payload), err)
	}
	old, err := readIndexRunDocument(a.dataDir)
	if err != nil || old.Configured || old.Run != nil {
		t.Fatal("save changed run state", old, err)
	}
	if nodes := call("GET", "layout/hierarchy", nil)["nodes"].([]any); len(nodes) != 0 {
		t.Fatal("save attached lane", nodes)
	}
	if state := call("GET", "browser?height=0&index="+outputs.ID, nil)["state"]; state != "not_run" {
		t.Fatal(state)
	}
	for _, id := range []string{"tx-locator", "blocks", "txio-scripts"} {
		if _, err := a.saveBTrack(ctx, bTrackEntry{ID: id, Title: id, Recipe: "blocks"}, ""); err == nil {
			t.Fatal("reserved track", id)
		}
	}
	zero := int64(0)
	req := indexRunRequest{In: &zero, Out: &zero, Consumers: []indexRunSelection{{Index: outputs.ID, Armed: true, Recipe: true}, {Index: empty.ID, Armed: true, Recipe: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, ""); err == nil {
		t.Fatal("unreviewed run started")
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return source[target.Height], nil
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, a)
	if done.Run == nil || done.Run.State != "complete" {
		t.Fatalf("incomplete: %+v", done.Run)
	}
	reopened, err := readIndexRunDocument(a.dataDir)
	if err != nil || reopened.Run.State != "complete" {
		t.Fatal(reopened, err)
	}
	a.indexRunSourceBlock = func(context.Context, blockTarget, string) (blockView, error) {
		return blockView{}, fmt.Errorf("body unavailable")
	}
	read := call("GET", "browser?height=0&index="+outputs.ID+"&tx_index=0&direction=output&io_index=0", nil)
	rows := read["rows"].([]any)
	if read["state"] != "covered" || len(rows) != 1 {
		t.Fatal(read)
	}
	fields := rows[0].(map[string]any)["fields"].(map[string]any)
	if fields["value_sats"] != float64(5000000000) || fields["script_pubkey"] != source[0].Transactions[0].Outputs[0].ScriptPubKey || len(fields) != 2 {
		t.Fatal(read)
	}
	if call("GET", "browser?height=0&index="+empty.ID, nil)["state"] != "checked_empty" {
		t.Fatal("empty coverage lost")
	}
	target, _ := a.localBlockTarget(0)
	receipt, err := rawSegmentReceiptAt(ctx, a.dataDir, target)
	if err != nil || receipt != nil {
		t.Fatal("raw unexpectedly retained", receipt, err)
	}
	store, err := openBTrackStore(a.dataDir, outputs.ID, outputs.Revision)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(store.groupPath(0, ".pack"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte{0}, 0)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	damaged := call("GET", "browser?height=0&index="+outputs.ID, nil)
	if damaged["state"] != "corrupt" || damaged["unit"] != read["unit"] {
		t.Fatal(damaged)
	}
	repair := map[string]any{"height": 0, "block_hash": genesisHashDisplay, "index": outputs.ID, "revision": outputs.Revision, "unit": read["unit"]}
	input, _ := json.Marshal(repair)
	if indexInterfaceCall(handler, "POST", "/api/v1/index/browser/repair", string(input)).Code == 200 {
		t.Fatal("repair succeeded without original bytes")
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return source[target.Height], nil
	}
	if call("POST", "browser/repair", repair)["state"] != "repaired" || call("GET", "browser?height=0&index="+outputs.ID, nil)["unit"] != read["unit"] {
		t.Fatal("narrow verified repair failed")
	}
	changed, err := a.saveBTrack(ctx, bTrackEntry{ID: outputs.ID, Title: "changed", Recipe: strings.Replace(outputs.Recipe, " script_pubkey", "", 1)}, outputs.Revision)
	if err != nil || changed.Revision == outputs.Revision {
		t.Fatal(changed, err)
	}
	if call("GET", "browser?height=0&index="+outputs.ID, nil)["state"] != "not_run" || call("GET", "browser?height=0&index="+outputs.ID+"&revision="+outputs.Revision, nil)["state"] != "covered" {
		t.Fatal("revision coverage drifted")
	}
}

func TestBTrackLiveSelectedBlock(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "live-amounts", Title: "Live amounts", Recipe: "blocks\ntransactions\noutputs\nselect value_sats"}, "")
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	req := indexRunRequest{Consumers: []indexRunSelection{{Index: e.ID, Armed: true, Live: true, Recipe: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	run, err := a.startIndexRun(ctx, req, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = a.controlIndexRun(ctx, run.Run.ID, "pause"); waitRun(t, a) }()
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	wait := func(height int64) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			_, _, found, err := store.Read(ctx, height, blocks[height].Hash)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("live track did not consume height %d: %+v", height, a.indexRunSnapshot().Run)
	}
	wait(0)
	installBlockOneHeader063(t, a)
	wait(1)
}
