package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const testBatchRoute = "/api/v1/table/raw-track/retain"

func rawBatchPayload(t *testing.T, a *app, from, to int64) string {
	t.Helper()
	if err := a.saveSetupRetention(true, a.indexRunSnapshot().Revision); err != nil {
		t.Fatal(err)
	}
	first, err := a.blockHashTarget(from)
	if err != nil {
		t.Fatal(err)
	}
	last, err := a.blockHashTarget(to)
	if err != nil {
		t.Fatal(err)
	}
	epoch := rawTrackFor(a.indexRunSnapshot()).Epoch
	return fmt.Sprintf(`{"epoch":%q,"from":%d,"to":%d,"from_hash":%q,"to_hash":%q,"allow_peers":true}`, epoch, from, to, first.HashDisplay, last.HashDisplay)
}

func TestTableRawBatchBoundsAndLock(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	body := rawBatchPayload(t, a, 0, 1)
	post := func(b string, status int) string {
		t.Helper()
		w := indexInterfaceCall(h, "POST", testBatchRoute, b)
		if w.Code != status {
			t.Fatalf("wanted %d got %d: %s", status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	post(strings.Replace(body, `"to":1`, `"to":32`, 1), 400)
	post(strings.Replace(body, `"from":0`, `"from":2`, 1), 400)
	post(strings.Replace(body, `"from":0,`, "", 1), 400)
	post(strings.Replace(body, `"from":0`, `"from":0,"height":0`, 1), 400)
	post(strings.Replace(body, "true", "false", 1), 400)
	post(strings.Replace(body, `"epoch":"`, `"epoch":"9`, 1), 409)
	post(strings.Replace(body, genesisHashDisplay, strings.Repeat("0", 64), 1), 409)
	epoch := rawTrackFor(a.indexRunSnapshot()).Epoch
	for _, state := range []string{"running", "paused", "waiting"} {
		a.rawRange.run.State = state
		post(body, 409)
		post(fmt.Sprintf(`{"epoch":%q,"height":0,"block_hash":%q}`, epoch, genesisHashDisplay), 409)
	}
	a.rawRange.run.State = ""
	rawWindowReceipt(t, a, 0, nil)
	var result struct {
		From, To int64
		FromHash string `json:"from_hash"`
		ToHash   string `json:"to_hash"`
		Retained bool
	}
	last, _ := a.blockHashTarget(1)
	if err := json.Unmarshal([]byte(post(body, 200)), &result); err != nil || !result.Retained || result.From != 0 || result.To != 1 || result.FromHash != genesisHashDisplay || result.ToHash != last.HashDisplay {
		t.Fatal(result, err)
	}
	size := func() int64 {
		r, err := rawSegmentReceiptAt(context.Background(), a.dataDir, last)
		if err != nil || r == nil {
			t.Fatal(err)
		}
		st, err := os.Stat(rawSegmentPath(a.dataDir, r.Segment.File))
		if err != nil {
			t.Fatal(err)
		}
		return st.Size()
	}
	before := size()
	post(body, 200)
	if before != size() {
		t.Fatal("saved the same bodies twice")
	}
}

func TestTableRawBatchRetryAndCancel(t *testing.T) {
	for _, mode := range []string{"retry", "cancel", "locked"} {
		t.Run(mode, func(t *testing.T) {
			a, peer, bodies, _ := tablePeerFixture(t)
			h := indexInterfaceHandler(a)
			body := rawBatchPayload(t, a, 1, 2)
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			req := httptest.NewRequest("POST", "http://127.0.0.1:9090"+testBatchRoute, strings.NewReader(body)).WithContext(ctx)
			req.RemoteAddr = "127.0.0.1:50000"
			req.Header.Set("Origin", "http://127.0.0.1:9090")
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { h.ServeHTTP(w, req); close(done) }()
			observed := map[int]bool{}
			for i := 0; i < 2; i++ {
				m, err := readMessage(peer)
				if err != nil {
					t.Fatal(err)
				}
				for _, height := range []int{1, 2} {
					if bytes.Equal(m.payload, sessionRepairBlockRequest(bodies[height])) {
						observed[height] = true
					}
				}
			}
			if len(observed) != 2 {
				t.Fatal(observed)
			}
			if err := writeMessage(peer, "block", bodies[1]); err != nil {
				t.Fatal(err)
			}
			first, _ := a.blockHashTarget(1)
			for {
				receipt, err := rawSegmentReceiptAt(ctx, a.dataDir, first)
				if err != nil {
					t.Fatal(err)
				}
				if receipt != nil {
					break
				}
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				time.Sleep(5 * time.Millisecond)
			}
			if mode == "cancel" {
				cancel()
			} else {
				if mode == "locked" {
					a.rawRange.mu.Lock()
					a.rawRange.run.State = "paused"
					a.rawRange.mu.Unlock()
				}
				peer.Close()
			}
			if mode == "retry" {
				// Let the transport fail and the handler enter backoff.
				select {
				case <-done:
					t.Fatal("gave up before reconnect:", w.Body.String())
				case <-time.After(200 * time.Millisecond):
				}
				if err := <-tablePeerReplies(rawWindowPeer(t, a), bodies[2]); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(6 * time.Second):
				t.Fatal("batch failed to settle")
			}
			rawWindowReceipt(t, a, 1, bodies[1])
			if mode == "retry" {
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
				rawWindowReceipt(t, a, 2, bodies[2])
			} else {
				if w.Code != 409 {
					t.Fatal(w.Code, w.Body.String())
				}
				rawWindowReceipt(t, a, 2, nil)
			}
			rawWindowReceipt(t, a, 3, nil)
		})
	}
}
