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
	if saved := mustLoadSettings(t, a); saved.StorageCapMB != 55 || !saved.NetworkDisabled || !saved.PrivacyMode {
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

func TestSetupCompletionFailureCanResume(t *testing.T) {
	a := listenerTestProfile(t)
	before := []byte(`{"schema":2,"stage":4,"flow_stage":1,"browser":"edge","profile":"Profile 2","future_field":42}`)
	if err := os.WriteFile(a.setupPath(), before, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
		t.Fatal(err)
	}
	complete := func() int {
		w := httptest.NewRecorder()
		a.handleSetup(w, httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(`{"action":"complete"}`)))
		return w.Code
	}
	if status := complete(); status != http.StatusInternalServerError {
		t.Fatalf("failed completion returned %d", status)
	}
	after, err := os.ReadFile(a.setupPath())
	if err != nil || !bytes.Equal(after, before) || a.settings.Onboarded || a.readSetup().Completed {
		t.Fatalf("failed completion changed progress: onboarded=%t completed=%t read=%v", a.settings.Onboarded, a.readSetup().Completed, err)
	}
	if err := os.Remove(a.settingsPath()); err != nil {
		t.Fatal(err)
	}
	if status := complete(); status != http.StatusOK {
		t.Fatalf("retry returned %d", status)
	}
	restarted := &app{dataDir: a.dataDir}
	saved := mustLoadSettings(t, restarted)
	p := restarted.readSetup()
	if !p.Completed || p.Profile != "Profile 2" || !saved.Onboarded || !saved.NetworkDisabled || !saved.PrivacyMode {
		t.Fatal("retry did not survive restart")
	}
}

func TestSetupCompletionFailureWithoutPriorProgress(t *testing.T) {
	a := listenerTestProfile(t)
	if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.handleSetup(w, httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(`{"action":"complete"}`)))
	if _, err := os.Stat(a.setupPath()); !os.IsNotExist(err) || a.settings.Onboarded || w.Code != http.StatusInternalServerError {
		t.Fatalf("failed completion left progress behind: status %d, stat %v", w.Code, err)
	}
}

func TestSettingsOlderFormPreservesNetworkChoices(t *testing.T) {
	a := listenerTestProfile(t)
	a.settings.HeadersPaused = true
	a.settings.Onboarded = true
	post := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		a.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/v1/settings", strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("settings status %d", w.Code)
		}
	}
	post(`{"core_disabled":true,"core_mount_disabled":true,"storage_cap_mb":512,"future_setting":1}`)
	stored := mustLoadSettings(t, a)
	if !stored.NetworkDisabled || !stored.PrivacyMode || !stored.HeadersPaused || !a.settings.Onboarded || stored.StorageCapMB != 512 {
		t.Fatalf("partial save changed choices: offline=%t privacy=%t paused=%t onboarded=%t cap=%d", stored.NetworkDisabled, stored.PrivacyMode, stored.HeadersPaused, a.settings.Onboarded, stored.StorageCapMB)
	}
	post(`{"privacy_mode":false,"headers_paused":false,"storage_cap_mb":0}`)
	stored = mustLoadSettings(t, a)
	if stored.PrivacyMode || stored.HeadersPaused || !stored.NetworkDisabled || stored.StorageCapMB != 0 || !stored.CoreDisabled || !stored.CoreMountDisabled {
		t.Fatal("explicit zero values must apply without clearing other settings")
	}
}

func TestSettingsRejectedEditPreservesPeerSlices(t *testing.T) {
	a := listenerTestProfile(t)
	a.settings.BitcoinPeers = []string{"127.0.0.1:49152"}
	a.settings.GatewayBootstrapPeers = []string{"127.0.0.1:49153"}
	w := httptest.NewRecorder()
	a.handleSettings(w, httptest.NewRequest(http.MethodPost, "/api/v1/settings", strings.NewReader(`{"bitcoin_peers":["127.0.0.1:49154"],"gateway_bootstrap_peers":["127.0.0.1:49155"],"storage_cap_mb":-1}`)))
	if w.Code != 400 || a.settings.BitcoinPeers[0] != "127.0.0.1:49152" || a.settings.GatewayBootstrapPeers[0] != "127.0.0.1:49153" {
		t.Fatal("rejected edit changed live peers")
	}
}

func TestSettingsRejectSupersededSnapshot(t *testing.T) {
	a := listenerTestProfile(t)
	a.settings.NetworkDisabled = false
	previous := a.settings
	// A second control saves after decoding starts but before validation ends.
	if err := a.updateSettings(func(s *appSettings) {
		s.NetworkDisabled = true
		s.HeadersPaused = true
	}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(a.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/settings", nil)
	a.applySettingsRequest(w, r, []byte(`{"storage_cap_mb":12}`), previous)
	after, err := os.ReadFile(a.settingsPath())
	if err != nil || w.Code != http.StatusConflict || !bytes.Equal(before, after) || !a.settings.NetworkDisabled || !a.settings.HeadersPaused {
		t.Fatalf("stale save returned %d, disk changed %t, offline %t, paused %t", w.Code, !bytes.Equal(before, after), a.settings.NetworkDisabled, a.settings.HeadersPaused)
	}
	w = httptest.NewRecorder()
	a.applySettingsRequest(w, r, []byte(`{"storage_cap_mb":12}`), a.settings)
	stored := mustLoadSettings(t, a)
	if w.Code != http.StatusOK || !stored.NetworkDisabled || !stored.HeadersPaused || stored.StorageCapMB != 12 {
		t.Fatal("fresh request failed to preserve the concurrent edit")
	}
}

func mustLoadSettings(t *testing.T, a *app) appSettings {
	t.Helper()
	s, err := a.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSettingsStartupReadFailure(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	if mustLoadSettings(t, a).Onboarded {
		t.Fatal("missing settings skipped onboarding")
	}
	if err := os.Mkdir(a.settingsPath(), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.loadSettings(); err == nil {
		t.Fatal("unreadable settings treated as a new profile")
	}
	if err := os.Remove(a.settingsPath()); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"network_disabled":true,"share_cache":false,"privacy_mode":true,"future_setting":null,"bitcoin_peers":null}`)
	if err := os.WriteFile(a.settingsPath(), body, 0600); err != nil {
		t.Fatal(err)
	}
	if s := mustLoadSettings(t, a); !s.Onboarded || !s.NetworkDisabled || s.ShareCache || !s.PrivacyMode {
		t.Fatal("partial legacy settings changed")
	}
}

func TestSettingsStartupDamage(t *testing.T) {
	for name, body := range map[string]string{
		"empty": "", "truncated": `{"network_disabled":true,`,
		"wrong type":  `{"network_disabled":"sensitive","privacy_mode":true}`,
		"null choice": `{"Network_Disabled": null}`, "array": "[]", "null": "null", "trailing": "{} {}",
	} {
		t.Run(name, func(t *testing.T) {
			a := &app{dataDir: t.TempDir()}
			if err := os.WriteFile(a.settingsPath(), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := a.loadSettings()
			if err == nil || !strings.Contains(err.Error(), "settings.json") || strings.Contains(err.Error(), "sensitive") {
				t.Fatal("expected a safe settings recovery message")
			}
			if got, err := os.ReadFile(a.settingsPath()); err != nil || string(got) != body {
				t.Fatal("damaged settings changed")
			}
		})
	}
}

func TestNewDesktopProfileStartsLiveHeadersAndKeepsExplicitPause(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	a.headersPath = filepath.Join(a.dataDir, "headers", "headers.bin")
	s, err := a.loadSettings()
	if err != nil || s.HeadersPaused || s.NetworkDisabled || !s.MaintainHeaderMirror || !s.AwaitingFirstRecipe || !s.headerTrackStatus().Live {
		t.Fatalf("fresh profile: paused=%v offline=%v err=%v", s.HeadersPaused, s.NetworkDisabled, err)
	}
	a.settings = s
	if err := a.updateSettings(func(next *appSettings) { next.StorageCapMB = 512 }); err != nil {
		t.Fatal(err)
	}
	if stored, err := a.loadSettings(); err != nil || stored.HeadersPaused || !stored.headerTrackStatus().Armed {
		t.Fatalf("unrelated edit stopped sync: paused=%v err=%v", stored.HeadersPaused, err)
	}
	for _, action := range []string{"resume", "pause"} {
		w := httptest.NewRecorder()
		a.handleHeaderControl(w, httptest.NewRequest(http.MethodPost, "/api/v1/headers", strings.NewReader(`{"action":"`+action+`"}`)))
		stored, err := a.loadSettings()
		if err != nil || w.Code != http.StatusOK || stored.HeadersPaused != (action == "pause") {
			t.Fatalf("%s: status=%d paused=%v err=%v", action, w.Code, stored.HeadersPaused, err)
		}
	}
}
