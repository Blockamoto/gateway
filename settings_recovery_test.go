package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsRejectInvalidDocument(t *testing.T) {
	for _, body := range []string{"null", "{} {}", "{} garbage", "[]", "{"} {
		t.Run(body, func(t *testing.T) {
			a := listenerTestProfile(t)
			// An invalid document must fail before the storage layer is reached.
			if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			a.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/v1/settings", strings.NewReader(body)))
			if w.Code != http.StatusBadRequest || !a.settings.PrivacyMode || !a.settings.NetworkDisabled {
				t.Fatalf("status %d, privacy %t, offline %t", w.Code, a.settings.PrivacyMode, a.settings.NetworkDisabled)
			}
		})
	}
}

func TestSettingsFailureKeepsLiveChoices(t *testing.T) {
	a := listenerTestProfile(t)
	if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
		t.Fatal(err)
	}
	old := a.settings.StorageCapMB
	w := httptest.NewRecorder()
	a.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/v1/settings", strings.NewReader(`{"storage_cap_mb":5}`)))
	if w.Code != http.StatusInternalServerError || a.settings.StorageCapMB != old || !a.settings.PrivacyMode || !a.settings.NetworkDisabled {
		t.Fatalf("failed save returned %d, cap %d (was %d), privacy %t, offline %t", w.Code, a.settings.StorageCapMB, old, a.settings.PrivacyMode, a.settings.NetworkDisabled)
	}
}

func TestSettingsReplaceCompleteFile(t *testing.T) {
	a := listenerTestProfile(t)
	s := a.settings
	if err := a.saveSettings(s); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(a.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(a.dataDir, "previous.json")
	if err := os.Link(a.settingsPath(), previous); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	s.StorageCapMB = 55
	if err := a.saveSettings(s); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(previous); err != nil || !bytes.Equal(before, got) {
		t.Fatal("save modified the old file in place", err)
	}
	if saved := a.loadSettings(); saved.StorageCapMB != 55 || !saved.NetworkDisabled || !saved.PrivacyMode {
		t.Fatal("saved choices did not survive restart")
	}
}

func TestSettingsControlFailureDoesNotApply(t *testing.T) {
	for _, action := range []string{"pause", "resume", "start", "pause-mounted"} {
		t.Run(action, func(t *testing.T) {
			a := listenerTestProfile(t)
			a.settings.HeadersPaused = action != "pause"
			a.settings.MaintainHeaderMirror = false
			a.settings.PrepareMountedFiles = true
			old := a.settings
			if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			handler, path := a.handleHeaderControl, "/api/v1/headers"
			if action == "pause-mounted" {
				handler, path = a.handleSetup, "/api/v1/setup"
			}
			handler(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"action":"`+action+`"}`)))
			if w.Code != http.StatusInternalServerError {
				t.Fatalf("status %d", w.Code)
			}
			if a.settings.HeadersPaused != old.HeadersPaused || a.settings.MaintainHeaderMirror != old.MaintainHeaderMirror || !a.settings.PrepareMountedFiles || a.coreScanStop {
				t.Fatalf("failed %s changed live settings or scan state", action)
			}
		})
	}
}
