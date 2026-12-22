package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type secondaryOption struct {
	secondarySource
	secondaryCoverage
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	Name  string `json:"name"`
	State string `json:"state"`
}

func (src secondarySource) valid() bool {
	if !recipeStoreHashValid(src.Revision) {
		return false
	}
	switch src.Kind {
	case "bitcoin", "hashes":
		return src.ID == ""
	case "segments", "live", "calculation", "live-calculation", import079Kind:
		return recipeStoreHashValid(src.ID)
	}
	return false
}

// Use the same catalogue and source checks as the three saved-data tabs.
// The list is advisory. Every actual operation reopens the pinned revision.
func (s *tableSegments) secondarySources(ctx context.Context) (any, error) {
	list, err := s.secondaryOptions(ctx)
	return map[string]any{"sources": list}, err
}

func (s *tableSegments) secondaryOptions(ctx context.Context) ([]secondaryOption, error) {
	list := []secondaryOption{}
	var issues []string
	include := func(kind, id, revision string, from, to int64, name, state string) *secondaryOption {
		if state == "empty" {
			return nil
		}
		coverage := secondaryCoverage{TargetTo: to, Coverage: []bitcoinSpan{}}
		if state == "ready" {
			coverage = secondaryFullCoverage(from, to)
		}
		list = append(list, secondaryOption{secondarySource{kind, id, revision}, coverage, from, to, name, state})
		return &list[len(list)-1]
	}
	q, _ := parseBitcoinFieldQuery("")
	if btc, _, err := s.app.readBitcoinFields(ctx, q); err == nil {
		if row := include("bitcoin", "", btc.Revision, btc.From, btc.To, "Bitcoin data", btc.State); row != nil && btc.State == "partial" {
			row.Partial, row.Coverage = true, btc.Coverage
		}
	} else {
		issues = append(issues, "Bitcoin data")
	}
	if hashes, _, err := s.app.tableBlockHashes(ctx, nil); err == nil {
		include("hashes", "", hashes.Revision, hashes.From, hashes.To, "Block hashes", hashes.State)
	} else {
		issues = append(issues, "Block hashes")
	}
	result := func(kind string, row tableRunSummary) {
		var label struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(row.Definition, &label)
		if label.Name == "" {
			label.Name = "Saved calculation"
		}
		if kind == "live-calculation" {
			if k, _, ok := strings.Cut(label.Name, "@"); ok && recipeStoreHashValid(k) {
				label.Name = "Rolling field"
			}
			label.Name = "Live · " + label.Name
		}
		include(kind, row.ID, row.Revision, row.From, row.To, label.Name, row.State)
	}
	if v, _, err := s.readTableRuns(ctx, ""); err == nil {
		for _, r := range v.(tableRunList).Runs {
			result("calculation", r)
		}
	} else {
		issues = append(issues, "Saved calculations")
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	segment := func(kind, name string, r tableSegmentStatus) {
		if r.Keep > 0 {
			name += fmt.Sprintf(" · keep %d", r.Keep)
		}
		name += " · " + strings.Join(r.Fields, ", ")
		if r.secondaryPrefix() {
			r = s.checkedSecondaryPrefix(ctx, r)
		}
		row := include(kind, r.ID, r.Revision, r.From, r.To, name, r.State)
		if row != nil && r.secondaryPrefix() {
			row.State, row.To, row.secondaryCoverage = "partial", r.Through, r.secondaryCoverage()
		}
	}
	if v, _, err := s.readSegment(ctx, "", nil, false); err == nil {
		for _, r := range v.(map[string]any)["runs"].([]tableSegmentStatus) {
			segment("segments", "Long run", r)
		}
	} else {
		issues = append(issues, "Long runs")
	}
	if v, _, err := s.readLive(ctx, "", ""); err == nil {
		data := v.(tableLiveCatalogue)
		for _, r := range data.Sources {
			segment("live", "Live", r)
		}
		for _, r := range data.Runs {
			result("live-calculation", r.tableRunSummary)
		}
	} else {
		issues = append(issues, "Live data")
	}
	if opts, e := s.importOptions(ctx); e != nil {
		issues = append(issues, "Imported tables")
	} else {
		list = append(list, opts...)
	}
	for _, name := range issues {
		include("bitcoin", "", "", 0, -1, name, "unavailable")
	}
	return list, ctx.Err()
}

// Recheck the original hash column directly while the source lock is held.
// A saved hash from a former formula cannot be treated as a current value.
func (a *app) secondaryHashesLocked(ctx context.Context, src secondarySource) (secondaryData, error) {
	var empty secondaryData
	path, err := a.tableHashPath()
	if err != nil {
		return empty, err
	}
	raw, err := recipeStoreReadBounded(path, tableFieldMaxBytes)
	if err != nil || recipeStoreHash(raw) != src.Revision {
		return empty, fmt.Errorf("the saved block hash range changed. Check it again")
	}
	d, values, err := decodeTableField(raw, sha256.Size)
	if err != nil || d.tableFieldSpec != tableBlockHashSpec() {
		return empty, fmt.Errorf("the saved block hash definition changed")
	}
	if _, err = a.verifyTableHashesLocked(ctx, d, values); err != nil {
		return empty, err
	}
	fields := map[string][]string{"blocks": {"height", "block_hash"}}
	part := secondaryPart{Revision: src.Revision}
	part.Open = func(ctx context.Context, table, field string) (secondaryRows, error) {
		if table != "blocks" || field != "height" && field != "block_hash" {
			return secondaryRows{}, fmt.Errorf("choose a saved block field")
		}
		n := uint32(d.To - d.From + 1)
		value := func(i uint32) string { return hex.EncodeToString(values[i*sha256.Size : (i+1)*sha256.Size]) }
		return secondaryRows{
			Count: n, At: func(i uint32) (any, error) {
				if i >= n {
					return nil, fmt.Errorf("block is outside saved range")
				}
				if field == "height" {
					return d.From + int64(i), nil
				}
				return value(i), nil
			}, Locate: func(i uint32) (bitcoinRow, error) {
				if i >= n {
					return nil, fmt.Errorf("block is outside saved range")
				}
				return bitcoinRow{"height": d.From + int64(i), "block_hash": value(i)}, nil
			},
		}, ctx.Err()
	}
	return secondaryData{From: d.From, To: d.To, Fields: fields, Parts: []secondaryPart{part}}, nil
}

func (s *tableSegments) secondaryOpenLocked(ctx context.Context, pin tableStorePin, src secondarySource) (secondaryData, error) {
	switch src.Kind {
	case import079Kind:
		return s.app.openImportedLocked(ctx, pin, src)
	case "bitcoin", "segments", "live":
		return s.secondaryBitcoinLocked(ctx, pin, src)
	case "hashes":
		return s.app.secondaryHashesLocked(ctx, src)
	case "calculation", "live-calculation":
		return s.secondaryCalculationLocked(ctx, pin, src)
	}
	return secondaryData{}, fmt.Errorf("unknown saved source")
}
