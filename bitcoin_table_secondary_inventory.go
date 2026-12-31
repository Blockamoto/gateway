package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"./internal/updateapply"
)

// The workbook owns names, shortcuts and future builds. A saved lookup can
// outlive it. Enumerate existing manifests without acquiring a block, running
// a formula or changing the lookup. Mutations still require the source
// revision, field and manifest ETag in the usual secondary request.
type storedLookup struct {
	secondaryOption
	Key       string        `json:"key"`
	Index     secondaryInfo `json:"index"`
	Available bool          `json:"available"`
}
type storedLookups struct {
	Rows        []storedLookup `json:"rows"`
	Unavailable int            `json:"unavailable"`
}

func (p tableStorePin) indexedDirectories(ctx context.Context) (map[string]bool, error) {
	found := make(map[string]bool)
	if !p.legacyTransactions {
		b, e := p.transactionBook()
		if e != nil {
			return nil, e
		}
		for _, r := range b.Results {
			if r.kind() == txKeyManifest {
				found[r.Key[2:2+secondaryFolderDigits]] = true
			}
		}
	}
	dir := p.secondaryDir()
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	f, err := os.Open(dir)
	if errors.Is(err, os.ErrNotExist) {
		return found, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		files, err := f.ReadDir(128)
		if err == io.EOF {
			return found, nil
		}
		if err != nil {
			return nil, err
		}
		for _, e := range files {
			if e.IsDir() && len(e.Name()) == secondaryFolderDigits {
				found[e.Name()] = true
			}
		}
	}
}

func (s *tableSegments) secondaryInventory(ctx context.Context) (storedLookups, error) {
	out := storedLookups{Rows: []storedLookup{}}
	gatewayIndexFolderMu.RLock()
	p, err := s.app.pinTableStoreLocked()
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return out, err
	}
	dirs, err := p.indexedDirectories(ctx)
	if err != nil || len(dirs) == 0 {
		return out, err
	}
	options, err := s.secondaryOptions(ctx)
	if err != nil {
		return out, err
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if err := p.check(); err != nil {
		return out, err
	}
	for _, o := range options {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		src := o.secondarySource
		if !src.valid() || !dirs[filepath.Base(src.dir(p))] {
			continue
		}
		ids, err := secondaryIndexIDs(p, src)
		if err != nil {
			out.Unavailable++
			continue
		}
		if len(ids) == 0 {
			continue
		}
		d, err := s.secondaryOpenLocked(ctx, p, src)
		if err != nil {
			// A cold or unavailable source cannot establish lookup coverage.
			// A valid manifest can still account for the space in Timeline.
			for _, id := range ids {
				rec, e := loadSecondaryIndex(p, src, id)
				if e != nil || rec.tag == "" || rec.broken {
					out.Unavailable++
					continue
				}
				info := rec.info(src, secondaryData{})
				info.State = "unchecked"
				view := o
				view.Coverage = []bitcoinSpan{}
				out.Rows = append(out.Rows, storedLookup{view, id, info, false})
			}
			continue
		}
		report, err := secondaryDescribe(ctx, p, src, d)
		if err != nil {
			out.Unavailable++
			continue
		}
		for _, info := range report.Indexes {
			key := secondaryManifest{Source: src, Table: info.Table, Field: info.Field}
			view := o
			view.secondaryCoverage = d.coverage(info.Table, info.Field)
			view.From, view.To = d.From, d.To
			out.Rows = append(out.Rows, storedLookup{view, key.id(), info, true})
		}
	}
	return out, ctx.Err()
}
