package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// TXIO joins only complete, direct Alchemy fields from one pinned revision.
// Collection names are presentation details. Never pair rows by list order.
type bTXIOFields map[string]string

func bTXIOSources(e bTrackEntry) (bTXIOFields, error) {
	names := bTXIOFields{}
	for _, field := range []string{"decoded_tx", "decoded_input", "decoded_output", "prev_txid", "prev_vout", "value_sats", "script_pubkey"} {
		if bottle := e.directFieldBottle(field); bottle != "" {
			names[bottle] = field
		}
	}
	if e.directFieldBottle("decoded_tx") == "" && e.directFieldBottle("decoded_input") == "" &&
		(e.directFieldBottle("prev_txid") == "" || e.directFieldBottle("prev_vout") == "") {
		return nil, fmt.Errorf("collect Transactions, Inputs, or both previous transaction ID and previous output number without filters")
	}
	return names, nil
}

type bTXIOInput struct {
	ID string  `json:"prev_txid"`
	N  *uint32 `json:"prev_vout"`
}

func (in bTXIOInput) point() string { return in.ID + ":" + strconv.FormatUint(uint64(*in.N), 10) }

type bTXIOOutput struct {
	Amount *uint64 `json:"value_sats,omitempty"`
	Script *string `json:"script_pubkey,omitempty"`
}
type bTXIOFact struct {
	Height int64  `json:"height"`
	Hash   string `json:"block_hash"`
	Tx     int    `json:"tx_index"`
	ID     string `json:"txid"`
	Input  *int   `json:"input_index,omitempty"`
	Output *int   `json:"output_index,omitempty"`
	bTXIOOutput
}
type bTXIOResult struct {
	Funding      *bTXIOFunding `json:"funding,omitempty"`
	Recipe       string        `json:"recipe"`
	Revision     string        `json:"revision"`
	From         int64         `json:"from"`
	To           int64         `json:"to"`
	Outpoint     string        `json:"outpoint"`
	State        string        `json:"state"`
	Built        int           `json:"built"`
	Covered      int64         `json:"covered"`
	Missing      int64         `json:"missing"`
	FirstMissing *int64        `json:"first_missing,omitempty"`
	Creations    []bTXIOFact   `json:"creations"`
	Spends       []bTXIOFact   `json:"spends"`
}

type bTXIOTx struct {
	Inputs  []bTXIOInput  `json:"inputs"`
	Outputs []bTXIOOutput `json:"outputs"`
}

func bTXIORows(ctx context.Context, result bTrackResult, fields bTXIOFields) ([]bTXIOTx, error) {
	return bTXIOReadRows(ctx, result, fields, true)
}

// A separate output collection need not have retained the inputs. Whole
// transaction collections still validate every input and output.
func bTXIOReadRows(ctx context.Context, result bTrackResult, fields bTXIOFields, needInputs bool) ([]bTXIOTx, error) {
	bad := fmt.Errorf("incomplete, conflicting or malformed TXIO rows at height %d", result.Height)
	inv := result.Transactions
	if len(inv) == 0 || (result.TransactionCount != 0 && result.TransactionCount != len(inv)) {
		return nil, bad
	}
	txs := make([]bTXIOTx, len(inv))
	var inputCount, outputCount int64
	needValues, needScripts := false, false
	for _, f := range fields {
		needInputs = needInputs || f == "decoded_tx"
		needValues = needValues || f == "value_sats" || f == "decoded_output" || f == "decoded_tx"
		needScripts = needScripts || f == "script_pubkey" || f == "decoded_output" || f == "decoded_tx"
	}
	for i, t := range inv {
		// Conservative bounds for a single Bitcoin block, before allocating.
		if t.Index != i || !recipeStoreHashValid(t.ID) || t.Inputs < 1 || t.Outputs < 1 ||
			t.Inputs > 100000 || t.Outputs > 450000 || (i == 0 && t.Inputs != 1) {
			return nil, bad
		}
		inputCount += int64(t.Inputs)
		outputCount += int64(t.Outputs)
		if inputCount > 100000 || outputCount > 450000 {
			return nil, bad
		}
		if needInputs {
			txs[i].Inputs = make([]bTXIOInput, t.Inputs)
		}
		txs[i].Outputs = make([]bTXIOOutput, t.Outputs)
	}
	seen := make(map[struct {
		field string
		tx, n int
	}]bool)
	for ri, row := range result.Rows {
		if ri%1024 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var bottle string
		if json.Unmarshal(row.Fields["bottle"], &bottle) != nil || bottle == "" {
			return nil, bad
		}
		f := fields[bottle]
		if f == "" {
			continue
		}
		if string(row.Fields["from_height"]) != strconv.FormatInt(result.Height, 10) || row.Tx == nil || *row.Tx < 0 || *row.Tx >= len(inv) || row.Item != nil {
			return nil, bad
		}
		i := *row.Tx
		if string(row.Fields["txid"]) != strconv.Quote(inv[i].ID) || string(row.Fields["tx_index"]) != strconv.Itoa(i) ||
			string(row.Fields["height"]) != strconv.FormatInt(result.Height, 10) || string(row.Fields["block_hash"]) != strconv.Quote(result.Hash) {
			return nil, bad
		}
		tx := &txs[i]
		n := -1
		switch f {
		case "decoded_tx":
			if row.Input != nil || row.Output != nil {
				return nil, bad
			}
		case "prev_txid", "prev_vout", "decoded_input":
			if row.Input == nil || row.Output != nil || *row.Input < 0 || *row.Input >= len(tx.Inputs) || string(row.Fields["input_index"]) != strconv.Itoa(*row.Input) {
				return nil, bad
			}
			n = *row.Input
		default:
			if row.Output == nil || row.Input != nil || *row.Output < 0 || *row.Output >= len(tx.Outputs) || string(row.Fields["output_index"]) != strconv.Itoa(*row.Output) {
				return nil, bad
			}
			n = *row.Output
		}
		k := struct {
			field string
			tx, n int
		}{f, i, n}
		if seen[k] {
			return nil, bad
		}
		seen[k] = true
		raw := row.Fields["value"]
		var in bTXIOInput
		var out bTXIOOutput
		switch f {
		case "prev_txid":
			if json.Unmarshal(raw, &in.ID) != nil || in.ID == "" {
				return nil, bad
			}
		case "prev_vout":
			if json.Unmarshal(raw, &in.N) != nil || in.N == nil {
				return nil, bad
			}
		case "value_sats":
			if json.Unmarshal(raw, &out.Amount) != nil || out.Amount == nil {
				return nil, bad
			}
		case "script_pubkey":
			if json.Unmarshal(raw, &out.Script) != nil || out.Script == nil {
				return nil, bad
			}
		default:
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return nil, bad
			}
			switch f {
			case "decoded_tx":
				var full bTXIOTx
				if json.Unmarshal([]byte(s), &full) != nil || len(full.Inputs) != len(tx.Inputs) || len(full.Outputs) != len(tx.Outputs) {
					return nil, bad
				}
				for j, v := range full.Inputs {
					if v.ID == "" || v.N == nil || !tx.Inputs[j].merge(v) {
						return nil, bad
					}
				}
				for j, v := range full.Outputs {
					if v.Amount == nil || v.Script == nil || !tx.Outputs[j].merge(v) {
						return nil, bad
					}
				}
				continue
			case "decoded_input":
				if json.Unmarshal([]byte(s), &in) != nil || in.N == nil || in.ID == "" {
					return nil, bad
				}
			case "decoded_output":
				if json.Unmarshal([]byte(s), &out) != nil || out.Amount == nil || out.Script == nil {
					return nil, bad
				}
			}
		}
		if row.Input != nil && !tx.Inputs[n].merge(in) || row.Output != nil && !tx.Outputs[n].merge(out) {
			return nil, bad
		}
	}
	for i, t := range txs {
		for _, v := range t.Inputs {
			if !recipeStoreHashValid(v.ID) || v.N == nil || (i == 0) != (v.ID == strings.Repeat("0", 64) && *v.N == ^uint32(0)) {
				return nil, bad
			}
		}
		for _, v := range t.Outputs {
			if needValues && (v.Amount == nil || *v.Amount > 2100000000000000) || needScripts && v.Script == nil {
				return nil, bad
			}
			if v.Script != nil {
				if _, err := hex.DecodeString(*v.Script); err != nil {
					return nil, bad
				}
			}
		}
	}
	return txs, nil
}

func (a *bTXIOInput) merge(b bTXIOInput) bool {
	if b.ID != "" {
		if a.ID != "" && a.ID != b.ID {
			return false
		}
		a.ID = b.ID
	}
	if b.N != nil {
		if a.N != nil && *a.N != *b.N {
			return false
		}
		a.N = b.N
	}
	return true
}
func (a *bTXIOOutput) merge(b bTXIOOutput) bool {
	if b.Amount != nil {
		if a.Amount != nil && *a.Amount != *b.Amount {
			return false
		}
		a.Amount = b.Amount
	}
	if b.Script != nil {
		if a.Script != nil && *a.Script != *b.Script {
			return false
		}
		a.Script = b.Script
	}
	return true
}

type bTXIOQuery struct {
	Funding                     *bTXIOFundingSource
	Outpoint                    string
	From, To, Height, Tx, Input int64
}

func (a *app) handleBTXIO(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		jsonError(w, 400, fmt.Errorf("invalid TXIO query"))
		return
	}
	var query bTXIOQuery
	for k, v := range q {
		switch k {
		case "recipe", "revision", "funding_recipe", "funding_revision", "outpoint", "from", "to", "height", "tx_index", "input_index":
		default:
			jsonError(w, 400, fmt.Errorf("unknown TXIO field %q", k))
			return
		}
		if len(v) != 1 {
			jsonError(w, 400, fmt.Errorf("supply one %s", k))
			return
		}
	}
	for k, p := range map[string]*int64{"from": &query.From, "to": &query.To, "height": &query.Height, "tx_index": &query.Tx, "input_index": &query.Input} {
		n, err := bBrowserNumber(q, k, -1)
		if err != nil {
			jsonError(w, 400, err)
			return
		}
		*p = n
	}
	query.Outpoint = q.Get("outpoint")
	if !readableBTrackID(q.Get("recipe")) || !recipeStoreHashValid(q.Get("revision")) ||
		(query.From >= 0 && query.To >= 0 && (query.From > query.To || query.To-query.From >= 2000000)) {
		jsonError(w, 400, fmt.Errorf("choose a saved recipe, revision and an ordered range of up to 2000000 blocks"))
		return
	}
	if q.Has("outpoint") {
		if _, _, err := recipeUTXOOutpoint(query.Outpoint); err != nil || query.Height >= 0 || query.Tx >= 0 || query.Input >= 0 {
			jsonError(w, 400, fmt.Errorf("choose one txid:vout or one spending input"))
			return
		}
	} else if query.Height < 0 || query.Tx <= 0 || query.Input < 0 || query.Height < query.From || query.To >= 0 && query.Height > query.To {
		jsonError(w, 400, fmt.Errorf("choose a non-coinbase input within the lookup range"))
		return
	}
	e, err := readBTrackFile(a.dataDir, q.Get("recipe"), q.Get("revision"))
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	fields, err := bTXIOSources(e)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	if q.Has("funding_recipe") || q.Has("funding_revision") {
		id, revision := q.Get("funding_recipe"), q.Get("funding_revision")
		if !readableBTrackID(id) || !recipeStoreHashValid(revision) {
			jsonError(w, 400, fmt.Errorf("choose a funding recipe and its exact revision"))
			return
		}
		source, err := readBTrackFile(a.dataDir, id, revision)
		if err != nil {
			jsonError(w, 404, err)
			return
		}
		query.Funding, err = bTXIOFundingFields(source)
		if err != nil {
			jsonError(w, 400, err)
			return
		}
	}
	result, err := a.lookupBTXIO(r.Context(), e, fields, query)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}

func (a *app) lookupBTXIO(ctx context.Context, e bTrackEntry, fields bTXIOFields, q bTXIOQuery) (bTXIOResult, error) {
	res := bTXIOResult{Recipe: e.ID, Revision: e.Revision, Outpoint: q.Outpoint, State: "unknown", Creations: []bTXIOFact{}, Spends: []bTXIOFact{}}
	var empty bTXIOResult
	// Resolve the requested input before scanning earlier blocks. Pin its
	// unit across both reads so a repair or reorg cannot mix two answers.
	var sourceUnit string
	if q.Outpoint == "" {
		_, err := a.scanBLookup(ctx, e, q.Height, q.Height, func(h int64, slot *bTrackPackSlot, store *bTrackStore) error {
			result, err := readBLookupResult(ctx, e, h, slot, store)
			if err != nil {
				return err
			}
			txs, err := bTXIORows(ctx, result, fields)
			if err != nil {
				return err
			}
			if q.Tx <= 0 || q.Tx >= int64(len(txs)) || q.Input < 0 || q.Input >= int64(len(txs[q.Tx].Inputs)) {
				return fmt.Errorf("spending input does not exist at height %d", h)
			}
			res.Outpoint = txs[q.Tx].Inputs[q.Input].point()
			sourceUnit = slot.Unit
			return nil
		})
		if err != nil {
			return empty, err
		}
		if sourceUnit == "" {
			// Include the selected gap in otherwise inferred bounds.
			if q.From < 0 {
				q.From = q.Height
			}
			if q.To < 0 {
				q.To = q.Height
			}
		}
	}
	txid, vout, err := recipeUTXOOutpoint(res.Outpoint)
	if err != nil && res.Outpoint != "" {
		return empty, err
	}
	var lastHeight int64 = -1
	var lastHash string
	var lastStore *bTrackStore
	var lastSlot *bTrackPackSlot
	foundInput := false
	visit := func(h int64, slot *bTrackPackSlot, store *bTrackStore, want int) error {
		if q.Outpoint == "" && h == q.Height {
			if slot.Unit != sourceUnit {
				return fmt.Errorf("selected spending input changed during lookup")
			}
			foundInput = true
		}
		if want == 0 {
			return nil
		}
		result, err := readBLookupResult(ctx, e, h, slot, store)
		if err != nil {
			return err
		}
		txs, err := bTXIORows(ctx, result, fields)
		if err != nil {
			return err
		}
		seen := 0
		for i, tx := range txs {
			id := result.Transactions[i].ID
			if id == txid {
				seen++
			}
			if id == txid && uint64(vout) < uint64(len(tx.Outputs)) {
				n := int(vout)
				res.Creations = append(res.Creations, bTXIOFact{Height: h, Hash: slot.BlockHash, Tx: i, ID: id, Output: &n, bTXIOOutput: tx.Outputs[n]})
			}
			if i == 0 {
				continue
			}
			for j, input := range tx.Inputs {
				if input.ID == txid {
					seen++
				}
				if input.ID == txid && *input.N == vout {
					n := j
					res.Spends = append(res.Spends, bTXIOFact{Height: h, Hash: slot.BlockHash, Tx: i, ID: id, Input: &n})
				}
			}
			if len(res.Creations)+len(res.Spends) > 1024 {
				return fmt.Errorf("too many TXIO matches, narrow the range")
			}
		}
		if seen != want {
			return fmt.Errorf("TXIO index disagrees with saved inputs at height %d", h)
		}
		return nil
	}
	coverage, err := a.scanBLookupPacks(ctx, e, q.From, q.To, func(p bTrackPackIndex, store *bTrackStore, first, last int64) error {
		var counts bLookupCounts
		if res.Outpoint != "" {
			var err error
			var built bool
			counts, built, err = lookupPackCounts(ctx, store, e, p, bLookupQuery{TXIO: true, Value: txid}, first, last)
			if built {
				res.Built++
			}
			if err != nil {
				return err
			}
		}
		for i, slot := range p.Slots {
			h := p.First + int64(i)
			if slot == nil || h < first || h > last {
				continue
			}
			if err := visit(h, slot, store, counts.Rows[i]); err != nil {
				return err
			}
			lastHeight, lastHash, lastStore, lastSlot = h, slot.BlockHash, store, slot
		}
		return ctx.Err()
	})
	if err != nil {
		return empty, err
	}
	if sourceUnit != "" && (!foundInput || len(res.Spends) == 0) {
		return empty, fmt.Errorf("selected spending input disappeared during lookup")
	}
	res.Covered, res.Missing, res.FirstMissing = coverage.Covered, coverage.Missing, coverage.FirstMissing
	res.From, res.To = coverage.From, coverage.To
	res.classify()
	var liveCreation *bTXIOFact
	// No observed spend is never sufficient to establish unspent status.
	// Only an explicit live UTXO collection can supply positive evidence.
	if res.State == "unknown" && res.Outpoint != "" && lastSlot != nil && lastHeight == res.To {
		for _, v := range e.snapshotChoices() {
			if v.Mode != "utxo" || v.Field != "" {
				continue
			}
			last, err := readBLookupResult(ctx, e, lastHeight, lastSlot, lastStore)
			if err != nil {
				return empty, err
			}
			checkpoint := last.Checkpoint
			prior, err := a.bTrackPrior(ctx, lastStore, e, lastHeight)
			if err != nil {
				return empty, err
			}
			if prior.Hash != checkpoint.ParentHash || prior.Unit != checkpoint.ParentUnit {
				return empty, fmt.Errorf("TXIO checkpoint is disconnected")
			}
			tree, err := lastStore.keyedTree(ctx, checkpoint.Root)
			if err != nil {
				return empty, err
			}
			key := "coin/" + res.Outpoint
			data, err := readTrackKeys(tree, []string{key})
			if err != nil {
				return empty, err
			}
			if data[key] != nil {
				var coin struct {
					Outpoint, State, Txid string
					Vout                  *uint32
					Height                *int64
					Hash                  string `json:"block_hash"`
					bTXIOOutput
					Tx *int `json:"tx_index"`
				}
				if json.Unmarshal(data[key], &coin) != nil || coin.Outpoint != res.Outpoint || coin.State != "unspent" || coin.Txid != txid ||
					coin.Vout == nil || *coin.Vout != vout || coin.Height == nil || *coin.Height <= 0 || *coin.Height > lastHeight || coin.Tx == nil || *coin.Tx < 0 {
					return empty, fmt.Errorf("invalid TXIO coin evidence")
				}
				if hash, err := a.bTrackHeader(*coin.Height); err != nil || hash != coin.Hash {
					return empty, fmt.Errorf("TXIO creation is no longer selected")
				}
				if len(res.Creations) > 0 && (res.Creations[0].Height != *coin.Height || res.Creations[0].Tx != *coin.Tx) {
					res.State = "ambiguous"
				} else {
					// Range coverage alone cannot prove an unspent coin. Verify
					// the whole checkpoint lineage, even before the query window.
					if err := a.verifyBTrackHistory(ctx, lastStore, e, lastHeight, lastHash, lastSlot.Unit); err != nil {
						return empty, err
					}
					if q.Funding != nil {
						// The live coin can prove the creation even when the user's
						// spend window starts after it. Cross-check both sources.
						v := int(vout)
						liveCreation = &bTXIOFact{Height: *coin.Height, Hash: coin.Hash, Tx: *coin.Tx, ID: txid, Output: &v, bTXIOOutput: coin.bTXIOOutput}
						if len(res.Creations) == 1 && !liveCreation.bTXIOOutput.merge(res.Creations[0].bTXIOOutput) {
							return empty, fmt.Errorf("live coin differs from saved creation")
						}
					}
					res.State = "unspent"
				}
			}
			if hash, err := a.bTrackHeader(lastHeight); err != nil || hash != lastHash {
				return empty, fmt.Errorf("TXIO checkpoint changed during lookup")
			}
			break
		}
	}
	if q.Funding != nil {
		evidence := res
		if liveCreation != nil {
			evidence.Creations = []bTXIOFact{*liveCreation}
		}
		res.Funding, err = a.findBTXIOFunding(ctx, *q.Funding, evidence, q.To)
		if err != nil {
			return empty, err
		}
		if lastHeight >= 0 {
			if hash, err := a.bTrackHeader(lastHeight); err != nil || hash != lastHash {
				return empty, fmt.Errorf("selected chain changed during funding lookup")
			}
		}
	}
	return res, ctx.Err()
}

func (res *bTXIOResult) classify() {
	res.State = "unknown"
	if len(res.Creations) > 1 || len(res.Spends) > 1 {
		res.State = "ambiguous"
		return
	}
	if len(res.Creations) == 1 {
		c := res.Creations[0]
		if c.Height == 0 || c.Script != nil && (len(*c.Script) > 20000 || strings.HasPrefix(strings.ToLower(*c.Script), "6a")) {
			res.State = "unspendable"
		}
		if len(res.Spends) == 1 {
			s := res.Spends[0]
			if res.State == "unspendable" || s.Height < c.Height || s.Height == c.Height && s.Tx <= c.Tx {
				res.State = "ambiguous"
				return
			}
		}
	}
	if len(res.Spends) == 1 {
		res.State = "spent"
	}
}

// One shared lookup posting per transaction ID and per non-coinbase funding ID.
// Only candidate heights require unpacking again to check the exact vout.
func visitBTXIOKeys(ctx context.Context, e bTrackEntry, r bTrackResult, visit func(bLookupMatch) error) error {
	fields, err := bTXIOSources(e)
	if err != nil {
		return err
	}
	txs, err := bTXIORows(ctx, r, fields)
	if err != nil {
		return err
	}
	for i, tx := range txs {
		if err = visit(bLookupMatch{Height: r.Height, Value: r.Transactions[i].ID}); err != nil {
			return err
		}
		if i != 0 {
			for _, in := range tx.Inputs {
				if err = visit(bLookupMatch{Height: r.Height, Value: in.ID}); err != nil {
					return err
				}
			}
		}
	}
	return ctx.Err()
}
