package main

import (
	"context"
	"fmt"
	"slices"
)

const transactionsValue = "outputs.value_sats"
const transactionsScript = "outputs.script_pubkey"

func trackRole(t fieldRunTrack) byte {
	if t.Recipe != "" || t.Formula != "" || t.Keep != 0 {
		return 0
	}
	switch t.ID {
	case locatorSpenders:
		return outputSpend
	case transactionsValue:
		return outputValue
	case transactionsScript:
		return outputScript
	}
	return 0
}

// A pre-upgrade request may still name the old standalone projection. Only
// retire that request when the source selection already includes all three
// native fields. Do not edit an unrelated run or any user recipe bindings.
func (v *fieldRunView) useTransactions(pin tableStorePin) (bool, error) {
	if pin.legacyTransactions || len(pin.programs) > 0 {
		return false, nil
	}
	var mask byte
	standalone := false
	for _, t := range v.Tracks {
		mask |= trackRole(t.fieldRunTrack)
		standalone = standalone || t.ID == coinTrack && t.Recipe == ""
	}
	if !standalone {
		return false, nil
	}
	if mask != outputRoles {
		return false, errIncompleteTransactions
	}
	v.Tracks = slices.DeleteFunc(slices.Clone(v.Tracks), func(t fieldRunProgress) bool { return t.ID == coinTrack && t.Recipe == "" })
	return true, nil
}

// Snapshot at a scheduler boundary. The secondary is an engine consumer,
// never an independently armed track or a reason to download a block.
func (f *fieldRunner) prepareTransactions(ctx context.Context, v blockHashLookup) error {
	f.source = nil
	if f.pin.legacyTransactions || len(f.pin.programs) != 0 || f.pin.program(coinTrack) == nil {
		return nil
	}
	var selected byte
	for _, t := range f.view.Tracks {
		if t.ID == coinTrack {
			return nil
		}
		if t.State != "error" {
			selected |= trackRole(t.fieldRunTrack)
		}
	}
	if selected == 0 {
		return nil
	}
	p := f.pin
	if e := p.pinTransactions(); e != nil {
		return e
	}
	if selected != outputRoles && p.book.commonThrough() < 0 {
		return nil
	}
	var h stateHead
	if e := p.readCoinData(ctx, true, func(_ *tableStateDB, head stateHead) error { h = head; return nil }); e != nil {
		return e
	}
	if len(h.Frames) > 0 && !h.Policy.positionsOnly() {
		return fmt.Errorf("the previous UTXO store needs conversion before Transactions can maintain Chain State")
	}
	fork, e := h.common(v)
	if e != nil {
		return e
	}
	f.coinHead, f.coinFork = h, fork
	f.source = &transactionReader{pin: p, cache: &f.service.transactions, txKeys: &f.replay[0], spendKeys: &f.replay[1]}
	return nil
}

func (f *fieldRunner) canDerive(g *fieldProjectionGroup, c fieldCandidate) bool {
	if f.source == nil || g.state != nil || c.at != f.coinHead.tip().Height+1 || f.coinFork != c.at-1 ||
		f.source.pin.book.commonThrough() < c.at-1 || outputColumnRoles(c.need) != outputValue|outputScript || f.view.Tracks[c.index].Keep != 0 {
		return false
	}
	for i, b := range g.batches {
		if b.ID == locatorSpenders && f.view.Tracks[g.indices[i]].Keep == 0 {
			return true
		}
	}
	return false
}

func (f *fieldRunner) newSecondaryBatch() (*stateBatch, error) {
	policy := f.coinHead.undoPolicy()
	b, e := newStateBatch(f.coinStore.db, f.coinHead, policy)
	if e != nil {
		return nil, e
	}
	b.program = f.pin.program(coinTrack)
	if b.program == nil {
		return nil, errMissingRole
	}
	b.source = f.source
	if f.restored {
		b.source.undo = undoColumnView{db: f.coinStore.db, through: f.tip}
	}
	return b, nil
}

// Called with header and folder locks held. A secondary may lag an
// interrupted publication. It must never lead any of its three sources.
func (f *fieldRunner) publishSecondary(ctx context.Context, b *stateBatch) error {
	if !b.head.Policy.positionsOnly() || b.pending != nil || b.source == nil {
		return errStateData
	}
	p := f.pin
	if e := p.pinTransactions(); e != nil {
		return e
	}
	v, e := p.app.openBlockHashesLocked()
	if e != nil {
		return e
	}
	defer v.close()
	if e = p.checkSecondary(ctx, b.head, v); e != nil {
		return e
	}
	return f.publishCoins(ctx, b)
}

// Restore the existing journal in bounded batches. This is still the same
// engine recovery depth. A rewind changes membership, never output history.
func (f *fieldRunner) recoverTransactions(ctx context.Context) error {
	a := f.pin.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return e
	}
	defer v.close()
	fork, e := f.coinHead.common(v)
	if e != nil {
		return e
	}
	if fork == f.coinHead.tip().Height {
		return nil
	}
	b, e := f.openCoins(ctx)
	if e != nil {
		return e
	}
	for b.head.tip().Height > fork && b.charge < 16<<20 {
		if e = b.rewind(ctx); e != nil {
			return e
		}
	}
	return f.publishCoins(ctx, b)
}

// This pass only runs when the primary tracks were populated separately
// or the process stopped between publication of the columns and membership.
func (f *fieldRunner) catchUpTransactions(ctx context.Context) (bool, error) {
	if f.source == nil {
		return false, nil
	}
	tip := f.coinHead.tip().Height
	if f.coinFork < tip {
		return true, f.recoverTransactions(ctx)
	}
	// A retained historical page may extend beyond a shortened header
	// chain. Only its checked prefix can contribute to membership.
	end := min(f.source.pin.book.commonThrough(), f.tip)
	if end <= tip {
		f.replay = [2]replayKeys{}
		return false, nil
	}
	b, e := f.beginCoins(ctx)
	if e != nil {
		return false, e
	}
	if e = b.withAmountFiles(func() error { return f.replayTransactions(ctx, b, tip+1, end) }); e != nil {
		return false, e
	}
	a := f.pin.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	next, e := f.pin.transactionBook()
	if e != nil {
		return false, e
	}
	// Opening a state writer can register a new owner. Recheck every
	// historical section without treating that catalogue-only registration
	// as a change to the data used for this replay.
	if next.Revision != f.source.pin.book.Revision {
		next.States = f.source.pin.book.States
		next.Revision = next.digest()
	}
	if next.Revision != f.source.pin.book.Revision {
		return false, errStateChanged
	}
	if e = f.publishSecondary(ctx, b); e != nil {
		return false, e
	}
	f.view.State = "indexing"
	f.view.Message = fmt.Sprintf("Chain State through block %d of %d.", b.head.tip().Height, end)
	return true, nil
}
