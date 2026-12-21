package main

import (
	"context"
	"errors"
	"fmt"
)

// Before a shared field advance, let raw acquisition lead for up to the
// existing four-body / 16 MB request allowance. No extra heights, durable
// retention or off-range speculative owner. Consumers still parse and verify
// against the selected header; payload reuse is scoped to a published round.
func (a *app) leadTableRound(ctx context.Context, p *tablePeerBudget, from, to int64, headers []byte) (*bitcoinBlockWindow, error) {
	if p == nil || !p.sharedActive() || !a.rawWindowPeers() {
		return nil, nil
	}
	stop := min(to, from+tablePeerMaxBlocks-1)
	var targets []blockTarget
	var values []byte
	for h := from; h <= stop; h++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		off := (h - from) * 80
		header := headers[off : off+80 : off+80]
		key := hash256(header)
		for i := len(key) - 1; i >= 0; i-- {
			values = append(values, key[i])
		}
		t := blockTarget{Height: h, HashRaw: key, HashDisplay: reverseHex(key[:]), ExpectedHeader: header, LocalHeader: true, ChainAuthority: "bod_headers", LocatorPeer: "local headers"}
		if p.cachedShared(t) != nil || a.hasLocalBlockSource(t) || a.tableBlockCache.lookup(t).view.Hash != "" {
			continue
		}
		// A saved columnar source may also be lossless. Check it before
		// requesting a hash, even when it isn't a native Raw catalog entry.
		if _, err := a.openSavedBitcoinTableBlock(ctx, t, new(nativeTableHint)); err == nil {
			continue
		} else if !errors.Is(err, errTableMissing) {
			return nil, err
		}
		if err := a.checkWorkbenchSelectedTarget(ctx, t); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		return nil, nil
	}
	selection := tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: from, To: stop}
	a.headerChainMu.RLock()
	_, err := a.verifyTableHashesLocked(ctx, selection, values)
	a.headerChainMu.RUnlock()
	if err != nil {
		return nil, err
	}
	if p.owner.settings != a.blockSourceSettingsKey() || !a.rawWindowPeers() {
		return nil, fmt.Errorf("the selected Table block source changed")
	}
	w := a.network.newBlockWindow(ctx)
	w.Update(targets)
	return w, nil
}
