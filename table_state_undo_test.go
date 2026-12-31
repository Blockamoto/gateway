package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resizeUndoTest(t *testing.T, h http.Handler, r coinReport, depth, discard, want int) coinReport {
	t.Helper()
	w := indexInterfaceCall(h, "POST", stateUndoRoute, fmt.Sprintf(`{"review":%q,"depth":%d,"discard":%d,"disable":%t}`, r.UndoReview, depth, discard, depth == 0))
	var out coinReport
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || want == 200 && (json.Unmarshal(w.Body.Bytes(), &out) != nil || out.UndoLimit != depth || out.UndoReview == "") {
		t.Fatalf("undo response %d %s", w.Code, w.Body.String())
	}
	return out
}

func TestStateUndoTrackEmpty(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	p := windowPin(t, a)
	r := currentReply(t, h, "")
	if r.State != "empty" || !r.Derived || r.UndoLimit != 288 || r.UndoMax != 4096 || r.Depth != 0 || !recipeStoreHashValid(r.UndoReview) {
		t.Fatal(r)
	}
	if w := indexInterfaceCall(h, "GET", stateUndoRoute, ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
	for _, body := range []string{`null`, `{}`, `{"depth":-1}`, `{"depth":2,"depth":0}`, `{"other":true}`, `{"depth":0,"discard":0,"review":"` + r.UndoReview + `"}`, `{"depth":10,"review":"` + r.UndoReview + `"}`} {
		if w := indexInterfaceCall(h, "POST", stateUndoRoute, body); w.Code != 400 {
			t.Fatal(w.Code, body)
		}
	}
	resizeUndoTest(t, h, r, 4097, 0, 400)
	resizeUndoTest(t, h, r, -1, 0, 400)
	resizeUndoTest(t, h, r, 300, 1, 409)
	resizeUndoTest(t, h, r, 288, 0, 200)
	if _, e := os.Stat(statePath(p)); !os.IsNotExist(e) {
		t.Fatal("read or no-op created the database", e)
	}
	saved := resizeUndoTest(t, h, r, 7, 0, 200)
	if saved.State != "empty" || saved.Height != -1 || saved.Rows != 0 || saved.Depth != 0 || saved.Earliest != -1 || saved.UndoReview == r.UndoReview {
		t.Fatal(saved)
	}
	resizeUndoTest(t, h, r, 6, 0, 409)
	if b, e := p.transactionBook(); e != nil || len(b.Ranges) != 0 || len(b.Columns) != 0 || len(b.Spends.Pieces) != 0 || len(b.States) != 1 {
		t.Fatal("depth created history or failed to register the state owner", e)
	}
	stateFillSources(t, a, blocks, -1)
	buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	v := currentReply(t, h, "")
	if v.State != "ready" || v.Depth != 7 || v.UndoLimit != 7 || v.Earliest != 163 || v.Height != 170 || v.Rows != 171 || *v.Total != 850000000000 {
		t.Fatal(v)
	}
	resizeUndoTest(t, h, saved, 6, 0, 409)
}

func TestStateUndoDepthKeepsPositionsAndOfflineRecovery(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	p := buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); e != nil {
		t.Fatal(e)
	}
	orig := currentReply(t, h, "")
	if orig.Depth != 170 || orig.UndoLimit != 288 || orig.Earliest != 0 || !orig.Current {
		t.Fatal(orig)
	}
	check := func(d int, earliest int64) {
		v := currentReply(t, h, "")
		if v.UndoLimit != d || v.Earliest != earliest || v.Depth != 170-earliest || v.Height != orig.Height || v.Rows != orig.Rows || *v.Total != *orig.Total || v.Hash != orig.Hash || !v.Current {
			t.Fatal(v)
		}
		if e := p.readCoins(t.Context(), func(db *tableStateDB, head stateHead) error {
			it := db.db.NewIterator(nil, nil)
			defer it.Release()
			var frames, logs, keys, headers int
			for it.Next() {
				k := it.Key()
				if len(k) == 36 {
					keys++
					if len(it.Value()) != 6 {
						t.Fatal("position replaced")
					}
				}
				if len(k) == 5 {
					if k[0] == 'u' {
						logs++
					} else if k[0] == 'f' && k[1]&0x80 != 0 {
						if len(it.Value()) != 80 {
							t.Fatal("incorrect recovery header length")
						}
						headers++
					} else if k[0] == 'f' {
						frames++
					}
				}
			}
			if keys != 171 || logs != int(170-earliest) || frames != logs+1 || headers != logs {
				t.Fatal(keys, logs, frames, headers)
			}
			b, e := newStateBatch(db.db, head, head.Policy)
			if e != nil {
				return e
			}
			for j := 0; j < logs; j++ {
				if e = b.rewind(t.Context()); e != nil {
					return e
				}
				if j == 0 && b.head.tip().Rows != 169 {
					t.Fatal("missing restored output", b.head.tip())
				}
			}
			if e = b.rewind(t.Context()); !errors.Is(e, errStateBranch) {
				t.Fatal("went past available recovery", e)
			}
			return it.Error()
		}); e != nil {
			t.Fatal(e)
		}
	}
	resizeUndoTest(t, h, orig, 9, 0, 409)
	check(288, 0)
	short := resizeUndoTest(t, h, orig, 9, 161, 200)
	check(9, 161)
	resizeUndoTest(t, h, orig, 9, 161, 409)
	long := resizeUndoTest(t, h, short, 4096, 0, 200)
	check(4096, 161)
	off := resizeUndoTest(t, h, long, 0, 9, 200)
	check(0, 170)
	resizeUndoTest(t, h, off, 288, 0, 200)
	check(288, 170)
	v := chainStateReply(t, h, chainStateQuery{})
	if !v.Current || v.Page == nil || len(v.Page.Entries) != 25 {
		t.Fatal(v)
	}
}

func TestStateUndoEmptyManifestRejectsStrayRecords(t *testing.T) {
	db := stateMemory(t)
	b, e := newStateBatch(db, stateHead{}, transactionsPolicy(288))
	if e != nil {
		t.Fatal(e)
	}
	if e = b.resizeUndo(12); e != nil {
		t.Fatal(e)
	}
	h := stateCommitTest(t, db, b)
	if h.tip().Height != -1 || !h.configuredOnly() {
		t.Fatal(h)
	}
	if e = db.Put(undoKey(1), []byte{1}, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = readStateHead(db); !errors.Is(e, errStateData) {
		t.Fatal("unanchored records accepted", e)
	}
}

func TestStateUndoChangeWhileFollowing(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	fieldHeaders(t, a, headers, 169)
	cmd := fieldRunRequest{Action: "start"}
	for _, id := range []string{locatorSpenders, transactionsValue, transactionsScript} {
		cmd.Tracks = append(cmd.Tracks, fieldSelect(t, a, id, 0, 169, true))
	}
	fieldPost(t, h, cmd, 200)
	live := func(at int64) *fieldRunView {
		return fieldWait(t, a, func(v *fieldRunView) bool {
			if v.State != "following" || len(v.Tracks) != 3 {
				return false
			}
			for _, tr := range v.Tracks {
				if tr.Through != at {
					return false
				}
			}
			return currentReply(t, h, "").Height == at
		})
	}
	baseline := live(169)
	first := currentReply(t, h, "")
	if !first.Current || first.Depth != 169 || first.UndoLimit != 288 {
		t.Fatal(first)
	}
	short := resizeUndoTest(t, h, first, 3, 166, 200)
	if short.Earliest != 166 || short.Depth != 3 {
		t.Fatal(short)
	}
	review := resizeUndoTest(t, h, short, 7, 0, 200)
	fieldHeaders(t, a, headers, 170)
	if live(170).ID != baseline.ID {
		t.Fatal("undo changed the active run")
	}
	resizeUndoTest(t, h, review, 1, 2, 409)
	v := currentReply(t, h, "")
	if !v.Current || v.Height != 170 || v.Rows != 171 || v.UndoLimit != 7 || v.Depth != 4 || v.Earliest != 166 {
		t.Fatal(v)
	}
	// A chain change invalidates a reduction even if the stored head has not changed yet.
	fieldPost(t, h, fieldRunRequest{Action: "pause", Previous: baseline.ID}, 200)
	fieldHeaders(t, a, headers, 169)
	bad := currentReply(t, h, "")
	if bad.State != "recovery" || bad.UndoReview != "" {
		t.Fatal(bad)
	}
	resizeUndoTest(t, h, v, 0, 4, 409)
	fieldHeaders(t, a, headers, 170)
	kept := currentReply(t, h, "")
	if kept.UndoReview != v.UndoReview || kept.Depth != 4 {
		t.Fatal(kept)
	}
}

func TestStateUndoOffBeforeFirstBlock(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	r := currentReply(t, h, "")
	resizeUndoTest(t, h, r, 0, 0, 200)
	stateFillSources(t, a, blocks, -1)
	buildOutputTracks(t, a, 169, locatorSpenders, transactionsValue, transactionsScript)
	off := currentReply(t, h, "")
	if off.Height != 169 || off.Rows != 169 || off.Earliest != 169 || off.UndoLimit != 0 || off.Depth != 0 {
		t.Fatal(off)
	}
	resizeUndoTest(t, h, off, 288, 0, 200)
	buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	on := currentReply(t, h, "")
	if !on.Current || on.Rows != 171 || on.Earliest != 169 || on.UndoLimit != 288 || on.Depth != 1 {
		t.Fatal(on)
	}
}

func TestStateUndoLimitsBelongToOneLocalIndex(t *testing.T) {
	a, _, _ := readyFixture(t, 2)
	b, _, _ := readyFixture(t, 2)
	h1, h2 := fieldTest(t, a), fieldTest(t, b)
	r := currentReply(t, h1, "")
	resizeUndoTest(t, h2, r, 1, 0, 409)
	body := "{\"review\":\"" + r.UndoReview + "\",\"depth\":1,\"discard\":0}"
	for _, header := range []string{"Origin", "Content-Type", "X-Forwarded-For"} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9090"+stateUndoRoute, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:9090")
		req.Header.Set(header, map[string]string{"Origin": "https://other.invalid", "Content-Type": "text/plain", "X-Forwarded-For": "192.0.2.5"}[header])
		w := httptest.NewRecorder()
		h1.ServeHTTP(w, req)
		if w.Code != 403 && w.Code != 400 {
			t.Fatal(header, w.Code, w.Body.String())
		}
	}
	for _, owner := range []*app{a, b} {
		if _, err := os.Stat(statePath(windowPin(t, owner))); !os.IsNotExist(err) {
			t.Fatal("unexpected write", err)
		}
	}
}
