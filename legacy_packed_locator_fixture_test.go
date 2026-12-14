package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Restore the packed representation used by old private TXID indexes. No
// application run, publishing permission or production counters are forged.
// The fixture writes one checked window, using the real receipt, replay,
// active membership and frame codecs. Readers must authenticate every commit.
func archivePackedWindow064(s *indexStore, blocks ...blockView) error {
	if s.definition.ID != "tx-locator" || s.locatorBatch != nil || len(blocks) == 0 || len(blocks) > int(indexLocatorBatchBlocks) || releaseFeatureAvailable("tx-locator") {
		return errors.New("expected a detached legacy locator window")
	}
	dir := filepath.Join(s.dir, "commits")
	if err := s.makeLocatorDirectories(dir); err != nil {
		return err
	}
	var commits []stagedLocatorCommit
	groups := map[string][]byte{}
	prior := s.checkpoint
	replay := false
	for _, b := range blocks {
		batch, err := singletonBrowseBatch("tx-locator", b, nil)
		if err != nil {
			return err
		}
		c := &batch.Checkpoint
		if prior != nil {
			if c.Height != prior.Height+1 || prior.BlockHash != batch.PreviousBlockHash {
				return fmt.Errorf("inconsistent archive at %d", c.Height)
			}
			c.From, c.PreviousCommitment = prior.From, prior.Commitment
			c.Commitment = checkpointHash(*c)
		}
		path := filepath.Join(dir, c.Commitment+".json")
		if _, err = os.Stat(path); os.IsNotExist(err) {
			raw, e := json.MarshalIndent(batch, "", "  ")
			if e != nil {
				return e
			}
			if err = writeLocatorCommitBytes(path, raw); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			replay = true
		}
		stored, err := s.readBatch(c.Commitment)
		if err != nil {
			return err
		}
		for _, entry := range transactionBatchEntries(stored) {
			r, e := encodeIndexLocator(indexLocatorRecord{TxID: entry.TxID, Height: c.Height, Commit: c.Commitment, TxIndex: int(entry.TxIndex)})
			if e != nil {
				return e
			}
			prefix := entry.TxID[:4]
			groups[prefix] = append(groups[prefix], r...)
		}
		commits = append(commits, stagedLocatorCommit{checkpoint: *c})
		prior = c
	}
	if err := s.syncLocatorDirectory(dir); err != nil {
		return err
	}
	indexLocatorMu.Lock()
	defer indexLocatorMu.Unlock()
	if err := s.requireVisibleLocatorHead(); err != nil {
		return err
	}
	if err := s.appendPackedLocatorGroups(context.Background(), groups, replay); err != nil {
		return err
	}
	if err := s.writeActiveLocatorBatch(commits); err != nil {
		return err
	}
	head := indexHead{Mode: "full", Retention: "ephemeral", LocatorLayout: indexLocatorPackedLayout, Commitment: prior.Commitment}
	if err := atomicWriteJSON(filepath.Join(s.dir, "head.json"), head); err != nil {
		return err
	}
	reopened, err := indexStoreHead(s.profileRoot, s.definition.ID)
	if err != nil {
		return err
	}
	if reopened.checkpoint == nil || reopened.checkpoint.Commitment != prior.Commitment || reopened.head.Published {
		return errors.New("invalid restored locator head")
	}
	s.head, s.checkpoint = reopened.head, reopened.checkpoint
	return nil
}

// Active writer expectations remain executable wherever the producer ships.
// The present build reads saved generations without admitting that producer.
func locatorWindow064(s *indexStore, blocks ...blockView) error {
	if !releaseFeatureAvailable("tx-locator") {
		return archivePackedWindow064(s, blocks...)
	}
	ctx := context.Background()
	if err := s.BeginLocatorBatch(ctx); err != nil {
		return err
	}
	for _, b := range blocks {
		if err := s.appendBlock(b, 0, "ephemeral"); err != nil {
			return err
		}
	}
	return s.FlushLocatorBatch(ctx)
}

func locatorLegacyBlock064(s *indexStore, b blockView) error {
	if !releaseFeatureAvailable("tx-locator") {
		return archiveLocatorBlock064(s, b)
	}
	return s.appendBlock(b, 0, "ephemeral")
}
