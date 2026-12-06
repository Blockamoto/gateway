package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

type bSatRequest struct {
	Height           int64
	Sat, Offset      uint64
	Outpoint, Cursor string
}
type bSatPosition struct {
	Recipe        string    `json:"recipe"`
	Revision      string    `json:"revision"`
	Height        int64     `json:"height"`
	Hash          string    `json:"block_hash"`
	Unit          string    `json:"unit,omitempty"`
	State         string    `json:"state"`
	Next          string    `json:"next,omitempty"`
	Scanned       int       `json:"scanned"`
	Sat           *uint64   `json:"sat,omitempty"`
	Offset        *uint64   `json:"offset,omitempty"`
	Outpoint      string    `json:"outpoint,omitempty"`
	Value         *uint64   `json:"value_sats,omitempty"`
	CreatedHeight *int64    `json:"created_height,omitempty"`
	Tx            *int      `json:"tx_index,omitempty"`
	Ranges        [][]int64 `json:"ranges,omitempty"`
	Range         []int64   `json:"range,omitempty"`
	RangeCount    int       `json:"range_count,omitempty"`
}

func (a *app) handleBSatPosition(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	for k, v := range params {
		switch k {
		case "recipe", "revision", "height", "sat", "outpoint", "offset", "cursor":
		default:
			jsonError(w, 400, fmt.Errorf("unknown sat position field %q", k))
			return
		}
		if len(v) != 1 {
			jsonError(w, 400, fmt.Errorf("supply one %s", k))
			return
		}
	}
	h, err := bBrowserNumber(params, "height", -1)
	if err != nil || h < 0 || !readableBTrackID(params.Get("recipe")) || !recipeStoreHashValid(params.Get("revision")) {
		jsonError(w, 400, fmt.Errorf("choose a recipe revision and snapshot height"))
		return
	}
	q := bSatRequest{Height: h, Outpoint: params.Get("outpoint"), Cursor: params.Get("cursor")}
	key := "sat"
	if params.Has("outpoint") || params.Has("offset") {
		if _, _, err = recipeUTXOOutpoint(q.Outpoint); err != nil || params.Has("sat") || params.Has("cursor") {
			jsonError(w, 400, fmt.Errorf("choose a sat or an output and offset"))
			return
		}
		key = "offset"
	}
	n, err := strconv.ParseUint(params.Get(key), 10, 64)
	if err != nil || n >= theoreticalSatSupply() || strconv.FormatUint(n, 10) != params.Get(key) {
		jsonError(w, 400, fmt.Errorf("invalid %s", key))
		return
	}
	if key == "sat" {
		q.Sat = n
	} else {
		q.Offset = n
	}
	e, err := readBTrackFile(a.dataDir, params.Get("recipe"), params.Get("revision"))
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	eligible := false
	for _, choice := range e.snapshotChoices() {
		if choice.Mode == "sat_ranges" && choice.Field == "" {
			eligible = true
			break
		}
	}
	if !eligible || e.State.Origin != 0 {
		jsonError(w, 400, fmt.Errorf("choose an unfiltered Sat ranges ledger from Genesis"))
		return
	}
	result, err := a.bSatPositionAt(r.Context(), e, q)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}

// Each offset is relative to the whole coin, even when a preceding span runs
// backwards. A span is [low, high) with an optional signed direction.
func bSatInRanges(ranges [][]int64, value, issued uint64, q bSatRequest) (*bSatPosition, error) {
	var found *bSatPosition
	var base uint64
	for _, span := range ranges {
		if (len(span) != 2 && len(span) != 3) || span[0] < 0 || span[1] <= span[0] || uint64(span[1]) > issued ||
			len(span) == 3 && span[2] != 1 && span[2] != -1 {
			return nil, fmt.Errorf("invalid saved sat range")
		}
		lo, hi := uint64(span[0]), uint64(span[1])
		length := hi - lo
		if length > value-base {
			return nil, fmt.Errorf("sat ranges exceed output value")
		}
		reversed := len(span) == 3 && span[2] == -1
		sat, offset := q.Sat, q.Offset
		if q.Outpoint == "" && lo <= sat && sat < hi {
			offset = base + sat - lo
			if reversed {
				offset = base + hi - 1 - sat
			}
		} else if q.Outpoint != "" && offset >= base && offset-base < length {
			sat = lo + (offset - base)
			if reversed {
				sat = hi - 1 - (offset - base)
			}
		} else {
			base += length
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("sat occurs twice in this output")
		}
		found = &bSatPosition{Sat: &sat, Offset: &offset, Range: span, RangeCount: len(ranges)}
		if len(ranges) <= 64 {
			found.Ranges = ranges
		}
		base += length
	}
	if base != value {
		return nil, fmt.Errorf("sat ranges do not cover output value")
	}
	if q.Outpoint != "" && found == nil {
		return nil, fmt.Errorf("offset outside output of %d sats", value)
	}
	return found, nil
}

func (a *app) bSatPositionAt(ctx context.Context, e bTrackEntry, q bSatRequest) (bSatPosition, error) {
	return a.bSatPositionPage(ctx, e, q, 8192)
}

func (a *app) bSatPositionPage(ctx context.Context, e bTrackEntry, q bSatRequest, budget int) (bSatPosition, error) {
	var empty bSatPosition
	hash, err := a.bTrackHeader(q.Height)
	if err != nil {
		return empty, err
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		return empty, err
	}
	raw, unit, found, err := s.Read(ctx, q.Height, hash)
	if err != nil {
		return empty, err
	}
	reply := bSatPosition{Recipe: e.ID, Revision: e.Revision, Height: q.Height, Hash: hash, Unit: unit, State: "not_run"}
	if found {
		cp, err := e.checkpoint(raw, q.Height, hash)
		if err != nil {
			return empty, err
		}
		purpose := "sat-position/" + strconv.FormatUint(q.Sat, 10)
		q.Cursor, err = openBSnapshotPage(s, q.Height, hash, unit, purpose, q.Cursor)
		if err != nil {
			return empty, err
		}
		// A continuation is a view of the previously verified immutable
		// checkpoint. Recheck its selected header and unit on each page.
		// An unissued sat is excluded by height alone, independent of the tree.
		if q.Cursor == "" && (q.Outpoint != "" || q.Sat < firstSatAtHeight(q.Height+1)) {
			if err = a.verifyBTrackHistory(ctx, s, e, q.Height, hash, unit); err != nil {
				return empty, err
			}
		}
		tree, err := s.keyedTree(ctx, cp.Root)
		if err != nil {
			return empty, err
		}
		if err = reply.locate(ctx, tree, q, budget); err != nil {
			return empty, err
		}
		reply.Next = signBSnapshotPage(s, q.Height, hash, unit, purpose, reply.Next)
	} else if q.Cursor != "" {
		return empty, fmt.Errorf("sat snapshot changed, restart the lookup")
	}
	if selected, err := a.bTrackHeader(q.Height); err != nil || selected != hash {
		return empty, fmt.Errorf("selected chain changed during sat lookup")
	}
	return reply, ctx.Err()
}

func (reply *bSatPosition) locate(ctx context.Context, tree *ordinalTree, q bSatRequest, budget int) error {
	reply.State = "not_live"
	scope := "sat-position/" + strconv.FormatUint(q.Sat, 10)
	after, err := bSnapshotAfter(reply.Unit, scope, q.Cursor)
	if err != nil {
		return err
	}
	// A future issuance cannot appear in this snapshot, regardless of which
	// allocation policy the recipe uses. Avoid a full live-set scan.
	if q.Outpoint == "" && q.Sat >= firstSatAtHeight(q.Height+1) {
		return ctx.Err()
	}
	stop := errors.New("sat page complete")
	last := ""
	size := 0
	inspect := func(kv ordinalKV) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if budget <= 0 || size >= 8<<20 {
			reply.State, reply.Next = "continue", bSnapshotCursor(reply.Unit, scope, last)
			return stop
		}
		budget--
		size += len(kv.Value)
		last = kv.Key
		if len(kv.Value) == 0 || kv.Value[0] != '{' {
			if q.Outpoint != "" {
				return fmt.Errorf("invalid keyed sat output")
			}
			return nil
		}
		var coin struct {
			Outpoint, Txid, State string
			Vout                  *uint32
			Height                *int64
			Tx                    *int    `json:"tx_index"`
			Value                 *uint64 `json:"value_sats"`
			Ranges                [][]int64
		}
		decodeErr := json.Unmarshal(kv.Value, &coin)
		// Other operations share this keyed tree, including custom markers.
		if q.Outpoint == "" && (coin.Outpoint == "" || recipeStoreHash([]byte("coin/"+coin.Outpoint)) != kv.Key) {
			return nil
		}
		if decodeErr != nil {
			return decodeErr
		}
		id, vout, err := recipeUTXOOutpoint(coin.Outpoint)
		if err != nil || q.Outpoint != "" && q.Outpoint != coin.Outpoint || coin.Txid != id || coin.Vout == nil || *coin.Vout != vout ||
			coin.Height == nil || *coin.Height < 1 || *coin.Height > q.Height || coin.Value == nil || coin.Tx == nil || *coin.Tx < 0 || coin.Ranges == nil || coin.State != "unspent" {
			return fmt.Errorf("invalid live sat output")
		}
		reply.Scanned++
		match, err := bSatInRanges(coin.Ranges, *coin.Value, firstSatAtHeight(*coin.Height+1), q)
		if err != nil || match == nil {
			return err
		}
		reply.State, reply.Sat, reply.Offset = "found", match.Sat, match.Offset
		reply.Outpoint, reply.Value, reply.CreatedHeight, reply.Tx = coin.Outpoint, coin.Value, coin.Height, coin.Tx
		reply.Range, reply.RangeCount, reply.Ranges = match.Range, match.RangeCount, match.Ranges
		return stop
	}
	if q.Outpoint != "" {
		key := "coin/" + q.Outpoint
		values, err := readTrackKeys(tree, []string{key})
		if err != nil {
			return err
		}
		if values[key] == nil {
			return ctx.Err()
		}
		err = inspect(ordinalKV{Key: recipeStoreHash([]byte(key)), Value: values[key]})
		if errors.Is(err, stop) {
			return nil
		}
		return err
	}
	err = tree.walkAfter(after, inspect)
	if errors.Is(err, stop) {
		return nil
	}
	return err
}
