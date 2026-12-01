package main

import (
	"context"
	"fmt"
)

// A verified shorter selected tip disconnects retained native output above it.
// Missing hashes within that selected chain remain an error, never permission
// to discard coverage. Recheck the captured tip at the existing publication
// fence before replacing the active head; immutable batches remain retained.
func (s *indexStore) reconcileNativeSelected(ctx context.Context, tip int64, hashAt func(int64) (string, error)) error {
	if ctx == nil || tip < 0 || hashAt == nil {
		return fmt.Errorf("selected native tip and authority required")
	}
	switch s.definition.ID {
	case "inscriptions", inscriptionLocatorIndex, "tx-locator", "txo-spender":
	default:
		return fmt.Errorf("native selected-tip reconciliation is unavailable for %s", s.definition.ID)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tipHash, err := hashAt(tip)
	if err != nil {
		return err
	}
	if !validHash(tipHash) {
		return fmt.Errorf("selected native chain anchor unavailable at %d", tip)
	}
	guarded := context.WithValue(ctx, indexRunPublicationKey{}, func() error {
		if err := checkIndexRunPublication(ctx); err != nil {
			return err
		}
		selected, err := hashAt(tip)
		if err != nil {
			return err
		}
		if selected != tipHash {
			return fmt.Errorf("selected native tip changed before recovery publication")
		}
		return ctx.Err()
	})
	priorContext := s.locatorContext
	s.locatorContext = guarded
	defer func() { s.locatorContext = priorContext }()
	return s.reconcile(func(height int64) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if height > tip {
			return "", nil
		}
		hash, err := hashAt(height)
		if err == nil && !validHash(hash) {
			err = fmt.Errorf("selected native chain anchor unavailable at %d", height)
		}
		return hash, err
	})
}
