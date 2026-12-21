package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type firstRecipeOptions struct {
	Hashes      bool `json:"hashes"`
	Headers     bool `json:"headers"`
	Blocks      bool `json:"blocks"`
	FullHistory bool `json:"fullHistory"`
}

type setupProgress struct {
	FirstRecipe         *firstRecipeOptions `json:"first_recipe,omitempty"`
	BaseRecipeID        string              `json:"base_recipe_id,omitempty"`
	BaseRecipeRevision  string              `json:"base_recipe_revision,omitempty"`
	Schema              int                 `json:"schema"`
	Stage               int                 `json:"stage"`
	FlowStage           int                 `json:"flow_stage"`
	Completed           bool                `json:"completed"`
	IntegrationReviewed bool                `json:"integration_reviewed"`
	Browser             string              `json:"browser"`
	Profile             string              `json:"profile"`
	Updated             time.Time           `json:"updated"`
	NavigationAddress   string              `json:"navigation_address,omitempty"`
	NavigationAt        time.Time           `json:"navigation_at,omitempty"`
}

func (a *app) setupPath() string { return filepath.Join(a.dataDir, "setup.json") }
func (a *app) readSetup() setupProgress {
	// Caller holds setupMu when coordinating a read-modify-write.
	s := setupProgress{Schema: 2, Browser: "chrome", Profile: "Default"}
	if b, e := os.ReadFile(a.setupPath()); e == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Stage < 0 || s.Stage > 6 {
		s.Stage = 0
	}
	if s.Schema < 2 {
		s.FlowStage = setupFlowStage(s.Stage)
		s.Schema = 2
	}
	if s.FlowStage < 0 || s.FlowStage > 2 {
		s.FlowStage = 0
	}
	if s.Browser == "" {
		s.Browser = "chrome"
	}
	if s.Profile == "" {
		s.Profile = "Default"
	}
	return s
}
func setupFlowStage(legacy int) int {
	if legacy >= 5 {
		return 2
	}
	if legacy >= 3 {
		return 1
	}
	return 0
}
func validBrowserProfile(browser, profile string) bool {
	if browser != "chrome" && browser != "edge" && browser != "brave" && browser != "chromium" {
		return false
	}
	return len(profile) > 0 && len(profile) <= 80 && profile != "." && profile != ".." && !strings.ContainsAny(profile, "/\\\x00\r\n\t")
}
func (a *app) nativeHostReady(browser string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	exe, _ := os.Executable()
	manifest := filepath.Join(filepath.Dir(exe), "gateway-native-host.json")
	b, e := os.ReadFile(manifest)
	if e != nil {
		return false
	}
	var host struct {
		Path           string   `json:"path"`
		AllowedOrigins []string `json:"allowed_origins"`
	}
	if json.Unmarshal(b, &host) != nil || len(host.AllowedOrigins) != 1 || host.AllowedOrigins[0] != "chrome-extension://"+gatewayExtensionID+"/" {
		return false
	}
	if _, e = os.Stat(host.Path); e != nil {
		return false
	}
	vendor := map[string]string{"chrome": `Google\Chrome`, "edge": `Microsoft\Edge`, "brave": `BraveSoftware\Brave-Browser`, "chromium": `Chromium`}[browser]
	if vendor == "" {
		return false
	}
	value, ok := regQueryValue(`HKCU\Software\`+vendor+`\NativeMessagingHosts\`+gatewayNativeHost, "")
	return ok && strings.Contains(strings.ToLower(value), strings.ToLower(manifest))
}

// Setup changes only the Raw Blocks arm. Marks, other tracks and running
// plans must survive a user revisiting setup from a second workspace.
type setupRetention struct {
	Enabled  bool   `json:"enabled"`
	Locked   bool   `json:"locked"`
	Revision uint64 `json:"revision"`
}

func setupRetentionFor(d indexRunDocument) setupRetention {
	r := setupRetention{Enabled: runRawRetention(indexRunEffectiveRequest(d)) == "retain", Revision: d.Revision, Locked: d.Error != ""}
	if d.Run != nil {
		switch d.Run.State {
		case "running", "waiting", "pausing", "paused", "queued":
			r.Locked = true
		}
	}
	return r
}

func (a *app) saveSetupRetention(enabled bool, revision uint64) error {
	return a.saveSetupRawRange(enabled, revision, false)
}
func (a *app) saveSetupRawRange(enabled bool, revision uint64, fullHistory bool) error {
	a.indexRunMu.Lock()
	defer a.indexRunMu.Unlock()
	if err := a.loadIndexRunLocked(); err != nil {
		return err
	}
	prior := cloneIndexRunDocument(a.indexRunState)
	view := setupRetentionFor(prior)
	if view.Locked || a.rawRange.snapshot().locked() || view.Revision != revision {
		return fmt.Errorf("timeline changed or busy. Reopen setup to refresh your Raw Blocks choice")
	}
	if view.Enabled == enabled && prior.Configured && !fullHistory {
		return nil
	}
	req := cloneIndexRunDocument(prior).Prepared
	if fullHistory {
		// Prepare only. Downloading a full archive still needs timeline review.
		for _, consumer := range req.Consumers {
			if consumer.Armed && consumer.Index != "blocks" {
				return fmt.Errorf("other tracks are armed. Set the full range on the timeline to review them together")
			}
		}
		zero := int64(0)
		req.In, req.Out, req.InHash, req.OutHash = &zero, nil, "", ""
	}
	found := false
	for i, c := range req.Consumers {
		if c.Index == "blocks" {
			found = true
			req.Consumers[i].Armed = enabled
			if !enabled {
				req.Consumers[i].Live = false
			}
		}
	}
	if !found {
		req.Consumers = append(req.Consumers, indexRunSelection{Index: "blocks", Armed: enabled})
	}
	normalized, err := normalizeStoredIndexRunRequest(req)
	if err != nil {
		return err
	}
	a.indexRunState.Configured = true
	a.indexRunState.Prepared = normalized
	if err = a.persistIndexRunLocked(); err != nil {
		a.indexRunState = prior
		return err
	}
	return nil
}

// Setup only offers the startup toggle. Do not block every setup write
// on unrelated browser, protocol or PowerShell DNS checks.
func setupStartupStatus(exe string) systemIntegrationStatus {
	st := systemIntegrationStatus{Supported: runtime.GOOS == "windows"}
	if st.Supported {
		out, ok := regQueryValue(`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "GatewayClient")
		st.RunOnStartup = ok && strings.Contains(strings.ToLower(out), strings.ToLower(filepath.Base(gatewayLauncherPath(exe))))
	}
	return st
}

func (a *app) setupSnapshot() map[string]any {
	a.setupMu.Lock()
	progress := a.readSetup()
	a.setupMu.Unlock()
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	exe, _ := os.Executable()
	_, installed := os.Stat(filepath.Join(filepath.Dir(exe), "installed.marker"))
	mode := "portable"
	if installed == nil {
		mode = "installed"
	}
	network := map[string]any{"connected": 0, "gateway_connected": 0, "bod_available": 0}
	if a.network != nil {
		network = a.network.snapshot()
	}
	network["enabled"] = !settings.NetworkDisabled

	pending := []string{}
	if network["connected"].(int) == 0 {
		pending = append(pending, "Bitcoin peer connection")
	}
	if network["gateway_connected"].(int) == 0 {
		pending = append(pending, "Compatible Gateway peer discovery")
	}
	run := a.indexRunSnapshot()
	retention := setupRetentionFor(run)
	retention.Locked = retention.Locked || a.rawRange.snapshot().locked()
	if progress.FirstRecipe != nil {
		if run.Configured && run.Error == "" {
			// Present the current Timeline selection without rewriting old setup records.
			progress.FirstRecipe.Blocks = retention.Enabled
			if !retention.Enabled {
				progress.FirstRecipe.FullHistory = false
			}
		} else {
			retention.Enabled = progress.FirstRecipe.Blocks
		}
	}
	var available *uint64
	if root, err := gatewayIndexRoot(a.dataDir); err == nil {
		if n, err := tableAvailableSpace(root); err == nil && n != ^uint64(0) {
			available = &n
		}
	}
	return map[string]any{"index_free_bytes": available, "retention": retention, "portable_preview": portablePreviewBuild != "", "progress": progress, "mode": mode, "version": appVersion, "data_directory": a.dataDir, "index_directory": gatewayIndexSelection(a.dataDir), "show_automatically": shouldShowSetup(settings.Onboarded, progress.Completed), "settings": settings.public(), "core": inspectCore(settings), "core_store": a.coreStoreStatusView(), "mounted_preparation": mountedPreparationInfo(settings), "system": setupStartupStatus(exe), "headers": a.getStatus(), "network": network, "pending": pending, "note": "Completing setup records your choices. Connectivity and data readiness remain separate live states."}
}

// Caller holds setupMu until progress and any paired write agree. Write
// progress first so a failed setup save can never arm a new Timeline run.
// Keep the exact prior document for rollback, including unknown fields.
func (a *app) saveSetupProgress(progress setupProgress, commit func() error) error {
	path := a.setupPath()
	b, err := json.MarshalIndent(progress, "", "  ")
	if err != nil {
		return err
	}
	if commit == nil {
		return atomicWriteBytes(path, b)
	}
	previous, readErr := os.ReadFile(path)
	if readErr != nil && !os.IsNotExist(readErr) {
		return readErr
	}
	if err = atomicWriteBytes(path, b); err != nil {
		return err
	}
	if err = commit(); err == nil {
		return nil
	}
	var rollback error
	if os.IsNotExist(readErr) {
		rollback = os.Remove(path)
	} else {
		rollback = atomicWriteBytes(path, previous)
	}
	if rollback != nil {
		return fmt.Errorf("could not finish setup (%w) or restore progress (%v)", err, rollback)
	}
	return err
}

func (a *app) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		writeJSON(w, a.setupSnapshot())
		return
	}
	var q struct {
		Activate            bool                `json:"activate"`
		FirstRecipe         *firstRecipeOptions `json:"first_recipe"`
		Action              string              `json:"action"`
		Stage               *int                `json:"stage"`
		FlowStage           *int                `json:"flow_stage"`
		Revision            *uint64             `json:"revision"`
		Enabled             *bool               `json:"enabled"`
		Browser             string              `json:"browser"`
		Profile             string              `json:"profile"`
		Consent             bool                `json:"consent"`
		IntegrationReviewed bool                `json:"integration_reviewed"`
	}
	if !satlineBody(w, r, &q) {
		return
	}
	if portablePreviewBuild != "" && (q.Action == "browser-routing" || q.Action == "register-native") {
		jsonError(w, http.StatusForbidden, fmt.Errorf("%s", portablePreviewRoutingReason))
		return
	}
	switch q.Action {
	case "retention":
		if q.Enabled == nil || q.Revision == nil {
			jsonError(w, 400, fmt.Errorf("retention choice and timeline revision required"))
			return
		}
		if err := a.saveSetupRetention(*q.Enabled, *q.Revision); err != nil {
			jsonError(w, http.StatusConflict, err)
			return
		}
	case "pause-mounted":
		if e := a.updateSettings(func(s *appSettings) { s.PrepareMountedFiles = false }); e != nil {
			jsonError(w, 500, e)
			return
		}
		a.coreStoreMu.Lock()
		a.coreScanStop = true
		a.coreStoreMu.Unlock()
	case "save", "complete", "reopen":
		if f := q.FirstRecipe; f != nil && (q.Action != "save" || !(f.Headers || f.Blocks) || f.FullHistory && !f.Blocks) {
			jsonError(w, 400, fmt.Errorf("choose Headers only or Raw blocks for the Base recipe"))
			return
		}
		a.setupMu.Lock()
		s := a.readSetup()
		if q.Stage != nil {
			if *q.Stage < 0 || *q.Stage > 6 {
				a.setupMu.Unlock()
				jsonError(w, 400, fmt.Errorf("setup stage out of range"))
				return
			}
			s.Stage = *q.Stage
			s.FlowStage = setupFlowStage(*q.Stage)
		}
		if q.FlowStage != nil {
			if *q.FlowStage < 0 || *q.FlowStage > 2 {
				a.setupMu.Unlock()
				jsonError(w, 400, fmt.Errorf("setup flow stage out of range"))
				return
			}
			s.FlowStage = *q.FlowStage
			s.Stage = []int{1, 4, 5}[s.FlowStage]
		}
		if q.Browser != "" || q.Profile != "" {
			if !validBrowserProfile(q.Browser, q.Profile) {
				a.setupMu.Unlock()
				jsonError(w, 400, fmt.Errorf("choose Chrome, Edge or Brave and a profile-directory name"))
				return
			}
			s.Browser = q.Browser
			s.Profile = q.Profile
		}
		if q.FirstRecipe != nil && q.Activate && q.FirstRecipe.Blocks {
			a.settingsMu.RLock()
			blocked := a.settings.NetworkDisabled || a.settings.HeadersPaused && !a.settings.AwaitingFirstRecipe
			a.settingsMu.RUnlock()
			if blocked {
				a.setupMu.Unlock()
				jsonError(w, 409, fmt.Errorf("enable networking and resume headers before starting Raw blocks"))
				return
			}
		}
		if q.Action == "complete" {
			s.Completed = true
			s.Stage = 6
			s.FlowStage = 2
		}
		if q.Action == "reopen" {
			s.Completed = false
		}
		if q.IntegrationReviewed {
			s.IntegrationReviewed = true
		}
		s.Updated = time.Now().UTC()
		a.settingsMu.RLock()
		initial := q.Action == "complete" && a.settings.AwaitingFirstRecipe && !a.settings.NetworkDisabled && s.FirstRecipe != nil
		a.settingsMu.RUnlock()
		var e error
		var admissionRevision uint64
		switch {
		case q.FirstRecipe != nil:
			admissionRevision, e = a.configureBaseRecipe(r.Context(), &s, *q.FirstRecipe, q.Revision)
		case q.Action == "complete":
			if s.FirstRecipe != nil {
				view := setupRetentionFor(a.indexRunSnapshot())
				if q.Revision != nil && *q.Revision != view.Revision && !(view.Locked && view.Enabled == s.FirstRecipe.Blocks) {
					e = errSetupTimelineChanged
					break
				}
				admissionRevision = view.Revision
			}
			e = a.saveSetupProgress(s, func() error {
				return a.updateSettings(func(s *appSettings) { s.Onboarded = true })
			})
		default:
			e = a.saveSetupProgress(s, nil)
		}
		a.setupMu.Unlock()
		if e != nil {
			code := http.StatusInternalServerError
			if errors.Is(e, errSetupTimelineChanged) || errors.Is(e, errSetupTimelineLocked) {
				code = http.StatusConflict
			}
			jsonError(w, code, e)
			return
		}
		if initial || (q.Activate && q.Action == "save" && q.FirstRecipe != nil) {
			if err := a.enterBaseRecipe(r.Context(), s, q.Activate, admissionRevision); err != nil {
				jsonError(w, 409, fmt.Errorf("Setup saved. Could not start the Base recipe: %w. Review Timeline and press Play", err))
				return
			}
		}
	default:
		jsonError(w, 400, fmt.Errorf("unsupported setup action"))
		return
	}
	writeJSON(w, a.setupSnapshot())
}
func (a *app) recordCompanionNavigation(address string) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	s := a.readSetup()
	s.NavigationAddress = address
	s.NavigationAt = time.Now().UTC()
	s.Updated = s.NavigationAt
	b, _ := json.MarshalIndent(s, "", "  ")
	_ = atomicWriteBytes(a.setupPath(), b)
}

// The Android host records network consent separately from the setup carousel.
func shouldShowSetup(onboarded, completed bool) bool {
	return !completed && (!onboarded || tableMobileBuild != "")
}
