package main

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Keep retired workbench and collection assets outside the executable.
//
//go:embed ui/shell/address-* ui/shell/app.js ui/shell/bitcoin-* ui/shell/bitmap-* ui/shell/block-*
//go:embed ui/shell/details-* ui/shell/explorer-* ui/shell/first-recipe.js ui/shell/gateway* ui/shell/index*
//go:embed ui/shell/inscription-* ui/shell/navigation.css ui/shell/network* ui/shell/observatory* ui/shell/recipe-*
//go:embed ui/shell/sat-* ui/shell/script-* ui/shell/sheet-* ui/shell/sparse.css ui/shell/style.css ui/shell/table-*
//go:embed ui/shell/theme* ui/shell/timeline-* ui/shell/transaction-* ui/shell/transmutation* ui/shell/updates* ui/shell/utxo-* ui/shell/workspace*
//go:embed examples/table-match-brc2-programs.json examples/table-match-brc2-withdrawals.json examples/table-match-brc2.json
//go:embed examples/table-match-brc20.json examples/table-match-brc420-deploy.json examples/table-match-brc420-references.json
//go:embed examples/table-match-brc420.json examples/table-match-districts.json examples/table-match-inscriptions.json
//go:embed examples/table-match-metadata.json examples/table-match-parcels.json examples/table-match-src20.json
//go:embed examples/table-state-address.json examples/table-state-colours.json examples/table-state-counters.json
//go:embed examples/table-state-custom-colours.json examples/table-state-distribution.json examples/table-state-mark.json
//go:embed examples/table-state-movements.json examples/table-state-ranges.json examples/table-state-spent-mark.json
//go:embed examples/table-state-utxo.json
//go:embed examples/table-index-address.json examples/table-index-outpoints.json examples/table-index-chain.json
//go:embed examples/table-index-scripts.json examples/table-index-issuance.json
var gatewayShell embed.FS

func writeJSON(w http.ResponseWriter, v any) { satlineReply(w, v) }
func (a *app) registerGatewayRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/appearance", a.handleAppearance)
	mux.HandleFunc("/api/v1/settings/visited-blocks", a.handleVisitedBlocks)
	mux.HandleFunc("/api/v1/setup", a.handleSetup)
	mux.HandleFunc("/api/v1/setup/folder", a.handleSetupFolder)
	mux.HandleFunc("/api/v1/setup/index-folder", a.handleIndexFolder)
	mux.HandleFunc("/api/v1/headers", a.handleHeaderControl)
	mux.HandleFunc("/api/v1/network", a.handleNetworkStatus)
	mux.HandleFunc("/api/v1/data-coverage", a.handleDataCoverage)
	mux.HandleFunc("/api/v1/index/delete", a.handleIndexDelete)
	mux.HandleFunc("/api/v1/index/layout", a.handleIndexLayout)

	mux.HandleFunc("/shell/", a.handleShellAsset)
	mux.HandleFunc("/api/v1/activation", a.handleActivation)
	mux.HandleFunc("/api/v1/navigate", a.handleNavigate)
	mux.HandleFunc("/api/v1/navigate/number", a.handleNumberNavigation077)
	mux.HandleFunc("/api/v1/block/transactions", a.handleBlockPage)
	mux.HandleFunc("/api/v1/flow", a.handleFlow)
	mux.HandleFunc("/api/v1/peers", a.handlePeers)
	mux.HandleFunc("/api/v1/migration", a.handleMigration)

}
func (a *app) serveGatewayShell(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("resolve")
	id := r.URL.Query().Get("activation")
	if id != "" {
		a.activationMu.Lock()
		if req, ok := a.activations[id]; ok {
			address = req.Address
		}
		a.activationMu.Unlock()
	}
	if address == "" {
		host := r.Host
		if p := strings.LastIndex(host, ":"); p >= 0 {
			host = host[:p]
		}
		if validGatewayHost(host) && host != "gateway.bitcoin" {
			address = host
		}
	}
	if address == "" {
		address = ".gateway"
	}
	if t, e := parseLocalResolverTarget(address); e == nil {
		address = t.Friendly
	}
	if r.URL.Query().Get("settings") != "" {
		address = "settings.gateway"
	}
	a.settingsMu.RLock()
	onboarded := a.settings.Onboarded
	a.settingsMu.RUnlock()
	a.setupMu.Lock()
	setupFirst := shouldShowSetup(onboarded, a.readSetup().Completed)
	a.setupMu.Unlock()
	bootstrap, _ := json.Marshal(map[string]any{"mobile": tableMobileBuild != "", "setup_first": setupFirst, "version": appVersion, "address": address, "activation": id, "content_origin": a.contentURL, "from_satline": r.URL.Query().Get("from_satline"), "satline_hop": r.URL.Query().Get("satline_hop"), "release_availability": releaseAvailability()})
	b, e := gatewayShell.ReadFile("ui/shell/index.html")
	if e != nil {
		http.Error(w, "Gateway interface unavailable", 500)
		return
	}
	// json.Marshal escapes <, > and &. Bootstrap is inert application/json, not JS.
	html := strings.Replace(string(b), "__GATEWAY_BOOTSTRAP__", string(bootstrap), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	frame := "'self'"
	if a.contentURL != "" {
		frame += " " + a.contentURL
	}
	ancestors := "'none'"
	// Only the two dedicated workspace services may be framed by this local
	// origin. Ordinary resolver pages retain their top-level-only policy.
	panel := r.URL.Query().Get("workspace-panel")
	if len(r.URL.Query()["workspace-panel"]) == 1 && len(r.URL.Query()["resolve"]) == 1 &&
		(panel == "peers" || panel == "settings") && r.URL.Query().Get("resolve") == panel+".gateway" {
		ancestors = "'self'"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-src "+frame+"; frame-ancestors "+ancestors+"; object-src 'none'; base-uri 'none'; form-action 'self'")
	fmt.Fprint(w, html)
}

// Only allowlisted, immutable embedded assets have validators. Keep just the
// digest per file, never a second copy of the shell or a session response.
var shellAssetTags sync.Map

func (a *app) handleShellAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/shell/")
	switch name {
	case "examples/table-state-movements.json", "examples/table-state-counters.json",
		"examples/table-state-distribution.json", "examples/table-state-mark.json", "examples/table-state-colours.json",
		"examples/table-state-custom-colours.json", "examples/table-state-spent-mark.json",
		"examples/table-index-address.json", "examples/table-index-outpoints.json", "examples/table-index-chain.json",
		"examples/table-index-scripts.json", "examples/table-index-issuance.json",
		"examples/table-state-utxo.json", "examples/table-state-address.json", "examples/table-state-ranges.json",
		"examples/table-match-inscriptions.json", "examples/table-match-districts.json", "examples/table-match-parcels.json",
		"examples/table-match-metadata.json", "examples/table-match-brc20.json", "examples/table-match-brc420.json",
		"examples/table-match-brc420-deploy.json", "examples/table-match-brc420-references.json", "examples/table-match-brc2.json",
		"examples/table-match-brc2-programs.json", "examples/table-match-brc2-withdrawals.json", "examples/table-match-src20.json",
		"transmutation.js", "transmutation.css", "first-recipe.js", "script-opcodes.js",
		"app.js", "block-viewport.css", "block-viewport.js", "explorer-features.css",
		"explorer-features.js", "gateway-mark.svg", "observatory.svg", "observatory-mark.svg", "observatory-dial.svg", "observatory-icons.svg", "details-lens.svg", "gateway.ico", "index-cards.css",
		"index-cards.js", "index-help-content.js", "index-help.css", "index-help.js",
		"table-imports.js", "table-imports.css",
		"index-progress.js", "index-scrollbar-geometry.js", "index-timeline.css", "index-timeline.js", "index-presentation.css", "index-presentation.js", "index-browser.css", "index-browser.js",
		"index-transport.js", "index-workspace.js", "bitcoin-sheet.js", "sheet-sizing.js", "table-fields.js", "table-find.js", "table-columns.js", "table-result-view.js", "table-secondary.js", "table-columns.css", "table-secondary.css", "table-index-definitions.js", "table-index-tabs.js", "table-result-view.css", "table-index-tabs.css", "table-sources.js", "table-download.js", "table-export.js", "table-scan-progress.js", "table-segments.js", "table-segments.css", "table-state.js", "table-scan.js", "table-match.js", "table-runs.js", "table-continuous.js", "table-calculations.js", "table-track-ranges.js", "table-track-controls.js", "table-track-live.js", "table-track-layout.js", "table-field-stream.js", "table-child-tracks.js", "table-global.js", "table-saved.js", "table-inscriptions-example.js", "table-children.js", "table-track-jobs.js", "table-timeline.js", "table-timeline.css", "table-index.js", "table-formulas.js", "table-derived.js", "table-field-library.js", "table-formulas.css", "table-controls.css", "table-expressions.js", "table-worker.js", "table-runtime.js", "navigation.css", "network.css",
		"network.js", "recipe-ai-tools.js", "recipe-document.js", "recipe-editor.css",
		"recipe-editor.js", "recipe-flow-editor.css", "recipe-flow-editor.js", "recipe-flow-program-editor.js",
		"recipe-flow-program.js", "recipe-flow-starters.js", "recipe-help-content.js", "recipe-help-host.js",
		"recipe-help.css", "recipe-help.html", "recipe-help.js", "recipe-ord-flow.js",
		"recipe-ord-properties-flow.js", "recipe-ordered-editor.js", "recipe-output-metadata.css", "recipe-output-metadata.js",
		"recipe-output-values.js", "recipe-output.js", "recipe-wizard.css", "recipe-wizard.js",
		"sparse.css", "style.css", "theme.css", "theme.js",
		"timeline-explorer.js", "transaction-flow-layout.css", "transaction-flow-layout.js", "updates.css",
		"updates.js", "workspace-resources.js", "workspace.js":
	default:
		http.NotFound(w, r)
		return
	}
	asset := "ui/shell/" + name
	if strings.HasPrefix(name, "examples/") {
		asset = name
	}
	file, e := gatewayShell.Open(asset)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	// embed.FS guarantees seeking on regular files.
	content := file.(io.ReadSeeker)
	tag, ok := shellAssetTags.Load(name)
	if !ok {
		digest := sha256.New()
		if _, err := io.Copy(digest, content); err != nil {
			http.Error(w, "Gateway asset unavailable", http.StatusInternalServerError)
			return
		}
		tag = fmt.Sprintf(`"%x"`, digest.Sum(nil))
		shellAssetTags.Store(name, tag)
	}
	ct := "text/css; charset=utf-8"
	if strings.HasSuffix(name, ".json") {
		ct = "application/json; charset=utf-8"
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	if name == "recipe-help.html" {
		ct = "text/html; charset=utf-8"
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'self'; object-src 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	if name == "table-worker.js" {
		// Only the dedicated QuickJS worker may compile the local WASM runtime.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'none'; worker-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	if strings.HasSuffix(name, ".js") {
		ct = "application/javascript; charset=utf-8"
	}
	if strings.HasSuffix(name, ".svg") {
		ct = "image/svg+xml"
	}
	if strings.HasSuffix(name, ".ico") {
		ct = "image/x-icon"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", tag.(string))
	http.ServeContent(w, r, name, time.Time{}, content)
}

func (a *app) handleNavigate(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Address string `json:"address"`
	}
	if !satlineBody(w, r, &q) {
		return
	}
	started := time.Now()
	var result searchResponse
	var e error
	if t, err := parseLocalResolverTarget(q.Address); err == nil && t.Namespace == "ord" {
		var rec ordRecord
		rec, e = a.resolveInscription(r.Context(), t.SearchQuery, "")
		result = searchResponse{Kind: "inscription", Module: "ord", Ord: &rec, Query: t.Friendly}
	} else {
		result, e = a.resolveSearchInputContext(r.Context(), q.Address)
	}
	if e != nil {
		jsonError(w, 400, e)
		return
	}
	if result.Ord != nil {
		if !a.attachOrdViewerForRequest(r, result.Ord) {
			return
		}
	}
	indexing := a.indexBrowsedNavigation(r.Context(), result)
	// Copy the slice header before trimming. Cached immutable blocks are shared.
	if result.Block != nil {
		v := *result.Block
		v.Transactions = append([]transactionView(nil), v.Transactions...)
		if len(v.Transactions) > 40 {
			v.Transactions = v.Transactions[:40]
		}
		for i := range v.Transactions {
			v.Transactions[i].Inputs = nil
			v.Transactions[i].Outputs = nil
		}
		result.Block = &v
	}
	writeJSON(w, map[string]any{"indexing": indexing, "resource": result, "elapsed_ms": time.Since(started).Milliseconds(), "page_size": 40})
}
func (a *app) handleBlockPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	q := r.URL.Query().Get("block")
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	if start < 0 {
		jsonError(w, 400, fmt.Errorf("negative page offset"))
		return
	}
	v, e := a.fetchAndDecodeContext(r.Context(), q)
	if e != nil {
		jsonError(w, 400, e)
		return
	}
	if start > len(v.Transactions) {
		start = len(v.Transactions)
	}
	end := start + 40
	if end > len(v.Transactions) {
		end = len(v.Transactions)
	}
	items := append([]transactionView(nil), v.Transactions[start:end]...)
	for i := range items {
		items[i].Inputs = nil
		items[i].Outputs = nil
	}
	writeJSON(w, map[string]any{"height": v.Height, "hash": v.Hash, "transactions": items, "total": len(v.Transactions), "next": end})
}
