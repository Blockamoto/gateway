package main

import (
	"bytes"
	"context"
	"fmt"
	"unicode/utf8"

	"./internal/updateapply"
)

// The column decoder has already validated the JSON and isolated this
// scalar. Avoid a new streaming decoder and intermediate maps per row for
// the workbook's compact values. Escapes retain full JSON semantics.
func (cell childCell) scalar() (secondaryValue, error) {
	switch cell[0] {
	case 'n':
		return secondaryValue{}, nil
	case 'f', 't':
		return secondaryValue{"boolean", string(cell)}, nil
	case '"':
		if bytes.IndexByte(cell, '\\') < 0 && utf8.Valid(cell) {
			return secondaryValue{"text", string(cell[1 : len(cell)-1])}, nil
		}
	case '{':
		const prefix, suffix = `{"$integer":"`, `"}`
		if len(cell) >= len(prefix)+len(suffix) && bytes.HasPrefix(cell, []byte(prefix)) && bytes.HasSuffix(cell, []byte(suffix)) {
			digits := cell[len(prefix) : len(cell)-len(suffix)]
			if bytes.IndexAny(digits, "\\\"") < 0 {
				return secondaryValue{"integer", string(digits)}, nil
			}
		}
	case '[':
		return secondaryValue{}, fmt.Errorf("choose a scalar field instead of an array")
	default:
		return secondaryValue{"integer", string(cell)}, nil
	}
	var value any
	if err := decodeSecondaryJSON(cell, &value); err != nil {
		return secondaryValue{}, err
	}
	return secondaryScalar(value)
}

func (q *childPageRequest) matchCell(cell childCell, expected string) (bool, error) {
	value, err := cell.scalar()
	if err != nil {
		return false, err
	}
	// A direct scan may include text larger than the lookup key limit.
	// Compare it with the same UTF-16 ordering as the saved index.
	if expected == "" && value.Kind == "text" {
		s := q.Search
		if s.Kind != "text" {
			return false, nil
		}
		if s.Upper == nil && !s.Above {
			return value.Value == s.Value, nil
		}
		return (s.NoLower || compareGlobalText(value.Value, s.Value) >= 0) &&
			(s.Above || compareGlobalText(value.Value, *s.Upper) <= 0), nil
	}
	key := ""
	if value.Kind != "" {
		key, err = value.encode()
		if err != nil {
			return false, err
		}
	}
	match := key != "" && !q.seek.below(key) && !q.seek.above(key)
	if expected != "" && (!match || key != expected) {
		return false, fmt.Errorf("saved lookup index disagrees with its projection")
	}
	return match, nil
}

// Caller holds tableRunSlot. Keep the same lock order and receipt checks as
// ordinary secondary filters. Calculation row numbers are local to one part.
// Only an absent or unfinished index permits a scan of the verified column.
func (s *tableSegments) childIndexedSeek(ctx context.Context, src secondarySource, table, field string, seek secondarySeek, rows int) (map[uint32]string, bool, error) {
	if !src.valid() || (src.Kind != "calculation" && src.Kind != "live-calculation") {
		return nil, false, fmt.Errorf("invalid child calculation")
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return nil, false, err
	}
	id := (secondaryManifest{Source: src, Table: table, Field: field}).id()
	index, err := loadSecondaryIndex(pin, src, id)
	if err != nil || index.tag == "" {
		return nil, false, err
	}
	data, err := s.secondaryOpenLocked(ctx, pin, src)
	if err != nil {
		return nil, false, err
	}
	switch index.info(src, data).State {
	case "ready":
	case "updating", "stale":
		return nil, false, nil
	default:
		return nil, false, errSecondaryShard
	}
	m := index.manifest
	if m.Table != table || m.Field != field || m.pieceCount() != 1 || data.partCount() != 1 {
		return nil, false, errSecondaryShard
	}
	piece, err := m.piece(ctx, pin, 0)
	if err != nil || piece.Revision != src.Revision || piece.Rows > 180000 || int(piece.Rows) != rows {
		return nil, false, errSecondaryShard
	}
	if piece.outside(seek) {
		return nil, true, nil
	}
	dir := m.shardDir(pin)
	if err = updateapply.CheckPath(dir); err != nil {
		return nil, false, err
	}
	entries, err := readSecondaryShard(ctx, dir, m.binding(src.Revision), piece.Shard, seek, int(piece.Rows))
	if err != nil {
		return nil, false, err
	}
	result := make(map[uint32]string, len(entries))
	for i, e := range entries {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if e.Row >= piece.Rows || result[e.Row] != "" || seek.below(e.Key) || seek.above(e.Key) {
			return nil, false, errSecondaryShard
		}
		result[e.Row] = e.Key
	}
	return result, true, nil
}
