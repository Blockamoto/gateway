package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// These operations are called in process by the B recipe host. Only a block
// operation can request a body, and its target always comes from Gateway's
// selected mainnet chain.
func (a *app) bSourceRequest(ctx context.Context, op string, height int64) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch op {
	case "status":
		return a.bSourceStatus(), nil
	case "anchor", "block":
	default:
		return nil, fmt.Errorf("unknown Gateway source operation %q", op)
	}
	target, err := a.bSelectedTarget(ctx, height)
	if err != nil {
		return nil, err
	}
	if op == "anchor" {
		return map[string]any{"height": height, "block_hash": target.HashDisplay, "header_hex": hex.EncodeToString(target.ExpectedHeader), "evidence": target.workbenchEvidence()}, nil
	}

	// The shared downloader coalesces this exact hash with other waiters and
	// releases the request when the last waiter leaves. Never open a window.
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	acquired, err := a.acquireWorkbenchSourceBlock(ctx, target)
	if err != nil {
		return nil, err
	}
	view, storage, peer := acquired.view, acquired.storage, acquired.peer
	source := "retained"
	if storage == "" {
		source = "bitcoin-peer"
	} else if storage == gatewaySourceKey {
		source = gatewaySourceKey
	}
	raw, proof, err := exactVerifiedBlockPayload(view)
	if err != nil {
		return nil, err
	}
	// A reorg while waiting for the peer or reading storage must invalidate
	// this read. The same check guards segment/catalog publication.
	checkSelected := func() error { return a.checkWorkbenchSelectedTarget(ctx, target) }
	retained := storage != "" && storage != gatewaySourceKey
	if source == "bitcoin-peer" {
		guarded := context.WithValue(ctx, indexRunPublicationKey{}, checkSelected)
		retained, err = a.rawProducerReceiptContext(guarded, view)
		if err != nil {
			return nil, err
		}
		storage = "transient"
		if retained {
			storage = "gateway-raw-segment-v3"
		}
	}
	if err = checkSelected(); err != nil {
		return nil, err
	}
	verification := view.Verification
	acquisition := map[string]any{"source": source, "provider": storage, "storage": storage, "retained": retained, "header_anchored": verification.HeaderChainMatch, "hash_source": target.ChainAuthority, "verification": verification, "transaction_count": proof.Transactions}
	if source == "bitcoin-peer" {
		acquisition["provider"], acquisition["peer"] = peer, peer
	}
	return map[string]any{
		"raw":         raw,
		"anchor":      map[string]any{"kind": "gateway", "network": "mainnet", "height": height, "block_hash": target.HashDisplay, "sha256": hex.EncodeToString(proof.SHA[:]), "size": len(raw), "evidence": target.workbenchEvidence()},
		"acquisition": acquisition,
	}, nil
}

func (t blockTarget) workbenchEvidence() string {
	if t.ChainAuthority == shippedHashAuthority {
		return shippedHashEvidence
	}
	return "gateway-selected-header"
}

type workbenchSourceBlock struct {
	view          blockView
	storage, peer string
}

// Request only this hash through Gateway's bounded downloader. The caller
// owns the selected-chain recheck and any decision to retain source data.
func (a *app) acquireWorkbenchPeerBlock(ctx context.Context, target blockTarget) (blockView, string, error) {
	return a.acquireCheckedPeerBlock(ctx, target, true)
}

func (a *app) acquireCheckedPeerBlock(ctx context.Context, target blockTarget, details bool) (blockView, string, error) {
	if a.network == nil || !a.network.enabled() {
		return blockView{}, "", fmt.Errorf("Bitcoin peer networking is unavailable")
	}
	raw, peer, err := a.network.fetchTargetBlockContext(ctx, target)
	if err != nil {
		return blockView{}, peer, err
	}
	view, err := parseBlockWithDetails(target, raw, peer, false, details)
	if err != nil {
		a.network.rejectBlockPayload(target, peer, err)
	}
	return view, peer, err
}

// Acquire the exact selected body. Retention, when requested by the caller,
// happens separately after verification.
func (a *app) acquireWorkbenchSourceBlock(ctx context.Context, target blockTarget) (workbenchSourceBlock, error) {
	view, storage, err := a.bRetainedBlock(ctx, target)
	if errors.Is(err, errGatewaySource) {
		return workbenchSourceBlock{}, err
	}
	if storage == "" {
		// Core RPC and its read-only block mount are also primary Gateway
		// sources. Always verify the original serialization against the selected header.
		if hit, localErr := a.localStorageBlockProvidersContext(ctx, target, false); localErr == nil {
			if decoded, parseErr := parseBlockAtTarget(target, hit.Raw, hit.Source, hit.FromCache); parseErr == nil {
				view, storage, err = decoded, hit.Network, nil
			} else if err == nil {
				err = parseErr
			}
		}
	}
	peer := ""
	if storage == "" {
		localErr := err
		if err := ctx.Err(); err != nil {
			return workbenchSourceBlock{}, err
		}
		view, peer, err = a.acquireWorkbenchPeerBlock(ctx, target)
		if err != nil {
			if localErr != nil {
				return workbenchSourceBlock{}, fmt.Errorf("retained block failed verification (%v); peer acquisition failed: %w", localErr, err)
			}
			return workbenchSourceBlock{}, fmt.Errorf("block %d could not be acquired from Bitcoin peers: %w", target.Height, err)
		}
	}
	if view.verifiedRawProof == nil || (!view.Verification.HeaderChainMatch && (target.ChainAuthority != shippedHashAuthority || view.VerificationState != shippedHashAuthority)) || !integrityVerified(view) {
		return workbenchSourceBlock{}, fmt.Errorf("selected header and original verified bytes required")
	}
	view.Verification.P2PChecksum = storage == ""
	view.Verification.ConsensusValidated = target.ConsensusAuthority
	return workbenchSourceBlock{view: view, storage: storage, peer: peer}, nil
}

func (a *app) checkWorkbenchSelectedTarget(ctx context.Context, target blockTarget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := a.bSelectedTarget(ctx, target.Height)
	if err != nil {
		return fmt.Errorf("selected header no longer available at height %d: %w", target.Height, err)
	}
	if current.HashDisplay != target.HashDisplay || (target.ChainAuthority != shippedHashAuthority && current.ChainAuthority == shippedHashAuthority) {
		return fmt.Errorf("selected header changed at height %d from %s to %s", target.Height, target.HashDisplay, current.HashDisplay)
	}
	return nil
}

// Select the same height authority as the primary indexes. When Core is ahead
// of the local header mirror, obtain its selected header without fetching a body.
func (a *app) bSelectedTarget(ctx context.Context, height int64) (blockTarget, error) {
	authority := a.currentChainAuthority()
	if !authority.CoreConnected && height >= 0 && (authority.Height < height || authority.Height < 0) {
		return a.blockHashTarget(height)
	}
	if height > authority.Height && authority.Height >= 0 {
		return blockTarget{}, fmt.Errorf("selected mainnet chain reaches height %d; retry height %d after synchronization", authority.Height, height)
	}
	target, err := a.utxoSelectedTarget(ctx, authority, height)
	if err != nil {
		return blockTarget{}, fmt.Errorf("selected mainnet header at height %d unavailable: %w", height, err)
	}
	if len(target.ExpectedHeader) == 80 {
		return target, nil
	}
	if mirror, err := a.localBlockTarget(height); err == nil && mirror.HashDisplay == target.HashDisplay {
		target.ExpectedHeader = mirror.ExpectedHeader
		return target, nil
	}
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	core, err := newCoreRPC(settings)
	if err != nil {
		return blockTarget{}, err
	}
	// The persisted receipt names Bitcoin mainnet. An unmatched local mirror
	// cannot certify the network of an independently configured Core instance.
	var genesis string
	if err := core.callContext(ctx, "getblockhash", []any{0}, &genesis); err != nil {
		return blockTarget{}, err
	}
	if genesis != genesisHashDisplay {
		return blockTarget{}, errors.New("Recipe Workbench requires a Bitcoin mainnet source")
	}
	var encoded string
	if err := core.callContext(ctx, "getblockheader", []any{target.HashDisplay, false}, &encoded); err != nil {
		return blockTarget{}, err
	}
	header, err := hex.DecodeString(encoded)
	if err != nil || len(header) != 80 || hash256(header) != target.HashRaw {
		return blockTarget{}, errors.New("Core header differs from the selected block")
	}
	target.ExpectedHeader = header
	return target, nil
}

func (a *app) bSourceStatus() map[string]any {
	st := a.getStatus()
	state := st.HeaderState
	if state == "" {
		if st.Ready {
			state = "ready"
		} else {
			state = "unavailable"
		}
	}
	authority := a.currentChainAuthority()
	height := authority.Height
	if !authority.CoreConnected && a.shippedHashHeight() > height {
		if t, err := a.blockHashTarget(a.shippedHashHeight()); err == nil {
			height = t.Height
		}
	}
	if authority.CoreConnected {
		state = "Bitcoin Core active chain"
	}
	out := map[string]any{
		"height": height, "headers_status": state, "network_enabled": a.network != nil && a.network.enabled(),
		"peers": 0, "blocks": []any{},
		"download_requests": uint64(0), "download_responses": uint64(0), "download_bytes": uint64(0),
	}
	if a.network != nil {
		a.network.mu.Lock()
		out["peers"] = len(a.network.sessions)
		d := a.network.blockDownloads
		a.network.mu.Unlock()
		if d != nil {
			d.mu.Lock()
			out["download_requests"], out["download_responses"], out["download_bytes"] = d.requests, d.responses, d.bytes
			d.mu.Unlock()
		}
	}
	return out
}

// Read only exact, bounded, serialized objects belonging to Gateway. A decoded
// legacy index cannot supply original bytes. A bad copy has no authority over
// another local copy or an independently verified response from a Bitcoin peer.
func (a *app) bRetainedBlock(ctx context.Context, target blockTarget) (blockView, string, error) {
	receipt, firstErr := rawSegmentReceiptAt(ctx, a.dataDir, target)
	if firstErr == nil && receipt != nil {
		_, view, err := readRawSegment(a.dataDir, target, receipt)
		if err == nil {
			return view, "gateway-raw-segment-v3", nil
		}
		firstErr = err
	}
	return a.otherRetainedBlock(ctx, target, firstErr)
}

// The raw writer has already checked the current segment before falling
// back to these providers. Preserve the original order and error priority.
func (a *app) otherRetainedBlock(ctx context.Context, target blockTarget, firstErr error) (blockView, string, error) {
	if raw, view, err := a.gatewaySourceBlock(ctx, target); err != nil {
		return blockView{}, "", err
	} else if raw != nil {
		return view, gatewaySourceKey, nil
	}
	hash := target.HashDisplay
	legacy, err := indexedRawBodyPath(a.dataDir, hash)
	if err != nil {
		return blockView{}, "", err
	}
	objects := []struct{ path, name string }{
		{legacy, "gateway-raw-object"},
		{filepath.Join(a.dataDir, "indexes", "sources", hash+".block"), "gateway-retained-source"},
		{filepath.Join(a.dataDir, "blocks", "raw", fmt.Sprintf("%d-%s.block", target.Height, hash)), "gateway-cache"},
		{filepath.Join(a.dataDir, "blocks", "raw", "hash-"+hash+".block"), "gateway-cache"},
	}
	for _, object := range objects {
		if err := ctx.Err(); err != nil {
			return blockView{}, "", err
		}
		_, view, err := readRetainedIndexBlock(object.path, target)
		if err == nil {
			return view, object.name, nil
		}
		if firstErr == nil && !errors.Is(err, os.ErrNotExist) {
			firstErr = err
		}
	}
	rawPath, sidecar, err := a.archivePaths(hash)
	if err != nil {
		return blockView{}, "", err
	}
	var archive archiveReceipt
	err = utxoReadJSON(ctx, sidecar, 16<<10, &archive)
	if err == nil {
		if archive.Schema != 1 || archive.VerifierVersion != blockVerifierVersion || archive.Hash != hash {
			err = fmt.Errorf("Gateway archive receipt identity differs")
		} else {
			var view blockView
			_, view, err = readRetainedIndexBlock(rawPath, target)
			if err == nil {
				if p := view.verifiedRawProof; p != nil && archive.Bytes == p.Bytes && archive.SHA256 == hex.EncodeToString(p.SHA[:]) {
					return view, "gateway-archive", nil
				}
				err = fmt.Errorf("Gateway archive receipt differs from block")
			}
		}
	}
	if firstErr == nil && !errors.Is(err, os.ErrNotExist) {
		firstErr = err
	}
	return blockView{}, "", firstErr
}
