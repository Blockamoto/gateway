package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A managed job can retry this before publication with a fresh source
// and the same checked range. A changed Table folder is a different error.
var errTablePeerSettings = errors.New("the source settings changed. Review and start again")

// One explicit advance or append owns this budget. Download one missing
// selected body at a time, with no lookahead, speculative owner or Raw
// publication. Network protocol headers and peer retries are separate from
// the serialized block payload budget.
const (
	tablePeerMaxBlocks = 4
	tablePeerMaxBytes  = 16_000_000
)

type tablePeerBudget struct {
	round         *tableSharedRound
	shareID       string
	blocks, bytes int
	issue         string
	retry         bool
	source        *tablePeerHandoff
	owner         tablePeerOwner
	wait          time.Duration
	pending       []tablePeerPayload
}

func (p *tablePeerBudget) full() bool {
	return p != nil && (p.blocks >= tablePeerMaxBlocks || tablePeerMaxBytes-p.bytes < coreBlockMessageBytes)
}

// This is only called for errTableMissing. Damaged retained bytes and a
// changed target are hard errors. A peer gap can preserve a valid prefix.
func (p *tablePeerBudget) open(ctx context.Context, a *app, target blockTarget) (workbenchSourceBlock, error) {
	var none workbenchSourceBlock
	if p.sharedActive() && (target.Height < p.round.from || target.Height > p.round.to) {
		return none, fmt.Errorf("block outside the approved Table sharing range")
	}
	if p.full() || !target.LocalHeader || len(target.ExpectedHeader) != 80 ||
		hash256(target.ExpectedHeader) != target.HashRaw || target.HashDisplay != reverseHex(target.HashRaw[:]) {
		return none, fmt.Errorf("invalid Table peer request")
	}
	if err := a.checkWorkbenchSelectedTarget(ctx, target); err != nil {
		return none, err
	}
	a.settingsMu.RLock()
	configured := a.settings.tablePeerSource()
	a.settingsMu.RUnlock()
	if !configured || a.network == nil || !a.network.enabled() {
		p.issue = "Bitcoin peer networking is unavailable. Supply the block locally or connect Gateway, then review and start again."
		return none, errTableMissing
	}
	// Check the local header's chain, proof and Genesis before disclosing
	// the requested hash to a peer. Release the chain lock before waiting.
	display := target.HashRaw
	slices.Reverse(display[:])
	selection := tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: target.Height, To: target.Height}
	a.headerChainMu.RLock()
	_, checkErr := a.verifyTableHashesLocked(ctx, selection, display[:])
	a.headerChainMu.RUnlock()
	if checkErr != nil {
		return none, checkErr
	}
	p.blocks++
	if p.owner.settings != a.blockSourceSettingsKey() {
		return none, errTablePeerSettings
	}
	cached := p.cachedShared(target)
	if !p.sharedActive() {
		cached = p.source.lookup(p.owner, target)
	}
	var view blockView
	var peer string
	var err error
	if cached != nil {
		view, err = parseBlockAtTarget(target, cached, "Temporary Table body", false)
		if err != nil {
			return none, err
		}
	} else {
		wait, cancel := context.WithTimeout(ctx, p.wait)
		defer cancel()
		view, peer, err = a.acquireWorkbenchPeerBlock(wait, target)
		if ctx.Err() != nil {
			return none, ctx.Err()
		}
		if err != nil || wait.Err() != nil || !a.network.enabled() {
			p.issue = "Bitcoin peers could not supply a verified copy. Review and start again when peers are available."
			timedOut := errors.Is(wait.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
			// Retry only transport availability within the original consent.
			// A parser rejection or a changed selection requires review.
			p.retry = a.network.enabled() && (timedOut || err != nil && strings.HasPrefix(err.Error(), "WAITING_FOR_PEERS:"))
			if timedOut {
				p.issue = "Bitcoin peers did not supply the block in time. Review and start again."
			}
			return none, errTableMissing
		}
	}
	if !view.Verification.HeaderChainMatch || view.verifiedRawProof == nil || !integrityVerified(view) {
		return none, fmt.Errorf("selected header and original verified bytes required")
	}
	raw, _, err := exactVerifiedBlockPayload(view)
	if err != nil {
		return none, err
	}
	if len(raw) > coreBlockMessageBytes || len(raw) > tablePeerMaxBytes-p.bytes {
		return none, fmt.Errorf("Table peer payload exceeds its byte budget")
	}
	p.bytes += len(raw)
	if err := a.checkWorkbenchSelectedTarget(ctx, target); err != nil {
		return none, err
	}
	if cached == nil {
		if p.spaceForCopy(len(raw)) {
			p.pending = append(p.pending, tablePeerPayload{target.HashRaw, target.Height, bytes.Clone(raw), time.Now().Add(tablePeerLifetime)})
		} else if p.sharedActive() {
			return none, fmt.Errorf("temporary Table sharing storage is full. Finish another range first")
		}
	}
	view.Verification.P2PChecksum = cached == nil
	view.Verification.ConsensusValidated = target.ConsensusAuthority
	return workbenchSourceBlock{view: view, peer: peer}, nil
}
