package main

import (
	"context"
	"fmt"
	"strings"
)

// Only explicit lookups on native transaction IDs can supply a locator. A
// matching value in a user column carries no Bitcoin identity by itself.
type explorerLookup struct {
	Source   secondarySource `json:"source"`
	From     int64           `json:"from"`
	To       int64           `json:"to"`
	Location txLocation      `json:"-"`
}

func (s *tableSegments) explorerSources(ctx context.Context) ([]secondarySource, error) {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := s.app.pinTableStoreLocked()
	if e != nil {
		return nil, e
	}
	choices := []secondarySource{{Kind: "bitcoin"}}
	for _, kind := range []string{"segments", "live"} {
		p.live = kind == "live"
		ids, err := p.listHeads()
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			choices = append(choices, secondarySource{Kind: kind, ID: id})
		}
	}
	var result []secondarySource
	for _, src := range choices {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m := secondaryManifest{Source: src, Table: "transactions", Field: "txid"}
		index, err := loadSecondaryIndex(p, src, m.id())
		if err != nil {
			return nil, err
		}
		if index.tag == "" {
			continue
		}
		if index.broken {
			return nil, fmt.Errorf("the saved TX ID lookup needs repair in Indexes")
		}
		result = append(result, index.manifest.Source)
	}
	return result, nil
}

// The same read guard and content checks used by Table protect Explorer.
// A stale manual lookup is never silently extended or replaced by a scan.
func (s *tableSegments) explorerPage(ctx context.Context, src secondarySource, id string) (secondaryPage, error) {
	var empty secondaryPage
	a := s.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return empty, e
	}
	m := secondaryManifest{Source: src, Table: "transactions", Field: "txid"}
	index, err := loadSecondaryIndex(p, src, m.id())
	if err != nil || index.tag == "" || index.broken || index.manifest.Source != src {
		return empty, errSecondaryShard
	}
	d, err := s.secondaryOpenLocked(ctx, p, src)
	if err != nil {
		return empty, err
	}
	if index.info(src, d).State != "ready" {
		return empty, fmt.Errorf("recheck the TX ID lookup in Indexes")
	}
	key := &secondaryValue{Kind: "text", Value: id}
	q := secondaryRequest{Action: "filter", Source: src, Table: m.Table, Field: m.Field, Lower: key, Upper: key, Limit: 2}
	return q.filter(ctx, p, d, &index.manifest)
}

func (a *app) explorerTXID(ctx context.Context, id string) (*explorerLookup, error) {
	s := a.fieldRun.service
	if s == nil || s.app != a || !validHash(id) {
		return nil, nil
	}
	// A locator index has its own coverage and can outlive retained raw
	// blocks. Keep multiple historical occurrences visible to the caller.
	rows, head, e := a.locatorSearch(ctx, locatorTransactions, id, nil)
	if e != nil {
		return nil, e
	}
	if len(rows) > 0 {
		pos := rows[0]
		hit := &explorerLookup{Source: secondarySource{Kind: "locators", ID: locatorTransactions, Revision: head.Revision}, From: pos.From, To: pos.To,
			Location: txLocation{Height: pos.Height, BlockHash: pos.Hash, TxIndex: pos.Tx, TxID: id}}
		if len(rows) > 1 {
			return hit, fmt.Errorf("this transaction ID has multiple saved positions. Choose a block height and transaction number")
		}
		return hit, nil
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	list, err := s.explorerSources(ctx)
	if err != nil {
		return nil, err
	}
	var match *explorerLookup
	var skipped error
	for _, src := range list {
		if src.Kind != "bitcoin" {
			// A cold open can warm one bounded portion of the verification cursor.
			n := tableResumeMaxChunks
			req := tableSegmentRequest{Action: "verify", ID: src.ID, Previous: src.Revision, MaxChunks: &n}
			_, _, err = s.readSegment(ctx, "", &req, src.Kind == "live")
			if err != nil {
				skipped = err
				continue
			}
		}
		page, e := s.explorerPage(ctx, src, id)
		if e != nil {
			skipped = e
			continue
		}
		for _, r := range page.Rows {
			at := r.Location
			height, ok := at["height"].(int64)
			pos, known := at["tx_index"].(uint32)
			hash, _ := at["block_hash"].(string)
			if !ok || !known || !recipeStoreHashValid(hash) || height < page.From || height > page.To || at["txid"] != id ||
				r.Key.Kind != "text" || r.Key.Value != id {
				return nil, errSecondaryShard
			}
			loc := txLocation{Height: height, BlockHash: hash, TxIndex: int(pos), TxID: id}
			if match != nil && match.Location != loc {
				return match, fmt.Errorf("this ID occurs more than once in the saved ranges. Use the transaction position and block height")
			}
			match = &explorerLookup{Source: src, From: page.From, To: page.To, Location: loc}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if match == nil && skipped != nil {
		return nil, fmt.Errorf("a TX ID lookup needs a recheck in Indexes. %w", skipped)
	}
	return match, nil
}

func (a *app) explorerTransaction(ctx context.Context, id string) (result txResolutionView, located bool, err error) {
	id = strings.ToLower(strings.TrimSpace(id))
	found, e := a.explorerTXID(ctx, id)
	if found == nil {
		result, err = a.resolveTransactionViaOverlayContext(ctx, id)
		if err != nil && e != nil {
			return result, false, e
		}
		return result, false, err
	}
	if e != nil {
		return result, true, e
	}
	loc := found.Location
	target, e := a.blockHashTarget(loc.Height)
	if e != nil || !target.LocalHeader || target.HashDisplay != loc.BlockHash {
		return result, true, errBitcoinSnapshot
	}
	name := fmt.Sprintf("Table · TX ID · blocks %d–%d", found.From, found.To)
	if found.Source.Kind == "locators" {
		name = fmt.Sprintf("Transaction Locators · block %d · transaction %d", loc.Height, loc.TxIndex)
	}
	result = txResolutionView{TxID: id, Height: loc.Height, TxIndex: loc.TxIndex, BlockHash: loc.BlockHash, LocatorPeer: name, Lookup: found}
	b, e := a.fetchAndDecodeTargetContext(ctx, target)
	if ctx.Err() != nil {
		return result, true, ctx.Err()
	}
	if e != nil {
		result.ResolutionState = "located_bytes_unavailable"
		result.VerificationState = "Saved location only"
		result.Note = "The saved TX ID lookup gives this position. Open its block to verify the transaction bytes."
		return result, true, nil
	}
	if b.Hash != loc.BlockHash || b.Height != loc.Height || loc.TxIndex >= len(b.Transactions) || b.Transactions[loc.TxIndex].TxID != id || !b.Verification.HeaderChainMatch {
		return result, true, fmt.Errorf("the saved TX ID position disagrees with the block. Recheck the field and its lookup")
	}
	latest, e := a.blockHashTarget(loc.Height)
	if e != nil || latest.HashDisplay != loc.BlockHash {
		return result, true, errBitcoinSnapshot
	}
	result.BitcoinPeer, result.SourceNetwork, result.FromCache = b.SourcePeer, b.SourceNetwork, b.FromCache
	result.Transaction = b.Transactions[loc.TxIndex]
	result.TransactionVerified, result.LocatorVerified = true, true
	result.VerificationState = b.VerificationState
	return result, true, nil
}
