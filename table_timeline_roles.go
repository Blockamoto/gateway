package main

// Timeline assignments are definitions, not templates. The column, lookup and
// state writers consume these exact programs. The list of shape names is the
// consumer contract. It carries no hidden defaults for a sources-only profile.
import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const timelineColumns = "outputs"

var errMissingRole = errors.New("create this Timeline track in Index recipes before indexing")
var errTimelineResult = errors.New("this formula does not reproduce the checked Bitcoin field required by its Timeline track")

type timelineOverview struct {
	SourcesOnly bool              `json:"sources_only"`
	Revision    string            `json:"revision"`
	Enabled     []string          `json:"enabled"`
	Names       map[string]string `json:"names"`
}

func timelineRole(id string) string {
	switch id {
	case transactionsValue, transactionsScript, timelineColumns:
		return timelineColumns
	case coinTrack:
		return coinTrack
	}
	if isLocator(id) {
		return id
	}
	return ""
}

func (p tableStorePin) fromSources() bool { return p.app != nil && p.app.sourcesOnly }

func (b transactionsBook) timelineLayout() string {
	if b.SourcesOnly {
		return indexDigest([]string{"gateway.timeline.sources/1", indexV1Contract, outputMagic})
	}
	return transactionsLayout()
}

func (b *transactionsBook) hasRole(id string) bool {
	if !b.SourcesOnly {
		return true
	}
	for _, m := range b.Roles {
		if m.ID == id {
			return true
		}
	}
	return false
}

func (b *transactionsBook) validTimeline() bool {
	if len(b.Roles) > len(locatorIDs)+2 {
		return false
	}
	prev := ""
	for _, m := range b.Roles {
		if m.ID <= prev || m.ID != timelineRole(m.ID) || m.Contract != indexV1Contract || !recipeStoreHashValid(m.Revision) {
			return false
		}
		prev = m.ID
	}
	if !b.SourcesOnly {
		return true
	}
	if b.hasOutputColumns() && !b.hasRole(timelineColumns) {
		return false
	}
	for _, id := range locatorIDs {
		h := b.lookup(id, "")
		if (len(h.Pieces) > 0 || len(h.Runs) > 0) && !b.hasRole(id) {
			return false
		}
	}
	return true
}

// Keep the public byte contract exact. A private copy may deliberately
// choose other offsets, amounts, keys or eligibility conditions.
func compileTimeline(def streamDefinition) (*indexProgram, error) {
	prog, e := compileStream(def, def.Storage == "columns")
	if e != nil {
		return nil, e
	}
	if timelineRole(prog.id) == "" {
		return nil, errors.New("choose a Timeline result type or save a private state recipe")
	}
	if prog.witnessID {
		return nil, errors.New("Timeline transaction lookup requires txid")
	}
	if prog.id == coinTrack {
		bound, _, e := indexOptionSource(def)
		if e != nil {
			return nil, e
		}
		if _, e = bindIndexEvents(bound, false, true); e != nil {
			return nil, fmt.Errorf("Chain State requires replayable events: %w", e)
		}
	}
	prog.timeline = true
	return prog, nil
}

// A field run pins a complete set, even when that set is empty. New editor
// assignments take effect on a subsequent run. Private results use p.programs.
func (p *tableStorePin) resolveTimeline() error {
	if p.roles != nil {
		return nil
	}
	programs := indexBindings{}
	if !p.fromSources() {
		for id, prog := range reviewedPrograms {
			programs[id] = prog
		}
		programs[timelineColumns] = outputColumnProgram
	}
	if !p.legacyTransactions {
		b, e := p.transactionBook()
		if e != nil {
			return e
		}
		for _, m := range b.Roles {
			prog, e := compileTimeline(m.Definition)
			if e != nil || prog.id != m.ID || prog.hash != m.Revision {
				return fmt.Errorf("cannot verify saved Timeline definition for %s", m.ID)
			}
			programs[m.ID] = prog
		}
	} else if p.fromSources() {
		return errMissingRole
	}
	p.roles = programs
	return nil
}

func (p tableStorePin) overview() timelineOverview {
	v := timelineOverview{SourcesOnly: p.fromSources(), Enabled: []string{}, Names: map[string]string{}}
	hashes := []string{fieldStoreKey(p), indexV1Contract}
	for _, id := range append(slices.Clone(locatorIDs[:]), timelineColumns, coinTrack) {
		if x := p.program(id); x != nil {
			v.Enabled = append(v.Enabled, id)
			hashes = append(hashes, id, x.hash)
			if x.timeline {
				v.Names[id] = x.definition.Name
				hashes = append(hashes, "assigned")
			}
		}
	}
	v.Revision = indexDigest(hashes)
	return v
}

func (a *app) editTimeline(ctx context.Context, q streamQuery) (any, error) {
	if q.Definition == nil || q.Track != nil || q.Query != nil || (q.Action != "preview-track" && q.Example != nil) {
		return nil, errors.New("select a Timeline definition")
	}
	x, e := compileTimeline(*q.Definition)
	if e != nil {
		return nil, e
	}
	if q.Action == "preview-track" {
		return a.previewIndex(ctx, x, q.Example)
	}
	if q.Action == "check-track" {
		return x.card(true), nil
	}
	if q.ID != x.id || q.Revision != x.hash || !recipeStoreHashValid(q.Profile) {
		return nil, errors.New("check this Timeline definition before assigning it")
	}
	c := &a.fieldRun
	if !c.op.TryLock() {
		return nil, errors.New("wait for the current job change, then try again")
	}
	defer c.op.Unlock()
	if c.closed {
		return nil, errStateChanged
	}
	if run := c.snapshot(); run != nil && (run.active() || run.State == "paused") {
		for _, t := range run.Tracks {
			if role := timelineRole(t.ID); role == x.id || x.id == coinTrack && trackRole(t.fieldRunTrack) != 0 {
				return nil, errors.New("stop the affected Timeline run before changing its definition")
			}
		}
	}
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return nil, e
	}
	if e = p.writable(); e != nil {
		return nil, e
	}
	if p.legacyTransactions {
		return nil, errors.New("use a fresh shared store for Timeline assignments")
	}
	if e = p.resolveTimeline(); e != nil {
		return nil, e
	}
	if p.overview().Revision != q.Profile {
		return nil, errors.New("the Timeline changed. Reopen Index recipes and check the definition again")
	}
	if old := p.program(x.id); old != nil && old.timeline && old.hash == x.hash {
		return x.card(true), nil
	}
	// Never relabel existing bytes, even for an apparently equivalent rule.
	inUse := errors.New("this track has saved results. Keep its definition or clear the affected results first")
	if x.id == coinTrack {
		if e = p.readCoins(ctx, func(_ *tableStateDB, h stateHead) error {
			if len(h.Frames) > 0 {
				return inUse
			}
			return nil
		}); e != nil {
			return nil, e
		}
	}
	e = p.updateTransactions(ctx, func(b *transactionsBook) error {
		if x.id == timelineColumns && b.hasOutputColumns() {
			return inUse
		}
		if isLocator(x.id) {
			h := b.lookup(x.id, "")
			if len(h.Pieces) > 0 || len(h.Runs) > 0 {
				return inUse
			}
		}
		b.Roles = slices.DeleteFunc(b.Roles, func(m streamManifest) bool { return m.ID == x.id })
		b.Roles = append(b.Roles, x.manifest())
		slices.SortFunc(b.Roles, func(a, b streamManifest) int { return strings.Compare(a.ID, b.ID) })
		return nil
	})
	if e != nil {
		return nil, e
	}
	return x.card(true), nil
}

// Bootstrap only assigns rows from this profile. The checked writer also
// verifies missing assignments and never relies on a browser preference.
func (a *app) timelineBootstrap() timelineOverview {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if p, e := a.pinTableStoreLocked(); e == nil && p.resolveTimeline() == nil {
		return p.overview()
	}
	return tableStorePin{app: a}.overview()
}
