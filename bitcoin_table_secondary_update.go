package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"./internal/updateapply"
)

// A long run only grows. A rolling release removes expired pieces before
// synchronising the new tail. Never retire unrelated work on append.
func (m secondaryManifest) prefixOf(d secondaryData) bool {
	if m.pieceCount() > d.partCount() {
		return false
	}
	if m.Directory != nil && !m.Directory.matches(d) {
		return false
	}
	start := m.pieceCount() - len(m.Pieces)
	for n, piece := range m.Pieces {
		part, err := d.part(context.Background(), start+n)
		if err != nil || piece.Revision != part.Revision {
			return false
		}
	}
	return true
}

// Synchronise only lookup columns the owner previously chose. A failed
// maintenance operation leaves an old revision (and therefore a scan, never
// stale hits). It cannot roll back a successful primary save, grant network
// access, resume an interrupted user build or verify a calculated result.
func maintainSecondaryIndexes(ctx context.Context, pin tableStorePin, src secondarySource, d secondaryData) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ids, err := secondaryIndexIDs(pin, src)
	if err != nil {
		return err
	}
	var first error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		old, err := loadSecondaryIndex(pin, src, id)
		switch {
		case err != nil:
		case old.broken || (src.Kind == "live" || src.Kind == "segments") && !old.manifest.prefixOf(d):
			err = errSecondaryShard
		case old.tag == "" || old.manifest.Source == src:
			continue
		default:
			next := old.manifest
			next.Source = src
			switch {
			case !d.allows(next.Table, next.Field):
				// Do not retain values for a field removed from this source.
				next.Pieces, next.Directory, next.Version = nil, nil, 1
				err = next.save(ctx, pin)
				if err == nil {
					err = old.manifest.releaseAll(ctx, pin)
				}
			case next.Paused || next.Manual:
				continue
			default:
				err = next.build(ctx, pin, d, old, false)
			}
		}
		if first == nil && err != nil {
			first = err
		}
	}
	return first
}

// Called only after the primary commit under its existing folder and chain
// locks. Avoid decoding any source when there is no secondary index folder.
func (a *app) refreshSavedSecondaries(ctx context.Context, pin tableStorePin, src secondarySource) error {
	dir := src.dir(pin)
	if err := updateapply.CheckPath(dir); err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("the secondary index location is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var data secondaryData
	switch src.Kind {
	case "hashes":
		data, err = a.secondaryHashesLocked(ctx, src)
	case "bitcoin":
		// The fixed range has no segment catalogue and needs no segment slot.
		data, err = (&tableSegments{app: a}).secondaryBitcoinLocked(ctx, pin, src)
	case "calculation":
		var dir string
		dir, err = a.tableRunDir()
		if err != nil {
			return err
		}
		var receipt tableRunSummary
		receipt, err = readTableRun(dir, src.ID, true)
		if err != nil {
			return err
		}
		if receipt.Revision != src.Revision || receipt.State == "damaged" {
			return fmt.Errorf("saved result changed before lookup refresh")
		}
		data, err = secondaryResultData(ctx, receipt)
	default:
		return fmt.Errorf("unsupported secondary update")
	}
	if err != nil {
		return err
	}
	return maintainSecondaryIndexes(ctx, pin, src, data)
}
