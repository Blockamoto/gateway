package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
)

func (a *app) handleHome(w http.ResponseWriter, r *http.Request) {
	if a.skinDir != "" {
		rel := strings.TrimPrefix(pathpkg.Clean("/"+r.URL.Path), "/")
		if rel == "" || rel == "." {
			rel = "index.html"
		}
		path := filepath.Join(a.skinDir, rel)
		base, _ := filepath.Abs(a.skinDir)
		abs, _ := filepath.Abs(path)
		if abs != base && !strings.HasPrefix(abs, base+string(os.PathSeparator)) {
			http.NotFound(w, r)
			return
		}
		st, err := os.Stat(abs)
		if err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, abs)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	a.serveGatewayShell(w, r)
}

func jsonError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if page := bDexProblem(err); page != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "dex_page": page})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (a *app) handleFetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, 400, err)
		return
	}
	view, err := a.fetchAndDecode(strings.TrimSpace(req.Query))
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(view)
}

type searchResponse struct {
	Sat          *satViewResult077      `json:"sat,omitempty"`
	AddressIndex *addressViewResult     `json:"address_index,omitempty"`
	Module       string                 `json:"module,omitempty"`
	Ord          *ordRecord             `json:"inscription,omitempty"`
	Kind         string                 `json:"kind"`
	Query        string                 `json:"query"`
	Coordinate   string                 `json:"coordinate,omitempty"`
	FocusKind    string                 `json:"focus_kind,omitempty"`
	FocusIndex   int                    `json:"focus_index"`
	FocusOffset  *uint64                `json:"focus_offset,omitempty"`
	Block        *blockView             `json:"block,omitempty"`
	Tx           *txResolutionView      `json:"transaction,omitempty"`
	Address      *addressResolutionView `json:"address,omitempty"`
}

func looksLikeAddress(q string) bool {
	x := strings.ToLower(strings.TrimSpace(q))
	if len(x) == 66 || len(x) == 130 {
		return true // The destination decoder validates the exact SEC point.
	}
	if strings.HasPrefix(x, "bc1") && len(x) >= 14 {
		return true
	}
	if (strings.HasPrefix(q, "1") || strings.HasPrefix(q, "3")) && len(q) >= 26 && len(q) <= 62 {
		return true
	}
	return false
}

func (a *app) searchQuery(q string) (searchResponse, error) {
	return a.searchQueryContext(context.Background(), q)
}
func (a *app) searchQueryContext(ctx context.Context, q string) (searchResponse, error) {
	if err := ctx.Err(); err != nil {
		return searchResponse{}, err
	}
	q = strings.TrimSpace(q)
	if bareNumberInput077(q) || bareSatNameInput077(q) {
		resolved, err := a.resolveLocalTargetContext(ctx, q)
		return resolved.Result, err
	}
	if number, ok := parseSatAddress077(q); ok {
		if err := requireReleaseFeature("sat-state"); err != nil {
			return searchResponse{}, err
		}
		view, err := a.satViewContext077(ctx, number)
		return searchResponse{Kind: "sat", Module: "satline", Query: q, Sat: &view}, err
	}
	if q == "" {
		return searchResponse{}, fmt.Errorf("search a block height, block hash, transaction ID, Gateway coordinate, or Bitcoin address")
	}

	var out searchResponse
	out.Query = q
	if c, ok := parseBODCoordinate(q); ok {
		r, err := a.resolveCoordinateContext(ctx, c)
		if err != nil {
			return searchResponse{}, err
		}
		out.Kind, out.Tx = "transaction", &r.Resolution
		out.Ord = r.Inscription
		if r.Inscription != nil {
			out.Kind = "inscription"
			out.Tx = nil
		}
		out.Coordinate, out.FocusKind, out.FocusIndex, out.FocusOffset = r.Coordinate, r.FocusKind, r.FocusIndex, r.FocusOffset
	} else if looksLikeAddress(q) {
		if err := requireReleaseFeature("address-state"); err != nil {
			return searchResponse{}, err
		}
		v, err := a.addressViewContext(ctx, q, "current", "", 50)
		if err != nil {
			return searchResponse{}, err
		}
		out.Kind, out.AddressIndex, out.Query = "address", &v, v.Address
	} else if strings.EqualFold(q, "tip") || strings.EqualFold(q, "latest") {
		v, err := a.fetchAndDecodeContext(ctx, q)
		if err != nil {
			return searchResponse{}, err
		}
		out.Kind, out.Block = "block", &v
	} else if validHash(q) {
		// If it is already in our local header chain, it is definitely a block hash.
		if _, _, err := a.findSelectedHeader(strings.ToLower(q)); err == nil {
			v, err := a.fetchAndDecodeContext(ctx, q)
			if err != nil {
				return searchResponse{}, err
			}
			out.Kind, out.Block = "block", &v
		} else if tx, located, err := a.explorerTransaction(ctx, q); err == nil {
			out.Kind, out.Tx = "transaction", &tx
		} else if located {
			return searchResponse{}, err
		} else {
			// A raw block hash is sufficient to ask Bitcoin directly even before
			// local headers catch up. If this is a transaction and no BOD peer can
			// locate it, the final error is deliberately explicit rather than
			// treating peer ignorance as a proven negative.
			v, berr := a.fetchAndDecodeContext(ctx, q)
			if berr != nil {
				return searchResponse{}, fmt.Errorf("Transaction search failed. %v. Block search failed. %v", err, berr)
			}
			out.Kind, out.Block = "block", &v
		}
	} else {
		return searchResponse{}, fmt.Errorf("unrecognised query; enter a block height, block hash, transaction ID, Gateway coordinate, or Bitcoin address")
	}
	return out, nil
}

func (a *app) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, 400, err)
		return
	}
	out, err := a.resolveSearchInputContext(r.Context(), req.Query)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (a *app) handleP2PStatus(w http.ResponseWriter, r *http.Request) {
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	peers := a.cachedOverlayPeers()
	a.refreshPeersAsync()
	core := inspectCore(settings)
	coreStore := a.coreStoreStatusView()
	cacheBytes, cacheBlocks := a.cacheStats()
	storageMode := "Bitcoin on Demand sparse cache"
	if coreStore.Mounted && coreStore.Available {
		storageMode = "Bitcoin Core read-only store + Bitcoin on Demand sparse cache"
	}
	if core.Connected {
		if core.Pruned {
			storageMode = "Live Bitcoin Core (pruned) + read-only Core store + Bitcoin on Demand sparse cache"
		} else {
			storageMode = "Live Bitcoin Core (archival) + read-only Core store + Bitcoin on Demand sparse cache"
		}
	}
	serving := a.source.bitcoinServingStatus()
	v := p2pStatusView{Version: appVersion, Compatibility: currentCompatibility(), StorageMode: storageMode, Sharing: serving.Enabled, PeerID: a.source.peerID(), ListenPort: serving.ListenPort, BitcoinP2P: serving, DiscoveredPeers: peers, Core: core, CoreStore: coreStore, Settings: settings.public(), CacheBytes: cacheBytes, CacheBlocks: cacheBlocks}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.handleP2PStatus(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var payload json.RawMessage
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&payload); err != nil {
		jsonError(w, 400, err)
		return
	}
	if len(payload) == 0 || payload[0] != '{' || decoder.Decode(new(json.RawMessage)) != io.EOF {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("expected a single settings object"))
		return
	}
	// Older forms omit newer settings. Decode over a private snapshot so
	// explicit false and zero still apply and rejected edits cannot mutate
	// the live peer lists through the decoder's slice reuse.
	a.settingsMu.RLock()
	old := a.settings
	a.settingsMu.RUnlock()
	a.applySettingsRequest(w, r, payload, old)
}

func (a *app) applySettingsRequest(w http.ResponseWriter, r *http.Request, payload json.RawMessage, old appSettings) {
	s := old
	s.BitcoinPeers = append([]string(nil), old.BitcoinPeers...)
	s.GatewayBootstrapPeers = append([]string(nil), old.GatewayBootstrapPeers...)
	if err := json.Unmarshal(payload, &s); err != nil {
		jsonError(w, 400, err)
		return
	}
	s.AutoHeaderFields = old.AutoHeaderFields
	s.AwaitingFirstRecipe = old.AwaitingFirstRecipe && old.HeadersPaused == s.HeadersPaused
	// Only the header control endpoint can request a single pass. The
	// connection checkbox keeps its existing pause / follow semantics.
	s.HeadersOnce = old.HeadersOnce
	if old.HeadersPaused != s.HeadersPaused {
		s.HeadersOnce = false
		if !s.HeadersPaused {
			s.MaintainHeaderMirror = true
		}
	}
	if !s.NetworkDisabled {
		s.NetworkDisabledByCore = false
	}
	// Locked settings cannot be enabled by a crafted request. Preserve existing
	// local preferences for future promotion without activating them now.
	if !releaseFeatureAvailable("txo-spender") {
		s.GraphIndex = old.GraphIndex
	}
	// The legacy field is readable for old clients, but local Satline follows
	// release availability rather than an independently configurable switch.
	s.SatlineEnabled = releaseFeatureAvailable("satline")
	if !releaseFeatureAvailable("inscriptions") {
		s.OrdEnabled, s.OrdURL = old.OrdEnabled, old.OrdURL
	}
	if !releaseFeatureAvailable("gateway-peerhood") {
		s.ServeGatewayData = old.ServeGatewayData
	}
	s.ServeData = s.ServeData && bitcoinServingAvailable
	s.SatlineUsePeers = old.SatlineUsePeers
	s.SatlineServePublished = old.SatlineServePublished
	s.BitcoinDataDir = strings.TrimSpace(s.BitcoinDataDir)
	s.BitcoinBlocksDir = strings.TrimSpace(s.BitcoinBlocksDir)
	s.ManualPeer = strings.TrimSpace(s.ManualPeer)
	if s.GatewayBootstrapPeers == nil {
		// Existing settings forms do not know this field; preserve the list.
		s.GatewayBootstrapPeers = append([]string(nil), old.GatewayBootstrapPeers...)
	}
	var bootstrapErr error
	if s.GatewayBootstrapPeers, bootstrapErr = normalizeGatewayBootstrapPeers(s.GatewayBootstrapPeers); bootstrapErr != nil {
		jsonError(w, 400, bootstrapErr)
		return
	}
	if s.ManualPeer != "" {
		if s.ManualPeer, bootstrapErr = normalizeGatewayBootstrapPeer(s.ManualPeer); bootstrapErr != nil {
			jsonError(w, 400, bootstrapErr)
			return
		}
	}
	s.AdvertiseAddr = strings.TrimSpace(s.AdvertiseAddr)
	s.RPCAuthMode = strings.ToLower(strings.TrimSpace(s.RPCAuthMode))
	if tableMobileBuild != "" {
		mobileSource(&s)
	}
	if s.RPCAuthMode == "" {
		s.RPCAuthMode = "auto"
	}
	s.RPCUser = strings.TrimSpace(s.RPCUser)
	s.OrdURL = strings.TrimSpace(s.OrdURL)
	if s.OrdURL != "" {
		if _, e := validatedOrdURL(s.OrdURL); e != nil {
			jsonError(w, 400, e)
			return
		}
	}
	s.ArchiveDir = strings.TrimSpace(s.ArchiveDir)
	if s.ArchiveDir != "" {
		if !filepath.IsAbs(s.ArchiveDir) {
			jsonError(w, 400, fmt.Errorf("archive directory must be absolute"))
			return
		}
		if portablePreviewBuild != "" {
			if e := rejectNestedGatewayData(s.ArchiveDir, a.dataDir); e != nil {
				jsonError(w, 400, e)
				return
			}
		}
		if e := archiveRootAllowed(s.ArchiveDir, s.BitcoinDataDir, resolveCoreBlocksDir(s)); e != nil {
			jsonError(w, 400, e)
			return
		}
	}
	if e := a.checkGatewaySourceSetting(r, &s, old); e != nil {
		jsonError(w, 400, e)
		return
	}
	if old.GatewaySourceDir != s.GatewaySourceDir || old.ArchiveDir != s.ArchiveDir || old.BitcoinDataDir != s.BitcoinDataDir || old.BitcoinBlocksDir != s.BitcoinBlocksDir || old.RPCPort != s.RPCPort || old.GraphIndex != s.GraphIndex {
		a.migrationMu.Lock()
		busy := a.migration.Running
		a.migrationMu.Unlock()
		if busy {
			jsonError(w, 409, fmt.Errorf("pause migration before changing its archive, Core source, or graph dependencies"))
			return
		}
	}
	if s.RPCPassword == "" {
		s.RPCPassword = old.RPCPassword
	}
	if s.RPCAuthMode != "auto" && s.RPCAuthMode != "cookie" && s.RPCAuthMode != "userpass" {
		jsonError(w, 400, fmt.Errorf("RPC auth mode must be auto, cookie, or userpass"))
		return
	}
	if s.IndexLimitMB < 0 || s.IndexLimitMB > maxIndexLimitMB {
		jsonError(w, 400, fmt.Errorf("choose an index limit of zero or a positive whole number of MiB"))
		return
	}
	if s.StorageCapMB < 0 {
		jsonError(w, 400, fmt.Errorf("storage cap cannot be negative"))
		return
	}
	if bitcoinListenerEnabled(s) {
		if err := a.source.start(); err != nil {
			jsonError(w, 400, err)
			return
		}
	}
	if err := a.updateSettingsFrom(&old, func(next *appSettings) { *next = s }); err != nil {
		if bitcoinListenerEnabled(s) && !bitcoinListenerEnabled(old) {
			a.source.stopServer()
		}
		if err == errSettingsChanged {
			jsonError(w, http.StatusConflict, err)
			return
		}
		jsonError(w, 500, err)
		return
	}
	if old.GatewaySourceDir != s.GatewaySourceDir {
		a.earlierCoverage.invalidate()
	}
	if !bitcoinListenerEnabled(s) {
		a.source.stopServer()
	}
	if old.CoreMountDisabled != s.CoreMountDisabled || old.BitcoinDataDir != s.BitcoinDataDir || old.BitcoinBlocksDir != s.BitcoinBlocksDir {
		a.reconfigureCoreBlockStore()
	}
	a.applyPeerNetworkSettings()
	if s.PrepareMountedFiles && !old.PrepareMountedFiles {
		a.refreshCoreBlockStoreAsync()
	}
	a.enforceCacheLimit()
	a.handleP2PStatus(w, r)
}

func (a *app) applyPeerNetworkSettings() {
	defer a.wakeTableSources()
	if a.network != nil {
		a.headerControlMu.Lock()
		if a.headerCancel != nil {
			a.headerCancel()
		}
		a.headerControlMu.Unlock()
		a.network.maintain()
		select {
		case a.headerWake <- struct{}{}:
		default:
		}
	}
}

// A settings save may unblock both the archive and independent fields.
// Subscribe before checking availability so a save during a read isn't lost.
func (a *app) tableSourceChanges() <-chan struct{} {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if a.tableSourceWake == nil {
		a.tableSourceWake = make(chan struct{})
	}
	return a.tableSourceWake
}

func (a *app) wakeTableSources() {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if a.tableSourceWake != nil {
		close(a.tableSourceWake)
		a.tableSourceWake = nil
	}
}

func (a *app) handleResolveTx(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		TxID string `json:"txid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	v, err := a.resolveTransactionViaOverlay(q.TxID)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleResolvePrevout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		TxID string `json:"txid"`
		Vout uint32 `json:"vout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	v, err := a.resolvePrevoutViaOverlay(q.TxID, q.Vout)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleResolveSpender(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "txo-spender") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		TxID string `json:"txid"`
		Vout uint32 `json:"vout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	v, err := a.resolveSpender(q.TxID, q.Vout)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func parseSatlineNumber(raw json.RawMessage) (uint64, error) {
	if len(raw) == 0 {
		return 0, fmt.Errorf("sat_number is required")
	}
	var text string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, fmt.Errorf("invalid sat_number")
		}
	} else {
		text = string(raw)
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "-") {
		return 0, fmt.Errorf("sat_number must be a non-negative integer")
	}
	v, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("sat_number must be a non-negative integer")
	}
	return v, nil
}

func (a *app) handleSatlineResolve(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "satline") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		SatNumber json.RawMessage `json:"sat_number"`
		MaxHops   int             `json:"max_hops"`
		Rebuild   bool            `json:"rebuild"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	sat, err := parseSatlineNumber(q.SatNumber)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	if q.MaxHops < 0 || q.MaxHops > satlineMaxHops {
		jsonError(w, 400, fmt.Errorf("max_hops must be between 0 and %d", satlineMaxHops))
		return
	}
	v := a.resolveSatlineSatPersistent(sat, q.MaxHops, q.Rebuild)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleSatlineFollow(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "satline") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		Satpoint string `json:"satpoint"`
		MaxHops  int    `json:"max_hops"`
		Rebuild  bool   `json:"rebuild"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	if strings.TrimSpace(q.Satpoint) == "" {
		jsonError(w, 400, fmt.Errorf("satpoint is required"))
		return
	}
	if q.MaxHops < 0 || q.MaxHops > satlineMaxHops {
		jsonError(w, 400, fmt.Errorf("max_hops must be between 0 and %d", satlineMaxHops))
		return
	}
	v := a.followSatlinePersistent(q.Satpoint, q.MaxHops, q.Rebuild)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleGraphStatus(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "txo-spender") {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.graphStatus())
}

func (a *app) handleGraphBuild(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "txo-spender") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q graphBuildRequest
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	if err := a.startGraphBuild(q); err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getGraphBuildState())
}

func (a *app) handleGraphStop(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "txo-spender") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	a.stopGraphBuild()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getGraphBuildState())
}

func (a *app) handleSatlineStatus(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "satline") {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", 405)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.satlineStatus())
}

func (a *app) handleSatlineCacheRemove(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "satline") {
		return
	}
	a.satlineWorkMu.Lock()
	defer a.satlineWorkMu.Unlock()
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		SatNumber string `json:"sat_number"`
		Satpoint  string `json:"satpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	if strings.TrimSpace(q.SatNumber) != "" {
		v, err := strconv.ParseUint(strings.TrimSpace(q.SatNumber), 10, 64)
		if err != nil {
			jsonError(w, 400, fmt.Errorf("invalid sat number"))
			return
		}
		if err := a.removeSatlineRecord("sat", strconv.FormatUint(v, 10)); err != nil {
			jsonError(w, 500, err)
			return
		}
	} else if strings.TrimSpace(q.Satpoint) != "" {
		parsed, parseErr := parseSatlineQuery(q.Satpoint)
		if parseErr != nil || parsed.Kind != "satpoint" {
			jsonError(w, 400, fmt.Errorf("invalid satpoint"))
			return
		}
		if err := a.removeSatlineRecord("satpoint", parsed.key()); err != nil {
			jsonError(w, 500, err)
			return
		}
	} else {
		jsonError(w, 400, fmt.Errorf("sat_number or satpoint is required"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.satlineStatus())
}

func (a *app) handleSatlineCacheClear(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "satline") {
		return
	}
	a.satlineWorkMu.Lock()
	defer a.satlineWorkMu.Unlock()
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	if err := a.clearSatlineStore(); err != nil {
		jsonError(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.satlineStatus())
}

func (a *app) handleAddressUTXOs(w http.ResponseWriter, r *http.Request) {
	if !releaseHTTPFeature(w, "address-state") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		jsonError(w, 400, err)
		return
	}
	v, err := a.resolveAddressUTXOsViaOverlay(q.Address)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getSyncState())
}

func (a *app) handleCoverage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.coverageView())
}

func (a *app) handleSyncStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var req syncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, 400, err)
		return
	}
	if err := a.startSync(req); err != nil {
		jsonError(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getSyncState())
}

func (a *app) handleSyncStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	a.stopSync()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getSyncState())
}
