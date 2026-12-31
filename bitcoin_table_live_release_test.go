package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"./internal/testlink"
	"./internal/updateapply"
)

// Interrupt between the head publication and cleanup, then restart without
// a cached cursor. Recovery must work even if an earlier unlink succeeded.
func TestTableLiveWindowInterruptedRelease(t *testing.T) {
	for _, removed := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("removed%d", removed), func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			h := indexInterfaceHandler(a)
			p := windowPin(t, a)
			fields := []string{"header", "block"}
			row := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			receipt := windowReceipt(t, h, row)
			stored, err := p.readHead(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			old, ref, err := stored.openChunk(ctx, p, 0)
			if err != nil {
				t.Fatal(err)
			}
			mark := tableSegmentCheck{live: stored.liveSeed(), checked: stored.segments(), through: stored.Through, bytes: stored.Bytes}
			mark.note(ref, old)
			next, err := a.collectBitcoinFields(ctx, newBitcoinFieldMeta(1, 1, stored.Plan.Fields), nil)
			if err != nil {
				t.Fatal(err)
			}
			data, err := next.encodeSegment()
			if err != nil {
				t.Fatal(err)
			}
			last := hash256(headers[80:160])
			stored.Plan.To, stored.Plan.ToHash = 1, reverseHex(last[:])
			s := newTableSegments(a)
			if err = s.appendWindow(ctx, p, &stored, &mark, next, data); err != nil {
				t.Fatal(err)
			}
			if stored.Window.Pending == nil {
				t.Fatal("missing interrupted release record")
			}
			files, err := p.windowReleases(ctx, &stored, true)
			if err != nil || len(files) != 2 {
				t.Fatal(files, err)
			}
			for _, file := range files[:removed] {
				if err = p.releaseWindowFile(ctx, file); err != nil {
					t.Fatal(err)
				}
			}
			cold := indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
			pending := liveList(t, cold).Sources[0]
			if pending.State != "resume" || pending.From != 1 || pending.To != 1 || pending.ID != row.ID {
				t.Fatal(pending)
			}
			liveCall(t, cold, pending.step("verify"), 409)
			if liveList(t, cold).Sources[0].State != "resume" {
				t.Fatal("read-only verification consumed a pending Live release")
			}
			expired := []string{filepath.Join(p.liveRunsDir(), receipt.ID+".bin"), p.segmentBlobPath(ref.Hash)}
			for i, path := range expired {
				if _, err = os.Stat(path); (i < removed) != os.IsNotExist(err) {
					t.Fatal("listing modified expired data", i, err)
				}
			}
			finished := liveCall(t, cold, pending.step("resume"), 200)
			if finished.Revision != pending.Revision || finished.State != "ready" {
				t.Fatal(finished)
			}
			nextHead, err := p.readHead(row.ID)
			if err != nil || nextHead.Window.Pending != nil {
				t.Fatal("still pending", err)
			}
			for _, path := range expired {
				if _, err = os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("expired file remains", err)
				}
			}
			if got := liveList(t, cold); len(got.Runs) != 0 || len(got.Sources) != 1 {
				t.Fatal(got)
			}
			scanRequest(t, cold, finished, "&scope=scan&height=1&parts=block", 200)
		})
	}
}

func TestTableLiveWindowRefusesAmbiguousOwnership(t *testing.T) {
	for _, issue := range []string{"damaged manifest", "ambiguous name", "invalid receipt", "foreign receipt", "invalid digest", "bad anchor", "linked receipt", "linked receipt parent"} {
		t.Run(issue, func(t *testing.T) {
			a, headers := tableBodyFixture(t, 2)
			h := indexInterfaceHandler(a)
			p := windowPin(t, a)
			fields := []string{"header", "block"}
			src := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			receipt := windowReceipt(t, h, src)
			prior, err := p.readHead(src.ID)
			if err != nil {
				t.Fatal(err)
			}
			block := p.segmentBlobPath(prior.Tail[0].Hash)
			calculation := filepath.Join(p.liveRunsDir(), receipt.ID+".bin")
			foreign := recipeStoreHash([]byte("unrelated"))
			var filename string
			switch issue {
			case "damaged manifest":
				filename = p.segmentHeadPath(foreign)
			case "ambiguous name":
				filename = filepath.Join(p.segmentsDir(), "unknown.HEAD")
			case "invalid receipt":
				filename = filepath.Join(p.liveRunsDir(), foreign+".bin")
			case "foreign receipt":
				// Simulate a validly encoded receipt using another field's
				// name and this source. It cannot authorise any release.
				wrong := makeRunExample("fields", foreign+"@0", src.ToHash, 0)
				row, _, err := parseTableRun([]byte(requestSegmentRun(wrong, "", src)))
				if err != nil {
					t.Fatal(err)
				}
				data, err := row.encode()
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(p.liveRunsDir(), row.ID+".bin")
				if err = os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
						t.Error("foreign receipt changed", err)
					}
				})
			case "invalid digest":
				rewriteSegmentSameTime(t, block, 30)
			case "bad anchor":
				if err = os.WriteFile(a.headersPath, headers[:80], 0600); err != nil {
					t.Fatal(err)
				}
			case "linked receipt", "linked receipt parent":
				path := calculation
				if issue == "linked receipt parent" {
					path = p.liveRunsDir()
				}
				outside := filepath.Join(t.TempDir(), "saved")
				if err = os.Rename(path, outside); err != nil {
					t.Fatal(err)
				}
				testlink.Make(t, outside, path)
				if err = updateapply.CheckPath(calculation); err == nil {
					t.Fatal("linked receipt path accepted")
				}
				if path != calculation {
					outside = filepath.Join(outside, filepath.Base(calculation))
				}
				original, err := os.ReadFile(outside)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if got, e := os.ReadFile(outside); e != nil || !bytes.Equal(got, original) {
						t.Error("linked receipt target changed", e)
					}
				})
				if recipeStoreHash(original) != receipt.Revision {
					t.Fatal("fixture no longer has the correct receipt digest")
				}
				file := tableWindowFile{id: receipt.ID, digest: receipt.Revision, receipt: true}
				if err = p.releaseWindowFile(context.Background(), file); err == nil {
					t.Fatal("direct unlink accepted a linked receipt")
				}
			}
			if filename != "" {
				if err = os.WriteFile(filename, []byte("not a valid owner"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			w := indexInterfaceCall(h, "POST", tableLiveRoute, windowBody(headers, 0, 1, fields, src.Revision, 1, src.Owner))
			if w.Code != 409 && w.Code != 503 {
				t.Fatal("incorrect status", w.Code, w.Body.String())
			}
			after, err := p.readHead(src.ID)
			if err != nil || after.Checksum != prior.Checksum {
				t.Fatal("bad evidence advanced the window", err)
			}
			for _, path := range []string{block, calculation} {
				if _, err = os.Lstat(path); err != nil {
					t.Fatal("deleted user data", path, err)
				}
			}
		})
	}
}

func TestTableLiveWindowFolderAndObjectGuards(t *testing.T) {
	a, headers := tableBodyFixture(t, 1)
	selected := t.TempDir()
	if _, err := setGatewayIndexFolder(a.dataDir, selected); err != nil {
		t.Fatal(err)
	}
	h := indexInterfaceHandler(a)
	row := liveCall(t, h, windowBody(headers, 0, 0, []string{"header", "block"}, "", 1, genesisHashDisplay), 200)
	p := windowPin(t, a)
	head, err := p.readHead(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	ref := head.Tail[0]
	file := tableWindowFile{id: ref.Hash, digest: ref.Hash}
	ctx := context.Background()
	other := t.TempDir()
	wrong := p
	wrong.info, err = os.Stat(other)
	if err != nil {
		t.Fatal(err)
	}
	if err = wrong.releaseWindowFile(ctx, file); err == nil {
		t.Fatal("ignored folder identity")
	}
	notLive := p
	notLive.live = false
	if err = notLive.releaseWindowFile(ctx, file); err == nil {
		t.Fatal("accepted finite storage")
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if err = p.releaseWindowFile(canceled, file); err == nil {
		t.Fatal("cancelled release succeeded")
	}
	path := p.segmentBlobPath(ref.Hash)
	rewriteSegmentSameTime(t, path, 19)
	if err = p.releaseWindowFile(ctx, file); err == nil {
		t.Fatal("removed changed object")
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestTableLiveWindowChecksSealedPages(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	handler := indexInterfaceHandler(a)
	p := windowPin(t, a)
	fields := []string{"header", "block"}
	src := liveCall(t, handler, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
	initial, err := p.readHead(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	shared := initial.Tail[0]
	// A sealed unlimited page owns the same first block. Later references
	// are synthetic. Its tail alone cannot reveal the shared object.
	plan := initial.Plan
	plan.To = tableSegmentPageSize - 1
	other := tableSegmentHead{Plan: plan, Through: plan.To, Tip: plan.ToHash, Live: plan.liveID()}
	refs := make([]tableSegmentRef, tableSegmentPageSize)
	for i := range refs {
		refs[i] = tableSegmentRef{int64(i), int64(i), genesisHashDisplay, 1, ""}
		if i == 0 {
			refs[i] = shared
		}
		other.Bytes += refs[i].Bytes
		other.Live = tableLiveNext(other.Live, refs[i])
	}
	ctx := context.Background()
	seal := func(raw []byte) {
		t.Helper()
		digest, err := p.writeSegmentObject(ctx, raw)
		if err != nil {
			t.Fatal(err)
		}
		other.Pages = []string{digest}
		if err = p.writeHead(ctx, &other); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := json.Marshal(refs)
	seal(bytes.Replace(raw, []byte(`"From":0`), []byte(`"From":0,"From":0`), 1))
	body := windowBody(headers, 0, 1, fields, src.Revision, 1, src.Owner)
	liveCall(t, handler, body, 503)
	after, err := p.readHead(src.ID)
	if err != nil || after.Checksum != initial.Checksum {
		t.Fatal("ambiguous page allowed a release", err)
	}
	seal(raw)
	liveCall(t, handler, body, 200)
	if _, ref, err := other.openChunk(ctx, p, 0); err != nil || ref != shared {
		t.Fatal("lost the sealed page's block", err)
	}
}

func TestTableLiveWindowPinnedReceiptDirectory(t *testing.T) {
	a, headers := tableBodyFixture(t, 1)
	h := indexInterfaceHandler(a)
	src := liveCall(t, h, windowBody(headers, 0, 0, []string{"header", "block"}, "", 1, genesisHashDisplay), 200)
	receipt := windowReceipt(t, h, src)
	dir := windowPin(t, a).liveRunsDir()
	ctx, cancel := context.WithCancel(context.Background())
	catalogue, err := windowCatalogue(ctx, dir, ".bin", tableLiveMaxRuns)
	cancel()
	if err != nil || len(catalogue.ids) != 1 || catalogue.ids[0] != receipt.ID {
		t.Fatal("wrong receipt catalogue", err)
	}
	if _, err := windowCatalogue(ctx, dir, ".bin", tableLiveMaxRuns); err != context.Canceled {
		t.Fatal("cancelled receipt scan continued", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if row, err := readWindowReceipt(root, receipt.ID); err != nil || row.Revision != receipt.Revision {
		root.Close()
		t.Fatal("wrong receipt", err)
	}
	rewriteSegmentSameTime(t, filepath.Join(dir, receipt.ID+".bin"), int(receipt.Bytes)-1)
	row, err := readWindowReceipt(root, receipt.ID)
	root.Close()
	if err == nil && row.State != "damaged" {
		t.Fatal("changed receipt accepted")
	}
	if err = os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = catalogue.check(); err == nil {
		t.Fatal("replaced receipt directory accepted")
	}
}

// Simulate an unavailable or interrupted download over the local pipe. No
// public Bitcoin peer or real profile is involved.
func TestTableLiveWindowPeerInterruption(t *testing.T) {
	for _, reason := range []string{"cancel", "reorganisation", "disconnect"} {
		t.Run(reason, func(t *testing.T) {
			a, peer, blocks, headers := tablePeerFixture(t)
			installTableBody(t, a, blocks[0])
			_, h := tablePeerRoutes(a)
			fields := []string{"header", "block"}
			head := liveCall(t, h, windowBody(headers, 0, 0, fields, "", 1, genesisHashDisplay), 200)
			p := windowPin(t, a)
			before, err := p.readHead(head.ID)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			payload := tableAllowPeers(windowBody(headers, 0, 1, fields, head.Revision, 1, head.Owner))
			r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9090"+tableLiveRoute, strings.NewReader(payload)).WithContext(ctx)
			r.RemoteAddr = "127.0.0.1:50000"
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "http://127.0.0.1:9090")
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { h.ServeHTTP(w, r); close(done) }()
			message, err := readMessage(peer)
			if err != nil || message.command != "getdata" || !bytes.Equal(message.payload, sessionRepairBlockRequest(blocks[1])) {
				t.Fatal("wrong peer request", err)
			}
			switch reason {
			case "cancel":
				cancel()
			case "disconnect":
				peer.Close()
			case "reorganisation":
				a.headerChainMu.Lock()
				err = os.WriteFile(a.headersPath, headers[:80], 0600)
				a.headerChainMu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
				if err = writeMessage(peer, "block", blocks[1]); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(8 * time.Second):
				t.Fatal("failed peer call did not unwind")
			}
			after, err := p.readHead(head.ID)
			if w.Code == 200 || err != nil || after.Checksum != before.Checksum {
				t.Fatal("peer failure displaced the last good block", w.Code, err)
			}
			if _, err = os.Stat(p.segmentBlobPath(before.Tail[0].Hash)); err != nil {
				t.Fatal(err)
			}
		})
	}
}
