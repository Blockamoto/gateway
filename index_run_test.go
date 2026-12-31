package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runTestApp(t *testing.T) *app {
	t.Helper()
	a, _ := testAppWithGenesis(t)
	a.settings.CoreDisabled = true
	a.settings.CoreMountDisabled = true
	a.settings.NetworkDisabled = true
	raw, hash := installBlockOneHeader063(t, a)
	path := filepath.Join(a.dataDir, "indexes", "sources", hash+".block")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return a
}
func waitRun(t *testing.T, a *app) indexRunDocument {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		d := a.indexRunSnapshot()
		if d.Run != nil && (d.Run.State == "complete" || d.Run.State == "complete_with_errors" || d.Run.State == "paused" || d.Run.State == "failed" || d.Run.State == "cancelled") {
			a.indexMu.Lock()
			active := a.indexCancel != nil
			a.indexMu.Unlock()
			if !active {
				return d
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not settle", a.indexRunSnapshot())
	return indexRunDocument{}
}
func TestTimelineRunRestartAndMalformedMarksFailClosed(t *testing.T) {
	a := runTestApp(t)
	zero := int64(0)
	req := indexRunRequest{In: &zero, Out: &zero, InHash: "bad", Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}
	if _, err := a.planIndexRun(context.Background(), req); err == nil {
		t.Fatal("malformed marked identity accepted")
	}
	req.InHash = ""
	d, err := a.prepareIndexRun(req)
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunMu.Lock()
	a.indexRunState.Run = &indexRunRecord{ID: "interrupted", State: "running", Request: d.Prepared}
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	restarted := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus()}
	got := restarted.indexRunSnapshot()
	if got.Run == nil || got.Run.State != "paused" {
		t.Fatal(got)
	}
	if restarted.indexCancel != nil {
		t.Fatal("status read restarted a run")
	}
}

func waitRunCondition(t *testing.T, a *app, condition func(indexRunDocument) bool) indexRunDocument {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		d := a.indexRunSnapshot()
		if condition(d) {
			return d
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("run condition was not reached", a.indexRunSnapshot())
	return indexRunDocument{}
}
func TestTimelineRunRawBlocksOwnRetentionAndOutCapsLive(t *testing.T) {
	a := runTestApp(t)
	zero := int64(0)
	retired := indexRunRequest{In: &zero, Out: &zero, Consumers: []indexRunSelection{{Index: "utxo-state", Armed: true, Live: true}}}
	if _, err := a.planIndexRun(context.Background(), retired); err == nil {
		t.Fatal("retired UTXO track was admitted")
	}
	req := indexRunRequest{In: &zero, Out: &zero, Consumers: []indexRunSelection{{Index: "blocks", Armed: true, Live: true}}}
	p, err := a.planIndexRun(context.Background(), req)
	if err != nil || !p.Ready || p.RawRetention != "retain" {
		t.Fatal(p, err)
	}
	if _, err = a.startIndexRun(context.Background(), req, p.PlanID); err != nil {
		t.Fatal(err)
	}
	d := waitRun(t, a)
	if d.Run.State != "complete" || d.Run.TargetHeight != 0 || d.Run.Counts.SourceReads != 1 {
		t.Fatal("fixed Out did not cap Live", d.Run)
	}
	blocks, err := indexStoreHead(a.dataDir, "blocks")
	if err != nil || blocks.checkpoint == nil || blocks.checkpoint.Height != 0 {
		t.Fatal(blocks, err)
	}
	req.Consumers[0].Armed = false
	if _, err = a.prepareIndexRun(req); err != nil {
		t.Fatal(err)
	}
	after, err := indexStoreHead(a.dataDir, "blocks")
	if err != nil || after.checkpoint.Commitment != blocks.checkpoint.Commitment {
		t.Fatal("Off removed existing raw coverage", err)
	}
}

// Synthetic protocol-height blocks exercise the coordinator and consumer
// contracts. The separate genesis/block-one fixtures exercise real source
// parsing; this injected source is never configurable through the public API.
func installRunProtocolHeader(t *testing.T, a *app, block *blockView) {
	t.Helper()
	header := make([]byte, 80)
	binary.LittleEndian.PutUint32(header, 1)
	binary.LittleEndian.PutUint64(header[72:], uint64(block.Height))
	digest := hash256(header)
	block.Hash = reverseHex(digest[:])
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(header, block.Height*80)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	a.setStatus(func(s *appStatus) {
		s.HeaderHeight = block.Height
		s.HeaderCount = block.Height + 1
		s.TipHash = block.Hash
		s.Ready = true
		s.Syncing = false
	})
}

// Keep the frozen provenance vector independent of Timeline admission.
func TestRetainedParcelWithoutEvidenceLeavesProvenanceUnresolved(t *testing.T) {
	legacyRoot := t.TempDir()
	district := bitmapTestConsumer(t, legacyRoot, bitmapCanonicalDistrictID)
	parcel := bitmapTestConsumer(t, legacyRoot, bitmapCanonicalParcelID)
	legacyFirst := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "792435.bitmap")
	parent, err := hex.DecodeString(legacyFirst.Transactions[1].TxID)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(parent)-1; i < j; i, j = i+1, j-1 {
		parent[i], parent[j] = parent[j], parent[i]
	}
	legacyNext := bitmapDevelopmentFixtureBlock(legacyFirst.Height+1, legacyFirst.Hash, "0.792435.bitmap")
	legacyNext.Transactions[1].Inputs[0].Witness = ordWitness050(inscriptionTestScript([]byte{1}, []byte("text/plain"), []byte{3}, parent, nil, []byte("0.792435.bitmap")))
	if err = district.applyBitmapOracle(context.Background(), legacyFirst, nil); err != nil {
		t.Fatal(err)
	}
	if err = parcel.applyBitmapOracle(context.Background(), legacyFirst, nil); err != nil {
		t.Fatal(err)
	}
	if err = district.applyBitmapOracle(context.Background(), legacyNext, nil); err != nil {
		t.Fatal(err)
	}
	if err = parcel.applyBitmapOracle(context.Background(), legacyNext, nil); !errors.Is(err, ErrBitmapEvidenceRequired) {
		t.Fatal("retained Parcel lost its unresolved provenance fence", err)
	}
	pending, err := readBitmapPending(context.Background(), legacyRoot, bitmapCanonicalParcelID, parcel.head)
	if err != nil || pending == nil || len(pending.Candidates) != 1 || pending.Candidates[0].Eligibility != "unresolved" {
		t.Fatal(pending, err)
	}
	if _, err = os.Stat(filepath.Join(legacyRoot, "indexes", "sat-state", "head.json")); !os.IsNotExist(err) {
		t.Fatal("frozen provenance vector started Sats", err)
	}
}

func TestTimelineRunCancelledIntentCannotBeResumedFromStaleSnapshot(t *testing.T) {
	a := runTestApp(t)
	zero := int64(0)
	req := indexRunRequest{In: &zero, Consumers: []indexRunSelection{{Index: "blocks", Armed: true, Live: true}}}
	p, err := a.planIndexRun(context.Background(), req)
	if err != nil || !p.Ready {
		t.Fatal(p, err)
	}
	if _, err = a.startIndexRun(context.Background(), req, p.PlanID); err != nil {
		t.Fatal(err)
	}
	waiting := waitRunCondition(t, a, func(d indexRunDocument) bool {
		return d.Run != nil && d.Run.State == "waiting" && d.Run.Counts.SourceReads == 2
	})
	if _, err = a.controlIndexRun(context.Background(), waiting.Run.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	paused := waitRun(t, a)
	if _, err = a.controlIndexRun(context.Background(), paused.Run.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.resumeIndexRun(context.Background(), paused.Run); err == nil {
		t.Fatal("stale paused snapshot overrode durable Cancel")
	}
	restarted := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus()}
	if d := restarted.indexRunSnapshot(); d.Run == nil || d.Run.State != "cancelled" {
		t.Fatal("restart forgot cancellation", d)
	}
	if restarted.indexCancel != nil {
		t.Fatal("reading cancelled state started work")
	}
}

func TestTimelineRunAPIStagesOnlyAndRejectsForeignOrPerConsumerBounds(t *testing.T) {
	a := runTestApp(t)
	handler := indexInterfaceHandler(a)
	foreign := httptest.NewRecorder()
	a.handleIndexRun(foreign, httptest.NewRequest("GET", "http://untrusted.invalid/api/v1/index/run", nil))
	if foreign.Code != 403 {
		t.Fatal("private run settings exposed", foreign.Code)
	}
	for _, body := range []string{`{"in":0,"out":1,"consumers":[{"index":"blocks","armed":true,"from":0}]}`, `{"consumers":[{"index":"blocks","armed":true,"retention":"retain"}]}`} {
		w := indexInterfaceCall(handler, "POST", "/api/v1/index/run/prepare", body)
		if w.Code != 400 {
			t.Fatal("accepted a competing range or raw policy", w.Code, w.Body.String())
		}
	}
	w := indexInterfaceCall(handler, "POST", "/api/v1/index/run/prepare", `{"in":0,"out":1,"consumers":[{"index":"blocks","armed":true,"live":true}]}`)
	var prepared indexRunDocument
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &prepared) != nil || !prepared.Configured || prepared.Run != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	a.indexMu.Lock()
	active := a.indexCancel != nil
	a.indexMu.Unlock()
	if active {
		t.Fatal("staging controls started an index worker")
	}
	w = indexInterfaceCall(handler, "POST", "/api/v1/index/run/start", `{"request":{"in":0,"out":1,"consumers":[{"index":"blocks","armed":true}]},"plan_id":"stale"}`)
	if w.Code != 409 {
		t.Fatal("unreviewed run started", w.Code, w.Body.String())
	}
}
