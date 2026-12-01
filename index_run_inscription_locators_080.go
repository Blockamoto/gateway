package main

import (
	"context"
	"errors"
	"fmt"
)

var errInscriptionLocatorRepairRequired080 = errors.New("Conventional ID locators require explicit repair")

// The optional output is independently committed. Reconcile and compare both
// selected heads before the native owner advances: a missing optional commit
// is not permission to adopt an orphan or silently replay earlier blocks.
func (a *app) reconcileRunInscriptionLocators080(ctx context.Context, c *indexRunConsumer, authority chainAuthorityView) error {
	if !inscriptionIDsEnabled(c.selection.ConventionalIDs) {
		return nil
	}
	related, err := openIndexStoreContext(ctx, a.dataDir, inscriptionLocatorIndex)
	if err != nil {
		return err
	}
	if err := related.reconcileNativeSelected(ctx, authority.Height, a.addressSelectedHashes(ctx, authority)); err != nil {
		return err
	}
	parent, locator := c.store.checkpoint, related.checkpoint
	if parent == nil && locator == nil {
		return nil
	}
	repair := func(reason string) error {
		return fmt.Errorf("%w: %s; disable Conventional IDs to continue, or explicitly rebuild saved Inscriptions with Conventional IDs enabled", errInscriptionLocatorRepairRequired080, reason)
	}
	if parent == nil || locator == nil {
		return repair("the selected inscription output and related locator do not both have saved heads")
	}
	if parent.Height != locator.Height || parent.BlockHash != locator.BlockHash {
		return repair(fmt.Sprintf("selected inscription output is at %d but its related locator is at %d", parent.Height, locator.Height))
	}
	batch, err := related.readBatch(locator.Commitment)
	if err != nil {
		return err
	}
	if batch.TransactionLocator == nil || batch.TransactionLocator.SourceCommitment != parent.Commitment {
		return repair("the related locator is bound to a different saved inscription result")
	}
	source, err := c.store.readBatch(parent.Commitment)
	if err != nil {
		return err
	}
	if err := validateSparseInscriptionSource(batch.TransactionLocator, source); err != nil {
		return repair(err.Error())
	}
	return nil
}
