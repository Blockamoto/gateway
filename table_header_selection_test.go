package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestTimelineStopAutoSelection(t *testing.T) {
	a := &app{dataDir: t.TempDir(), settings: appSettings{AutoHeaderFields: "active", CoreDisabled: true, HeadersPaused: true}}
	stop := func(epoch string) int {
		w := httptest.NewRecorder()
		a.stopAutomaticHeaderFields(w, httptest.NewRequest("POST", "/api/v1/table/header-fields/stop", strings.NewReader(`{"epoch":"`+epoch+`"}`)))
		return w.Code
	}
	if stop("stale") != 409 || a.settings.AutoHeaderFields != "active" {
		t.Fatal("stale tab modified profile")
	}
	if stop("active") != 200 || a.settings.AutoHeaderFields != "" || !a.settings.HeadersPaused {
		t.Fatal("stop changed header sync")
	}
	if b, e := os.ReadFile(a.settingsPath()); e != nil || strings.Contains(string(b), "auto_header_fields") {
		t.Fatal("selection not retired")
	}
}

func TestSetupExplicitHeaderSelection(t *testing.T) {
	a, _ := transactionRunFixture(t)
	a.settings.NetworkDisabled = false
	a.settings.HeadersPaused = false
	w := httptest.NewRecorder()
	a.handleSetup(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"save","activate":true,"first_recipe":{"headers":true,"hashes":true}}`)))
	if w.Code != 200 || a.settings.AutoHeaderFields != "" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestSetupRawTrackPersistence(t *testing.T) {
	a, _ := transactionRunFixture(t)
	initial := rawTrackFor(a.indexRunSnapshot())
	if initial.Armed || initial.Locked {
		t.Fatal(initial)
	}
	save := func(epoch string, armed string) int {
		w := indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/table/raw-track", `{"epoch":"`+epoch+`","armed":`+armed+`}`)
		return w.Code
	}
	if save(initial.Epoch, "true") != 200 || save(initial.Epoch, "false") != 409 {
		t.Fatal("arm or stale update")
	}
	reopened := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	d := reopened.indexRunSnapshot()
	state := rawTrackFor(d)
	if !state.Armed || state.Locked || d.Run != nil || len(d.Prepared.Consumers) != 1 {
		t.Fatal(d)
	}
	if save(state.Epoch, "false") != 200 || rawTrackFor(a.indexRunSnapshot()).Armed {
		t.Fatal("disarm")
	}
}
