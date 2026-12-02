package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func printCLIJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cliHelp() {
	fmt.Print(`Gateway Client v` + appVersion + `

Usage:
  gateway-client [flags]                  Open the Gateway UI
  gateway-client <query>                  Resolve a supported resource address
  gateway-client resolve <query>          Resolve .bitcoin, positional or god:// addresses
  gateway-client block <height|hash|tip>   Fetch and verify a Bitcoin block
  gateway-client transaction <txid|coord>  View a transaction from a known block
  gateway-client getblockhash <height>    Resolve a height to its block hash and source
  gateway-client headers                 Inspect local header coverage
  gateway-client peers                   Inspect ordinary Bitcoin peer connections
  gateway-client status                  Inspect Gateway and optional Core status
  gateway-client compatibility           Show schema and wire format versions
  gateway-client ui                      Open the UI explicitly
  gateway-client system                  Inspect Windows integration
  gateway-client browser                 Inspect browser companion setup
  gateway-client browser-validate <name>  Validate a Gateway browser address

Indexes:
  gateway-client index rules [index-id]   Inspect index rules and dependencies
  gateway-client index status             Inspect coverage and the current job
  gateway-client index plan <index-id> [--from N --to N --retention ephemeral|cache|retain]
  gateway-client index build <index-id> [--from N --to N --retention ephemeral|cache|retain]
  gateway-client index live <index-id> <enable|pause|resume|disable> [--retention ephemeral|cache|retain]
  gateway-client index pause              Pause after the current source request

Block Hashes supplies the packaged height map. Headers and Raw Blocks can be retained independently.
A transaction ID alone may need a block hint when its block is not locally indexed.

Aliases:
  tx = transaction; getblock = block; search = resolve
  getblockfrompeer = block (automatic ordinary Bitcoin peer selection)

Useful flags:
  -data <dir>       Gateway data directory
  -peer <host:port> preferred ordinary Bitcoin peer
  -skin <dir>       custom skin directory containing index.html
  -http <addr>      local HTTP/API address (default 127.0.0.1:0)
  -no-open          run HTTP/API without opening a browser
  -background       run silently with the local resolver available
  -handle-uri URI   route a supported address into the running resolver

CLI output is JSON and uses the same verification and feature limits as the UI.
`)
}

func (a *app) cliStatus() map[string]any {
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	cacheBytes, cacheBlocks := a.cacheStats()
	serving := a.source.bitcoinServingStatus()
	return map[string]any{
		"app_version":  appVersion,
		"headers":      a.getStatus(),
		"core":         inspectCore(settings),
		"sharing":      serving.Enabled,
		"listen_port":  serving.ListenPort,
		"bitcoin_p2p":  serving,
		"cache_bytes":  cacheBytes,
		"cache_blocks": cacheBlocks,
		"wire":         bodWireVersion,
		"local_api":    localAPIVersion,
		"skin_api":     skinAPIVersion,
		"active_skin":  a.activeSkinName(),
	}
}

// runCLI returns handled=false only when normal UI/server mode should continue.
func runCLI(a *app, args []string) (handled bool, exitCode int) {
	if len(args) == 0 {
		return false, 0
	}
	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	if cmd == "ui" || cmd == "serve-ui" {
		return false, 0
	}
	if cmd == "help" || cmd == "-h" || cmd == "--help" {
		cliHelp()
		return true, 0
	}

	fail := func(err error) (bool, int) {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return true, 1
	}
	need := func(n int, usage string) error {
		if len(args) < n+1 {
			return fmt.Errorf("usage: %s", usage)
		}
		return nil
	}

	var out any
	var err error
	switch cmd {
	case "index":
		out, err = a.runIndexCLI(args[1:])
	case "resolve", "search":
		if e := need(1, "resolve <query>"); e != nil {
			return fail(e)
		}
		out, err = a.resolveSearchInput(strings.Join(args[1:], " "))
	case "block", "getblock", "getblockfrompeer":
		if e := need(1, "block <height|hash|tip>"); e != nil {
			return fail(e)
		}
		out, err = a.fetchAndDecode(args[1])
	case "transaction", "tx", "gettransaction":
		if e := need(1, "transaction <txid|coordinate>"); e != nil {
			return fail(e)
		}
		q := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(args[1])), ".bitcoin")
		if c, ok := parseBODCoordinate(q); ok {
			var r coordinateResolution
			r, err = a.resolveCoordinate(c)
			out = r
		} else if validHash(q) {
			out, err = a.resolveTransactionViaOverlay(q)
		} else {
			err = fmt.Errorf("transaction expects a txid or a positional/hash-located block coordinate")
		}
	case "getblockhash":
		if e := need(1, "getblockhash <height>"); e != nil {
			return fail(e)
		}
		h, e := strconv.ParseInt(args[1], 10, 64)
		if e != nil || h < 0 {
			return fail(fmt.Errorf("height must be a non-negative integer"))
		}
		var t blockTarget
		t, err = a.resolveBlockTarget(strconv.FormatInt(h, 10))
		if err == nil {
			out = map[string]any{"height": t.Height, "block_hash": t.HashDisplay, "locally_header_verified": t.LocalHeader, "locator": t.LocatorPeer}
		}
	case "headers":
		out = a.getStatus()
	case "peers":
		out = a.getOverlayPeers()
	case "status":
		out = a.cliStatus()
	case "compatibility", "compat":
		out = currentCompatibility()
	case "modules":
		mods := a.bundledModuleManifests()
		mods = append(mods, a.discoverModuleManifests()...)
		out = map[string]any{"host_api": moduleHostAPIVersion, "modules": mods}
	case "system":
		out = a.systemStatus()
	case "browser":
		out = a.browserStatus()
	case "browser-validate":
		if e := need(1, "browser-validate <resource-address>"); e != nil {
			return fail(e)
		}
		out = normalizeBrowserResourceAddress(args[1])
	default:
		// Bare positional/hash/address/height query: the shortest BOD grammar.
		if len(args) == 1 {
			out, err = a.resolveSearchInput(args[0])
		} else {
			cliHelp()
			return fail(fmt.Errorf("unknown command %q", args[0]))
		}
	}
	if err != nil {
		return fail(err)
	}
	if err := printCLIJSON(out); err != nil {
		return fail(err)
	}
	return true, 0
}
