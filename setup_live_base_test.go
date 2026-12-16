package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSetupLiveBaseFollowsCheckedTip(t *testing.T) {
	t.Setenv("GATEWAY_B_PYTHON", "nonexistent")

	for _, raw := range []bool{false, true} {
		t.Run(fmt.Sprintf("raw=%v", raw), func(t *testing.T) {
			a, blocks := transactionRunFixture(t)
			a.settings.NetworkDisabled = false
			a.settings.AwaitingFirstRecipe = true
			a.settings.HeadersPaused = true
			defer a.registerBRecipeRoutes(http.NewServeMux())()
			ctx := context.Background()
			a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
				if !raw {
					t.Error("Headers-only made a body request")
				}
				return blocks[target.Height], nil
			}
			for _, body := range []string{fmt.Sprintf(`{"action":"save","first_recipe":{"headers":true,"blocks":%v}}`, raw), `{"action":"complete"}`} {
				w := httptest.NewRecorder()
				a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
				if w.Code != 200 {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
			}
			if a.settings.HeadersPaused || a.settings.AwaitingFirstRecipe {
				t.Fatal("headers remain paused")
			}
			d := a.indexRunSnapshot()
			if !raw {
				if d.Run != nil || a.settings.AutoHeaderFields != "" || timelineRawBlocksOn(a.dataDir) {
					t.Fatal("wrong headers admission", d)
				}
				return
			}
			if a.settings.AutoHeaderFields != "" || !timelineRawBlocksOn(a.dataDir) {
				t.Fatal("wrong raw admission")
			}
			if d.Run == nil || !d.Run.Request.Consumers[0].Live {
				t.Fatal("no live admission", d)
			}
			defer func() { _, _ = a.controlIndexRun(ctx, d.Run.ID, "pause"); waitRun(t, a) }()
			waitRunCondition(t, a, func(d indexRunDocument) bool { return d.Run.Consumers[0].AddedBlocks >= 1 })
			installBlockOneHeader063(t, a)
			waitRunCondition(t, a, func(d indexRunDocument) bool {
				return d.Run.Consumers[0].Height == 1 && d.Run.Consumers[0].AddedBlocks >= 2
			})
			for h, b := range blocks {
				target, err := a.localBlockTarget(h)
				if err != nil {
					t.Fatal(err)
				}
				actual, _, err := readIndexedRawBody(a.dataDir, target, nil)
				local, localErr := a.tableOpenBlock(ctx, target, false)
				if localErr != nil || local.storage != "gateway-raw-segment-v3" || !bytes.Equal(local.view.verifiedRaw, actual) {
					t.Fatal(h, local.storage, localErr)
				}
				expected, _, proofErr := exactVerifiedBlockPayload(b)
				if err != nil || proofErr != nil || !bytes.Equal(actual, expected) {
					t.Fatal(h, err, proofErr, len(actual), len(expected))
				}
			}

		})
	}
}

func TestSetupRawWindowKeepsRequestsOnCheckedExtension(t *testing.T) {
	a := independentTestApp(t)
	w := &indexRunDownloadWindow{a: a, ctx: context.Background(), localSource: func(blockTarget) bool { return false }}
	defer w.Reset()
	w.Update(a.currentChainAuthority(), []indexRunDownloadRange{{0, 0}})
	first := w.window
	if first == nil {
		t.Fatal("no genesis window")
	}
	installBlockOneHeader063(t, a)
	w.Update(a.currentChainAuthority(), []indexRunDownloadRange{{0, 1}})
	if w.window != first || len(w.known) != 2 {
		t.Fatal("checked extension discarded requests")
	}
	stale := a.currentChainAuthority()
	stale.Hash = genesisHashDisplay
	w.Update(stale, []indexRunDownloadRange{{0, 1}})
	if w.window != nil || len(w.known) != 0 {
		t.Fatal("stale chain kept requests")
	}
}
func TestSetupExplicitPauseAndOffline(t *testing.T) {
	for _, action := range []string{"pause", "offline"} {
		t.Run(action, func(t *testing.T) {
			a := independentTestApp(t)
			defer a.registerBRecipeRoutes(http.NewServeMux())()
			a.settings.AwaitingFirstRecipe = true
			a.settings.HeadersPaused = true
			if action == "pause" {
				w := httptest.NewRecorder()
				a.handleHeaderControl(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"pause"}`)))
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
			} else {
				a.settings.NetworkDisabled = true
			}
			for _, body := range []string{`{"action":"save","first_recipe":{"headers":true,"blocks":true}}`, `{"action":"complete"}`} {
				w := httptest.NewRecorder()
				a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
			}
			if !a.settings.HeadersPaused || a.indexRunSnapshot().Run != nil {
				t.Fatal("overrode explicit user control")
			}
		})
	}
}
