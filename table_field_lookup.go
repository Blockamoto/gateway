package main

import (
	"context"
	"fmt"
	"strings"
)

// Only build the ordinary lookup for the chosen primary field, scoped to
// each checked source revision. This memo is private to one worker and
// never used to answer a search. Search still verifies the actual catalogue.
func fieldLookupKey(id string, p secondarySource) string {
	return id + "/" + p.Kind + "/" + p.ID
}
func (f *fieldRunner) nextLookup(t fieldRunTrack, mask bitcoinFields, first, end int64, sources []*tableSegmentStatus) *secondarySource {
	for _, span := range f.shortSpans(t, mask) {
		if span.To < first || span.From > end {
			continue
		}
		p := secondarySource{Kind: "bitcoin", Revision: f.snapshots.Revision}
		if p.Revision != "" && f.lookups[fieldLookupKey(t.ID, p)] != p.Revision {
			return &p
		}
	}
	for _, s := range sources {
		if s.VerifiedThrough < first || s.From > end || s.Segments == 0 || s.Checked != s.Segments ||
			s.Through != s.VerifiedThrough || s.State != "ready" && !s.secondaryPrefix() {
			continue
		}
		p := secondarySource{Kind: "segments", ID: s.ID, Revision: s.Revision}
		if s.Live {
			p.Kind = "live"
		}
		if f.lookups[fieldLookupKey(t.ID, p)] != p.Revision {
			return &p
		}
	}
	return nil
}

// One normal build batch per turn under the same slot, chain and folder
// locks as manual builds. Never repair damaged data on behalf of the user.
func (f *fieldRunner) advanceLookup(ctx context.Context, t *fieldRunProgress, p secondarySource) error {
	table, field, _ := strings.Cut(t.ID, ".")
	switch table {
	case "blocks":
		table = "header"
	case "script":
		table = "operations"
	}
	s := f.service
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if err := f.pin.check(); err != nil {
		return err
	}
	d, err := s.secondaryBitcoinLocked(ctx, f.pin, p)
	if err != nil {
		return err
	}
	if !d.allows(table, field) {
		return fmt.Errorf("check the saved column for %s", t.ID)
	}
	m := secondaryManifest{Source: p, Table: table, Field: field}
	index, err := loadSecondaryIndex(f.pin, p, m.id())
	if err != nil {
		return err
	}
	state := ""
	if index.tag != "" {
		state = index.info(p, d).State
	}
	if index.tag != "" && index.manifest.Manual {
		f.lookups[fieldLookupKey(t.ID, p)] = p.Revision
		return nil
	}
	if state == "damaged" {
		return fmt.Errorf("the secondary index for %s needs a manual rebuild", t.ID)
	}
	if state != "ready" {
		prev := index.tag
		if err = m.build(ctx, f.pin, d, index, false); err != nil {
			return err
		}
		index, err = loadSecondaryIndex(f.pin, p, m.id())
		if err != nil {
			return err
		}
		info := index.info(p, d)
		if info.State == "updating" && index.tag != prev {
			t.Message = fmt.Sprintf("Secondary index: %d of %d parts.", info.Parts, info.TotalParts)
			return nil
		}
		if info.State != "ready" || index.tag == "" {
			return fmt.Errorf("check the last secondary index part for %s", t.ID)
		}
	}
	f.lookups[fieldLookupKey(t.ID, p)] = p.Revision
	return nil
}
