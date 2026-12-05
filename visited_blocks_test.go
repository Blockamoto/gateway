package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVisitPolicyIndependentOfRuns(t *testing.T) {
	for _, path := range []string{"table", "navigation"} {
		t.Run(path, func(t *testing.T) {
			a := independentTestApp(t)
			request := func(method, body string, want int) bool {
				t.Helper()
				r := httptest.NewRequest(method, "http://localhost/api/v1/settings/visited-blocks", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				r.RemoteAddr = "127.0.0.1:12345"
				w := httptest.NewRecorder()
				a.handleVisitedBlocks(w, r)
				if w.Code != want {
					t.Fatalf("visit preference %d: %s", w.Code, w.Body)
				}
				var p visitPolicy
				if want == 200 {
					if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
						t.Fatal(err)
					}
				}
				return p.Enabled
			}
			if request("GET", "", 200) {
				t.Fatal("unexpected default retention")
			}
			request("POST", "{}", 400)
			if !request("POST", `{"enabled":true}`, 200) || !request("GET", "", 200) {
				t.Fatal("visit setting was not persisted")
			}
			ctx := context.Background()
			target, err := a.localBlockTarget(0)
			if err != nil {
				t.Fatal(err)
			}
			v, err := parseBlockDetailed(0, target.HashDisplay, target.ExpectedHeader, testGenesisBlockPayload(t), "test", false)
			if err != nil {
				t.Fatal(err)
			}
			if ok, err := a.rawProducerReceiptContext(ctx, v); ok || err != nil {
				t.Fatalf("worker retained body: %v %v", ok, err)
			}
			if got, err := a.retainVisitedBlock(context.WithValue(ctx, indexRunPublicationKey{}, func() error { return errIndexRunAdmissionChanged }), v); got || err == nil {
				t.Fatal("ignored changed selected chain")
			}
			a.tableBlockCache.remember(workbenchSourceBlock{view: v})
			if _, err = a.tableOpenBlock(ctx, target, false); err != nil {
				t.Fatal(err)
			}
			if rec, _ := rawSegmentReceiptAt(ctx, a.dataDir, target); rec != nil {
				t.Fatal("passive read published data")
			}
			if path == "table" {
				if _, err = a.tableOpenBlock(ctx, target, true); err != nil {
					t.Fatal(err)
				}
			} else {
				if result := a.indexBrowsedNavigation(ctx, searchResponse{Block: &v}); len(result) > 0 {
					t.Fatalf("unexpected navigation output: %+v", result)
				}
			}
			if request("POST", `{"enabled":false}`, 200) {
				t.Fatal("unable to disable")
			}
			if ok, err := a.retainVisitedBlock(ctx, v); ok || err != nil {
				t.Fatal("disabled preference allowed retention")
			}
			if got, storage, err := a.bRetainedBlock(ctx, target); err != nil || got.Hash != v.Hash || storage != "gateway-raw-segment-v3" {
				t.Fatalf("offline visit missing: %s %v", storage, err)
			}
			if d, err := readIndexRunDocument(a.dataDir); err != nil || d.Configured || len(d.Prepared.Consumers) != 0 {
				t.Fatalf("visit created a hidden track: %+v %v", d.Prepared, err)
			}
		})
	}
}
