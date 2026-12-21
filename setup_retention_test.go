package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSetupSharedRawBlocks(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	zero := int64(0)
	start := a.indexRunSnapshot()
	start.Prepared = indexRunRequest{In: &zero, Consumers: []indexRunSelection{{Index: "my-recipe", Recipe: true, Armed: true}}}
	a.indexRunState = start
	var err error
	if err = a.saveSetupRetention(true, start.Revision); err != nil {
		t.Fatal(err)
	}
	if err = a.saveSetupRetention(false, start.Revision); err == nil {
		t.Fatal("stale setup overwrote timeline")
	}
	restarted := &app{dataDir: a.dataDir}
	d := restarted.indexRunSnapshot()
	r := setupRetentionFor(d)
	if !r.Enabled || r.Locked || d.Prepared.In == nil || *d.Prepared.In != 0 {
		t.Fatalf("lost saved intent: %+v", d)
	}
	if h, ok := runSelection(d.Prepared, "my-recipe"); !ok || !h.Armed {
		t.Fatal("lost recipe")
	}
	if err = restarted.saveSetupRetention(false, r.Revision); err != nil {
		t.Fatal(err)
	}
	d = restarted.indexRunSnapshot()
	if setupRetentionFor(d).Enabled {
		t.Fatal("did not disarm")
	}
	d.Run = &indexRunRecord{State: "paused", Request: start.Prepared}
	restarted.indexRunState = d
	if err = restarted.saveSetupRetention(true, d.Revision); err == nil {
		t.Fatal("edited a paused run")
	}
}

func saveSetupRecipeRequest(a *app, revision uint64, raw bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	body := fmt.Sprintf(`{"action":"save","revision":%d,"first_recipe":{"headers":true,"blocks":%t,"fullHistory":%t}}`, revision, raw, raw)
	a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
	return w
}

func TestSetupRecipeStaleTabPreservesTimeline(t *testing.T) {
	for _, armed := range []bool{false, true} {
		t.Run(fmt.Sprintf("armed=%t", armed), func(t *testing.T) {
			a := independentTestApp(t)
			a.settings.NetworkDisabled = true
			start := a.indexRunSnapshot()
			in, out := int64(2), int64(7)
			a.indexRunState.Prepared = indexRunRequest{In: &in, Out: &out, Consumers: []indexRunSelection{
				{Index: "other-recipe", Armed: true, Recipe: true},
			}}
			if err := a.saveSetupRetention(armed, start.Revision); err != nil {
				t.Fatal(err)
			}
			current := a.indexRunSnapshot()
			if w := saveSetupRecipeRequest(a, start.Revision, !armed); w.Code != http.StatusConflict {
				t.Fatalf("stale save returned %d, want conflict", w.Code)
			}
			unversioned := httptest.NewRecorder()
			body := fmt.Sprintf(`{"action":"save","first_recipe":{"headers":true,"blocks":%t}}`, !armed)
			a.handleSetup(unversioned, httptest.NewRequest("POST", "/", strings.NewReader(body)))
			if unversioned.Code != http.StatusConflict {
				t.Fatalf("unversioned edit of a prepared Timeline returned %d", unversioned.Code)
			}
			if _, err := os.Stat(a.setupPath()); !os.IsNotExist(err) {
				t.Fatalf("stale save wrote setup progress: %v", err)
			}
			check := func(want bool, revision uint64) {
				t.Helper()
				restarted := &app{dataDir: a.dataDir}
				for _, d := range []indexRunDocument{a.indexRunSnapshot(), restarted.indexRunSnapshot()} {
					p := d.Prepared
					other, ok := runSelection(p, "other-recipe")
					if d.Error != "" || d.Revision != revision || d.Run != nil || setupRetentionFor(d).Enabled != want ||
						!ok || !other.Armed || p.In == nil || *p.In != in || p.Out == nil || *p.Out != out {
						t.Fatalf("unexpected Timeline state: %+v", d)
					}
				}
			}
			check(armed, current.Revision)
			if w := saveSetupRecipeRequest(a, current.Revision, !armed); w.Code != http.StatusOK {
				t.Fatalf("fresh save returned %d: %s", w.Code, w.Body.String())
			}
			check(!armed, current.Revision+1)
		})
	}
}

func TestSetupEnterRejectsAnotherTabsRecipe(t *testing.T) {
	a := independentTestApp(t)
	a.settings.NetworkDisabled = true
	a.settings.Onboarded = false
	start := a.indexRunSnapshot().Revision
	if w := saveSetupRecipeRequest(a, start, false); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	reviewed := a.indexRunSnapshot().Revision
	if w := saveSetupRecipeRequest(a, reviewed, true); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	complete := func(revision uint64) int {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"action":"complete","revision":%d}`, revision)
		a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		return w.Code
	}
	if code := complete(reviewed); code != http.StatusConflict || a.settings.Onboarded || a.readSetup().Completed {
		t.Fatalf("stale Enter accepted another tab's choice: %d", code)
	}
	current := a.indexRunSnapshot()
	if !setupRetentionFor(current).Enabled || current.Run != nil {
		t.Fatalf("stale Enter modified the prepared selection: %+v", current)
	}
	if code := complete(current.Revision); code != http.StatusOK || !a.settings.Onboarded || !a.readSetup().Completed {
		t.Fatalf("fresh Enter failed: %d", code)
	}
}

func TestSetupRecipeWriteFailures(t *testing.T) {
	t.Run("setup", func(t *testing.T) {
		a := independentTestApp(t)
		a.settings.NetworkDisabled = true
		initial := a.indexRunSnapshot()
		if err := os.Mkdir(a.setupPath(), 0700); err != nil {
			t.Fatal(err)
		}
		if w := saveSetupRecipeRequest(a, initial.Revision, true); w.Code != http.StatusInternalServerError {
			t.Fatalf("unwritable progress returned %d", w.Code)
		}
		restarted := &app{dataDir: a.dataDir}
		for _, d := range []indexRunDocument{a.indexRunSnapshot(), restarted.indexRunSnapshot()} {
			if d.Error != "" || d.Revision != initial.Revision || d.Run != nil || setupRetentionFor(d).Enabled {
				t.Fatalf("failed save changed Timeline: %+v", d)
			}
		}
	})
	t.Run("timeline", func(t *testing.T) {
		a := independentTestApp(t)
		a.settings.NetworkDisabled = true
		initial := a.indexRunSnapshot()
		const old = `{"schema":2, "stage":4, "future":"keep this"}`
		if err := os.WriteFile(a.setupPath(), []byte(old), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(indexRunPath(a.dataDir), 0700); err != nil {
			t.Fatal(err)
		}
		if w := saveSetupRecipeRequest(a, initial.Revision, true); w.Code != http.StatusInternalServerError {
			t.Fatalf("unwritable Timeline returned %d", w.Code)
		}
		if b, err := os.ReadFile(a.setupPath()); err != nil || string(b) != old {
			t.Fatalf("prior progress lost: %q, %v", b, err)
		}
		if d := a.indexRunSnapshot(); d.Revision != initial.Revision || d.Run != nil || setupRetentionFor(d).Enabled {
			t.Fatalf("failed save changed Timeline: %+v", d)
		}
	})
}
