package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"./internal/updateapply"
)

const blockHeightIndex = "block-height"

type blockHeightRow struct {
	Height     int64  `json:"height"`
	Block      string `json:"block"`
	HashSource string `json:"hash_source"`
}

type blockHeightResult struct {
	Rows       []blockHeightRow `json:"rows"`
	Total      int64            `json:"total"`
	Truncated  bool             `json:"truncated"`
	ChainState string           `json:"chain_state"`
}

const shippedHashAuthority = "shipped_block_hashes"
const shippedHashEvidence = "gateway-shipped-block-hash"

// The caller holds headerChainMu for the lifetime of this view. A selected
// local prefix takes priority. The bundle extends it only across a matching
// boundary, so a known competing branch never inherits a shipped suffix.
type blockHashLookup struct {
	a                  *app
	headers            *os.File
	headerCount, count int64
}

func (a *app) openBlockHashesLocked() (blockHashLookup, error) {
	view := blockHashLookup{a: a, count: a.shippedHashHeight() + 1}
	if _, err := os.Stat(headerAppendMarkerPath051(a.headersPath)); !errors.Is(err, os.ErrNotExist) {
		return view, fmt.Errorf("selected headers need recovery")
	}
	if err := updateapply.CheckPath(a.headersPath); err != nil {
		return view, err
	}
	file, err := os.Open(a.headersPath)
	if errors.Is(err, os.ErrNotExist) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return view, err
	}
	if !info.Mode().IsRegular() || info.Size()%80 != 0 {
		file.Close()
		return view, fmt.Errorf("incomplete selected header file")
	}
	view.headers, view.headerCount = file, info.Size()/80
	if view.headerCount >= view.count {
		view.count = view.headerCount
	} else if view.headerCount > 0 {
		boundary, err := view.at(view.headerCount - 1)
		if err != nil {
			file.Close()
			return view, err
		}
		if hash, _ := a.shippedHashAt(boundary.Height); hash != boundary.HashDisplay {
			view.count = view.headerCount
		}
	}
	return view, nil
}

func (v blockHashLookup) close() {
	if v.headers != nil {
		v.headers.Close()
	}
}
func (v blockHashLookup) at(height int64) (blockTarget, error) {
	if height < 0 {
		return blockTarget{}, fmt.Errorf("invalid block height %d", height)
	}
	if height >= v.count {
		// Use the exact prefix already open under headerChainMu. A status
		// probe here could report a different tip or initiate RPC work.
		if v.count == 0 {
			return blockTarget{}, fmt.Errorf("Gateway has no block headers yet. Retry when header sync reaches height %d", height)
		}
		available := "headers"
		if v.count > v.headerCount {
			available = "hashes"
		}
		return blockTarget{}, fmt.Errorf("Gateway has block %s through height %d. Retry when header sync reaches height %d", available, v.count-1, height)
	}
	if height < v.headerCount {
		header := make([]byte, 80)
		if _, err := v.headers.ReadAt(header, height*80); err != nil {
			return blockTarget{}, err
		}
		h := hash256(header)
		return blockTarget{Height: height, HashDisplay: reverseHex(h[:]), HashRaw: h, ExpectedHeader: header, LocalHeader: true, LocatorPeer: "local headers", ChainAuthority: "bod_headers"}, nil
	}
	hash, ok := v.a.shippedHashAt(height)
	if !ok {
		return blockTarget{}, fmt.Errorf("missing shipped hash at height %d", height)
	}
	raw, err := displayHashRaw(hash)
	return blockTarget{Height: height, HashDisplay: hash, HashRaw: raw, LocatorPeer: "shipped Block Hashes", ChainAuthority: shippedHashAuthority}, err
}

func (a *app) blockHashTargetLocked(height int64) (blockTarget, error) {
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return blockTarget{}, err
	}
	defer v.close()
	return v.at(height)
}

func (a *app) blockHashTarget(height int64) (blockTarget, error) {
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	return a.blockHashTargetLocked(height)
}

func (a *app) queryBlockHeights(ctx context.Context, at *int64, limit int) (blockHeightResult, error) {
	out := blockHeightResult{Rows: []blockHeightRow{}, ChainState: "unavailable"}
	if at != nil && *at < 0 || limit <= 0 || limit > 1000 {
		return out, fmt.Errorf("invalid block height query")
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return out, err
	}
	defer v.close()
	if v.count == 0 {
		return out, nil
	}
	top := v.count - 1
	out.Total = v.count
	if at != nil {
		if *at >= v.count {
			out.Total = 0
			return out, nil
		}
		top, limit, out.Total = *at, 1, 1
	}
	out.ChainState = "selected_chain"
	if top >= v.headerCount {
		out.ChainState = shippedHashAuthority
	}
	for height := top; height >= 0 && len(out.Rows) < limit; height-- {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		target, err := v.at(height)
		if err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, blockHeightRow{height, target.HashDisplay, target.ChainAuthority})
	}
	out.Truncated = int64(len(out.Rows)) < out.Total
	return out, nil
}

// Only source and Workbench runs opt in to the shipped height locator.
// Consensus-dependent indexes continue to use their own selected-chain provider.
func (a *app) indexRunSourceAuthority(req indexRunRequest) chainAuthorityView {
	authority := a.currentChainAuthority()
	if authority.CoreConnected || a.shippedHashHeight() <= authority.Height {
		return authority
	}
	for _, s := range req.Consumers {
		if indexRunSelectionEnabled(s) && !s.Recipe && s.Index != "blocks" {
			return authority
		}
	}
	t, err := a.blockHashTarget(a.shippedHashHeight())
	if err != nil || t.ChainAuthority != shippedHashAuthority {
		return authority
	}
	return chainAuthorityView{Source: shippedHashAuthority, Label: "Shipped Block Hashes", Height: t.Height, Hash: t.HashDisplay, HeaderMirrorHeight: authority.HeaderMirrorHeight}
}
