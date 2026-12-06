package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBDexPageRecoverySignals(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	publishBLookupTest(t, a, e, s, blocks[1], func(r *bTrackResult) {
		// Both shared pools back a single authenticated result.
		r.Rows[0].Fields["group"] = json.RawMessage(`"interval"`)
	})
	a.indexRunSourceBlock = func(context.Context, blockTarget, string) (blockView, error) {
		t.Fatal("attempted raw fetch during a saved read")
		return blockView{}, nil
	}
	ctx := context.Background()
	_, unit, found, err := s.Read(ctx, 1, blocks[1].Hash)
	if !found || err != nil {
		t.Fatal(err)
	}
	suffix := "?index=" + e.ID + "&revision=" + e.Revision
	browse := "/api/v1/index/browser" + suffix + "&height=1"
	lookup := "/api/v1/index/lookup" + suffix + "&bottle=amounts&from=1&to=1"
	for _, pool := range []string{"block", "range"} {
		store := s.dexPool(pool == "range")
		path := store.groupPath(0, ".pack")
		original := dexTestFile(t, path)
		for _, scenario := range []string{"missing", "truncated", "checksum"} {
			t.Run(pool+"/"+scenario, func(t *testing.T) {
				miss := lookup + "&value=absent"
				warm := indexInterfaceCall(http.HandlerFunc(a.handleBLookup), "GET", miss, "")
				var result bLookupResult
				if warm.Code != 200 || json.Unmarshal(warm.Body.Bytes(), &result) != nil || result.Total != 0 || result.Covered != 1 {
					t.Fatal(warm.Body)
				}
				t.Cleanup(func() {
					if err := os.WriteFile(path, original, 0600); err != nil {
						t.Error(err)
					}
				})
				status := "damaged"
				switch scenario {
				case "missing":
					status = "missing"
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				case "truncated":
					if err := os.Truncate(path, int64(len(original)-1)); err != nil {
						t.Fatal(err)
					}
				case "checksum":
					changed := bytes.Clone(original)
					changed[0] ^= 1
					if err := os.WriteFile(path, changed, 0600); err != nil {
						t.Fatal(err)
					}
					then := time.Unix(1000000000, 0)
					if err := os.Chtimes(path, then, then); err != nil {
						t.Fatal(err)
					}
				}
				expected := bDexPageProblem{Pool: pool, Height: 1, Status: status}
				_, readUnit, found, err := s.Read(ctx, 1, blocks[1].Hash)
				if !found || readUnit != unit || bDexProblem(err) == nil || *bDexProblem(err) != expected || errors.Is(err, os.ErrNotExist) {
					t.Fatal(found, readUnit, err)
				}
				for _, url := range []string{browse, miss + "&snapshot=" + result.Snapshot, lookup} {
					handler, code := http.HandlerFunc(a.handleBLookup), 409
					if url == browse {
						handler, code = a.handleBTrackBrowser, 200
					}
					w := indexInterfaceCall(handler, "GET", url, "")
					var reply struct {
						Page               bDexPageProblem `json:"dex_page"`
						Raw                string          `json:"raw_availability"`
						State, Error, Unit string
					}
					if w.Code != code || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Page != expected || !strings.Contains(reply.Error, "height 1") || !strings.Contains(reply.Error, pool+"-dex-v1") || strings.ContainsAny(reply.Error, "/\\") || strings.Contains(w.Body.String(), `"matches"`) {
						t.Fatal(w.Code, w.Body)
					}
					if url == browse && (reply.State != "corrupt" || reply.Unit != unit || reply.Raw != "not_checked") {
						t.Fatal(w.Body)
					}
				}
				if data, err := os.ReadFile(path); status == "missing" && !errors.Is(err, os.ErrNotExist) || bytes.Equal(data, original) {
					t.Fatal("read attempted repair", err)
				}
			})
		}
	}
}

func TestBDexErrorBoundaries(t *testing.T) {
	p := bDexPage{Height: 7, Range: true}
	for _, err := range []error{context.Canceled, context.DeadlineExceeded} {
		if bDexReadError(p, err) != err {
			t.Fatal("lost cancellation")
		}
	}
	denied := bDexReadError(p, &os.PathError{Op: "open", Path: "private-profile", Err: os.ErrPermission})
	if bDexProblem(denied).Status != "unreadable" || strings.Contains(denied.Error(), "private-profile") {
		t.Fatal(denied)
	}
}
