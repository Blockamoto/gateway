package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// indexProviderView is a local catalog projection, not a wire capability or a
// proof that an arbitrary query can be answered. Rows sharing ID are separate
// providers of the same index definition. Coverage describes recorded work;
// each existing resolver still checks the evidence needed for its answer.
type indexProviderView struct {
	OnDemand       bool             `json:"on_demand"`
	Readiness      string           `json:"readiness"`
	ID             string           `json:"id"`
	Provider       string           `json:"provider"`
	Coverage       []heightInterval `json:"coverage,omitempty"`
	PublicCoverage []heightInterval `json:"public_coverage,omitempty"`
	Completeness   string           `json:"completeness"`
	Verification   string           `json:"verification"`
	Queryable      bool             `json:"queryable"`
	Serveable      bool             `json:"serveable"`
	Snapshot       *chainSnapshot   `json:"snapshot,omitempty"`
	Note           string           `json:"note"`
}

// These inputs keep policy projection independently testable. They contain no
// credentials, filesystem paths, addresses queried, or remote peer identities.
type indexProviderState struct {
	Headers                          *chainSnapshot
	Blocks, PublicBlocks, Mounted    []heightInterval
	TxCoverage, PublicTxCoverage     []heightInterval
	GraphCoverage                    []heightInterval
	TxKnown, PublicTxKnown           bool
	SpendKnown, PublicSpendKnown     bool
	SatlineReady                     bool
	PublishedSatline                 bool
	CoreHeaderServing                bool
	BitcoinPeersAvailable            bool
	CommittedBlocks                  []heightInterval
	CommittedTx                      []heightInterval
	BrowsedTx, BrowsedInscriptions   []heightInterval
	BrowseTxComplete                 bool
	BrowseInscriptionsComplete       bool
	CommittedSpends                  []heightInterval
	CommittedSats                    []heightInterval
	CommittedUTXO                    []heightInterval
	UTXOSnapshot                     *chainSnapshot
	SatSnapshot                      *chainSnapshot
	NumberingSnapshot                *chainSnapshot
	AddressCurrentState              string
	AddressCurrentDestinationVersion int
	AddressCurrentSnapshot           *chainSnapshot
	AddressHistoryState              string
	AddressHistoryCoverage           []heightInterval
	AddressHistorySnapshot           *chainSnapshot
}

// indexProviderViews performs no Bitcoin scans, materialization, peer discovery or
// resolution. Core inspection uses the existing short-lived status cache and
// bounded local status RPCs; a configured provider is not assumed connected.
func (a *app) indexProviderViews() []indexProviderView {
	return a.indexProvidersWithBlocks(a.observeIndexHead("blocks"))
}

func (a *app) indexProvidersWithBlocks(head indexHeadObservation) []indexProviderView {
	a.settingsMu.RLock()
	s := a.settings
	a.settingsMu.RUnlock()
	core := coreStatus{Height: -1}
	if !s.CoreDisabled && strings.TrimSpace(s.BitcoinDataDir) != "" {
		core = inspectCore(s)
	}
	local := indexProviderState{}
	local.BitcoinPeersAvailable = !s.NetworkDisabled && a.network != nil && len(a.network.listSessions()) > 0
	if head.chain == "selected_chain" {
		store := head.store
		local.CommittedBlocks = []heightInterval{{From: store.checkpoint.From, To: store.checkpoint.Height}}
	}
	local.CoreHeaderServing = a.currentBitcoinServing().Archival
	st := a.getStatus()
	if st.HeaderHeight >= 0 && st.HeaderCount > st.HeaderHeight {
		if h, err := a.readSelectedHeader(st.HeaderHeight); err == nil {
			digest := hash256(h)
			local.Headers = &chainSnapshot{Network: "mainnet", Height: st.HeaderHeight, Hash: reverseHex(digest[:]), Source: "bod_headers"}
		}
	}
	if !s.CoreMountDisabled {
		local.Mounted = a.mountedCoreRanges()
	}
	a.cacheMu.RLock()
	blocks := make([]cachedBlockEntry, 0, len(a.cacheIndex.Blocks))
	for _, b := range a.cacheIndex.Blocks {
		blocks = append(blocks, b)
	}
	a.cacheMu.RUnlock()
	for _, b := range blocks {
		if !a.headerMatches(b.Height, b.Hash) {
			continue
		}
		info, err := os.Stat(filepath.Join(a.dataDir, "blocks", "raw", b.Prefix+".block"))
		if err != nil || !info.Mode().IsRegular() || info.Size() < 81 {
			continue
		}
		local.Blocks = append(local.Blocks, heightInterval{From: b.Height, To: b.Height})
		if !b.Private && s.ShareCache {
			local.PublicBlocks = append(local.PublicBlocks, heightInterval{From: b.Height, To: b.Height})
		}
	}
	rows := buildIndexProviderViews(s, core, local)
	if end := a.shippedHashHeight(); end >= 0 {
		if t, err := a.blockHashTarget(end); err == nil && t.ChainAuthority == shippedHashAuthority {
			from := int64(0)
			if local.Headers != nil {
				from = local.Headers.Height + 1
			}
			rows = append(rows, indexProviderView{ID: blockHeightIndex, Provider: shippedHashAuthority, Coverage: []heightInterval{{from, end}}, Completeness: "shipped_prefix", Verification: "shipped_snapshot", Queryable: true, Note: "Release-supplied block hashes, ordered by height."})
		}
	}
	return rows
}

func applyStatusBrowseSources(rows []indexProviderView, sources map[string]indexTimelineSource) {
	for i := range rows {
		r := &rows[i]
		if r.Provider != "gateway_browsed_index" || !releaseFeatureAvailable(r.ID) {
			continue
		}
		source := sources[r.ID] // missing or failed inspection stays unknown
		r.Coverage = mergeIntervals(source.Ranges)
		r.Completeness = "recorded_sparse_singletons"
		if !source.Complete {
			r.Completeness = "bounded_or_unavailable_sparse_projection"
		}
		r.Queryable = len(r.Coverage) > 0
		r.Readiness = "needs_coverage_or_provider"
		if r.Queryable {
			r.Readiness = "retained_sparse_browse_records"
		}
	}
}

func buildIndexProviderViews(s appSettings, core coreStatus, local indexProviderState) []indexProviderView {
	rows := []indexProviderView{}
	add := func(id, provider, completeness, verification string, queryable, serveable bool, coverage, public []heightInterval, snapshot *chainSnapshot, note string) {
		rows = append(rows, indexProviderView{ID: id, Provider: provider, Coverage: mergeIntervals(coverage), PublicCoverage: mergeIntervals(public), Completeness: completeness, Verification: verification, Queryable: queryable, Serveable: serveable, Snapshot: snapshot, Note: note})
	}
	var headerRanges []heightInterval
	if local.Headers != nil {
		headerRanges = []heightInterval{{From: 0, To: local.Headers.Height}}
	}
	add("headers", "gateway_headers", "selected_chain_prefix", "header_anchored", local.Headers != nil, s.ServeData && local.Headers != nil, headerRanges, headerRanges, local.Headers,
		"Selected proof-of-work header chain. Headers locate blocks; they do not establish block possession or full script validation.")
	add(blockHeightIndex, "gateway_headers", "selected_chain_prefix", "selected_chain", local.Headers != nil, false, headerRanges, nil, local.Headers,
		"Maps selected-chain heights to block hashes from local verified headers.")
	add("blocks", "gateway_cache", "sparse", "rechecked_on_read", len(local.Blocks) > 0, s.ServeData && len(local.PublicBlocks) > 0, local.Blocks, local.PublicBlocks, nil,
		"Present raw cache files anchored to local headers; block bytes are verified on read. Private blocks remain local and sharing requires ShareCache.")
	add("blocks", "core_mount", "recorded_ranges", "rechecked_on_read", len(local.Mounted) > 0, s.ServeData && len(local.Mounted) > 0, local.Mounted, local.Mounted, nil,
		"Read-only mounted Bitcoin files with recorded header anchors; file availability and block integrity are rechecked when read. This is block storage, not txindex or spender coverage.")
	add("blocks", "gateway_committed_index", "recorded_contiguous_range", "committed_locally_derived", len(local.CommittedBlocks) > 0, false, local.CommittedBlocks, nil, nil,
		"Raw Blocks checkpoints identify verified blocks on the selected chain. The separate raw-body inventory identifies bodies retained locally.")
	connected := !s.CoreDisabled && core.Connected
	var coreSnapshot *chainSnapshot
	if connected && core.Height >= 0 && validHash(core.BestBlockHash) {
		coreSnapshot = &chainSnapshot{Network: "mainnet", Height: core.Height, Hash: strings.ToLower(core.BestBlockHash), Source: "bitcoin_core"}
	}
	var coreHeaders, coreBlocks []heightInterval
	if coreSnapshot != nil {
		coreHeaders = []heightInterval{{From: 0, To: core.Height}}
		from := int64(0)
		if core.Pruned {
			from = core.PruneHeight
			if from <= 0 { // An absent pruning boundary is not archival coverage.
				from = core.Height + 1
			}
		}
		coreBlocks = mergeIntervals([]heightInterval{{From: from, To: core.Height}})
	}
	add("headers", "bitcoin_core", "provider_reported_prefix", "core_consensus", coreSnapshot != nil, s.ServeData && coreSnapshot != nil && local.CoreHeaderServing, coreHeaders, coreHeaders, coreSnapshot,
		"Core active-chain height/hash provider; no duplicate Gateway header mirror is required for local lookup. Core-backed getheaders serving additionally requires current archival serving readiness.")
	add("blocks", "bitcoin_core", "provider_reported_ranges", "rechecked_on_read", connected, s.ServeData && connected, coreBlocks, coreBlocks, coreSnapshot,
		"Core RPC supplies retained blocks. Pruned data may be unavailable; Gateway verifies returned block bytes. Core IBD and tip freshness are not inferred from connectivity.")
	for i := range rows {
		r := &rows[i]
		if r.ID == "blocks" {
			r.OnDemand = r.Provider == "gateway_cache" && local.BitcoinPeersAvailable || r.Provider == "bitcoin_core" && r.Queryable
		}
		r.Readiness = "needs_coverage_or_provider"
		if r.Queryable {
			r.Readiness = "provider_available_check_coverage"
		}
		if r.Provider == "gateway_committed_index" && r.Queryable {
			r.Readiness = "retained_block_metadata_body_lookup"
		}
		if r.ID == "blocks" && r.Provider == "gateway_cache" && !r.Queryable && local.BitcoinPeersAvailable {
			r.Readiness = "connected_peers_fetch_on_demand"
		}

	}
	return rows
}

func indexCoreCoverage(core coreStatus, height int64, enabled bool) []heightInterval {
	if !enabled || height < 0 || core.Height < 0 {
		return nil
	}
	if height > core.Height {
		height = core.Height
	}
	return []heightInterval{{From: 0, To: height}}
}

func indexCoreCompleteness(core coreStatus, height int64, enabled, synced bool) string {
	if !enabled {
		return "unavailable"
	}
	if synced && !core.InitialBlockDownload && height >= core.Height && core.Height >= 0 && validHash(core.BestBlockHash) {
		return "provider_reported_at_snapshot"
	}
	return "provider_reported_partial"
}

// Stop at the first structurally usable publication. A file name, private
// checkpoint or enabled preference alone must not imply serveable lineage.
func (a *app) hasPublishedIndexSatline() bool {
	f, err := os.Open(a.satlinePublicRoot())
	if err != nil {
		return false
	}
	defer f.Close()
	for {
		entries, err := f.ReadDir(64)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if a.indexSatlinePublicationUsable(e.Name()) {
				return true
			}
		}
		if err != nil {
			return false
		}
	}
}

func (a *app) indexSatlinePublicationUsable(name string) bool {
	f, err := os.Open(filepath.Join(a.satlinePublicRoot(), name))
	if err != nil {
		return false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSatlinePublishedBytes+1))
	if err != nil || len(b) > maxSatlinePublishedBytes {
		return false
	}
	var p satlinePublication
	if json.Unmarshal(b, &p) != nil || p.Schema != 1 || p.VerifierVersion != blockVerifierVersion || !p.Query.valid() ||
		filepath.Base(a.satlinePublicationPath(p.Query)) != name || !validSatlinePoint(p.Start) || len(p.Hops) == 0 || len(p.Hops) > maxSatlinePublishedHops {
		return false
	}
	// Serving is a structural capability. Publication anchors may have become
	// stale; the receiving peer must still verify the Bitcoin evidence.
	return sameSatlinePoint(p.Start, p.Hops[0].Source)
}

// indexSatStateAtSnapshot applies only to results from the local resolver or
// verifier. It does not authenticate a peer JSON object. A saved frontier, an
// unchecked anchor or an answer without a snapshot is not current placement.
func indexSatStateAtSnapshot(r satlineResult) bool {
	return r.State == "CURRENTLY_UNSPENT" && r.CurrentSatpoint != nil && validSatlinePoint(*r.CurrentSatpoint) &&
		r.Snapshot != nil && r.Snapshot.Network == "mainnet" && r.Snapshot.Height >= r.CurrentSatpoint.Height && validHash(r.Snapshot.Hash) &&
		verificationRank(r.VerificationState) >= 4 && r.AnchorStatus != string(anchorUnavailable) && r.AnchorStatus != string(anchorConflict)
}
