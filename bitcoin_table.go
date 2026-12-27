package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Keep a small, most-recently-used set of decoded blocks for parallel nested
// tables. This is independent of publication to the Raw Blocks track.
const tableBlockCacheSize = 4

type tableBlockCache struct {
	mu     sync.Mutex
	bodies [tableBlockCacheSize]workbenchSourceBlock
	saved  nativeTableCatalogCache
}

func (c *tableBlockCache) lookup(target blockTarget) workbenchSourceBlock {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.bodies {
		b := &c.bodies[i].view
		if b.Hash == target.HashDisplay && b.Height == target.Height {
			return c.bodies[i]
		}
	}
	return workbenchSourceBlock{}
}

func (c *tableBlockCache) remember(body workbenchSourceBlock) {
	c.mu.Lock()
	defer c.mu.Unlock()
	last := len(c.bodies) - 1
	for i := range c.bodies {
		if c.bodies[i].view.Hash == body.view.Hash {
			last = i
			break
		}
	}
	copy(c.bodies[1:last+1], c.bodies[:last])
	c.bodies[0] = body
}

func (c *tableBlockCache) temporaryBase(target blockTarget) (blockView, bool) {
	body := c.lookup(target)
	v := body.view
	if target.Height < 0 || body.storage != "" || v.verifiedRawProof == nil {
		return blockView{}, false
	}
	raw, _, err := exactVerifiedBlockPayload(v)
	if err != nil {
		return blockView{}, false
	}
	base, err := parseBlockAtTarget(target, raw, v.SourcePeer, false)
	if err != nil {
		return blockView{}, false
	}
	base.SourceNetwork = v.SourceNetwork
	if base.SourceNetwork == "" && v.Verification.P2PChecksum {
		// The Workbench records the Bitcoin peer directly on a temporary fetch.
		base.SourceNetwork = "bitcoin"
	}
	base.Verification.P2PChecksum = v.Verification.P2PChecksum
	return base, true
}

var errTableMissing = errors.New("block body has not been opened")

func (a *app) tableOpenBlock(ctx context.Context, target blockTarget, fetch bool) (workbenchSourceBlock, error) {
	return a.tableOpenWithRetained(ctx, target, fetch, a.bRetainedBlock)
}

func (a *app) tableOpenWithRetained(ctx context.Context, target blockTarget, fetch bool, retained func(context.Context, blockTarget) (blockView, string, error)) (workbenchSourceBlock, error) {
	cache := &a.tableBlockCache
	body := cache.lookup(target)
	if body.view.Hash == "" || body.view.Verification.HeaderChainMatch != (len(target.ExpectedHeader) == 80) ||
		body.view.Verification.ConsensusValidated != target.ConsensusAuthority {
		var err error
		if body.view.Hash != "" {
			// Header sync or Core availability can change while a block is expanded.
			// Reverify the same bytes against the new authority without a download.
			v := &body.view
			checksum := v.Verification.P2PChecksum
			body.view, err = parseBlockAtTarget(target, v.verifiedRaw, v.SourcePeer, v.FromCache)
			body.view.Verification.P2PChecksum = checksum
			body.view.Verification.ConsensusValidated = target.ConsensusAuthority
		} else if fetch {
			body, err = a.openSavedBitcoinTableBlock(ctx, target, new(nativeTableHint))
			if errors.Is(err, errTableMissing) {
				body, err = a.acquireWorkbenchSourceBlock(ctx, target)
			}
		} else {
			body = workbenchSourceBlock{}
			body.view, body.storage, err = retained(ctx, target)
			if body.storage == "" && err == nil {
				hit, localErr := a.localStorageBlockProvidersContext(ctx, target, false)
				if localErr != nil {
					return body, errTableMissing
				}
				body.view, err = parseBlockAtTarget(target, hit.Raw, hit.Source, hit.FromCache)
				body.storage = hit.Network
			}
			// A disk read verifies the payload without a peer transport checksum.
			body.view.Verification.P2PChecksum = false
			body.view.Verification.ConsensusValidated = target.ConsensusAuthority
		}
		if err != nil {
			return workbenchSourceBlock{}, err
		}
		if body.view.Hash != target.HashDisplay || !integrityVerified(body.view) || body.view.verifiedRawProof == nil {
			return workbenchSourceBlock{}, fmt.Errorf("verified block bytes unavailable")
		}
	}
	if err := a.checkWorkbenchSelectedTarget(ctx, target); err != nil {
		return workbenchSourceBlock{}, err
	}
	// Keep Table-backed views bound to their source. Do not let the temporary
	// cache survive withdrawal or damage of the inspected Table range.
	if body.storage == gatewaySourceKey || strings.HasPrefix(body.storage, "table-") {
		return body, nil
	}
	if fetch && body.storage != "gateway-raw-segment-v3" {
		guarded := context.WithValue(ctx, indexRunPublicationKey{}, func() error { return a.checkWorkbenchSelectedTarget(ctx, target) })
		retained, err := a.rawProducerReceiptContext(guarded, body.view)
		if err == nil && !retained {
			retained, err = a.retainVisitedBlock(guarded, body.view)
		}
		if err != nil {
			return workbenchSourceBlock{}, err
		}
		if retained {
			body.storage = "gateway-raw-segment-v3"
		}
	}
	cache.remember(body)
	return body, nil
}

type tableBlockQuery struct {
	tableSelection
	height                                 int64
	hash, view                             string
	tx, input, output, item, offset, limit int
}

func parseTableBlockQuery(r *http.Request) (tableBlockQuery, error) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return tableBlockQuery{}, err
	}
	q := tableBlockQuery{view: values.Get("view"), hash: values.Get("block_hash"), tx: -1, input: -1, output: -1, item: -1, limit: 32}
	if !values.Has("height") || q.hash != "" && !validHash(q.hash) {
		return q, fmt.Errorf("provide a block height and optionally an exact block hash")
	}
	selectRows := false
	for name, v := range values {
		if len(v) != 1 {
			return q, fmt.Errorf("one %s required", name)
		}
		if isTableFilter(name) {
			selectRows = true
			continue
		}
		switch name {
		case "from", "to", "sort", "order":
			selectRows = true
			continue
		case "formula_data":
			if err := q.setFormulaData(v[0]); err != nil {
				return q, err
			}
			continue
		case "view", "block_hash":
			continue
		}
		n, err := bBrowserNumber(values, name, 0)
		if err != nil {
			return q, err
		}
		switch name {
		case "height":
			q.height = n
		case "tx_index":
			q.tx = int(n)
		case "input_index":
			q.input = int(n)
		case "output_index":
			q.output = int(n)
		case "item_index":
			q.item = int(n)
		case "offset":
			q.offset = int(n)
		case "limit":
			q.limit = int(n)
		default:
			return q, fmt.Errorf("unknown table parameter %s", name)
		}
	}
	if selectRows {
		if err := q.parseSelection(values); err != nil {
			return q, err
		}
	}
	if q.limit < 1 || q.limit > 200 {
		return q, fmt.Errorf("page limit must be between 1 and 200")
	}
	switch q.view {
	case "", "overview", "transactions":
		if q.tx == -1 && q.input == -1 && q.output == -1 && q.item == -1 {
			return q, nil
		}
	case "inputs", "outputs":
		if q.tx >= 0 && q.input == -1 && q.output == -1 && q.item == -1 {
			return q, nil
		}
	case "witnesses":
		if q.tx >= 0 && q.input >= 0 && q.output == -1 && q.item == -1 {
			return q, nil
		}
	case "script":
		if q.tx >= 0 && ((q.input >= 0 && q.output == -1) || (q.input == -1 && q.output >= 0 && q.item == -1)) {
			return q, nil
		}
	}
	return q, fmt.Errorf("invalid view or coordinates for the block table")
}

func (a *app) handleTableBlock(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	fetch := r.URL.Path == "/api/v1/table/block/fetch"
	var q tableBlockQuery
	var err error
	if fetch {
		if !indexMethod(w, r, http.MethodPost) {
			return
		}
		var body struct {
			Height      *int64 `json:"height"`
			Hash        string `json:"block_hash"`
			FormulaData bool   `json:"formula_data"`
		}
		if !indexRequestBody(w, r, &body) {
			return
		}
		if body.Height == nil || *body.Height < 0 || *body.Height > 2147483647 || body.Hash != "" && !validHash(body.Hash) {
			jsonError(w, 400, fmt.Errorf("a valid height and optional hash are required"))
			return
		}
		q = tableBlockQuery{height: *body.Height, hash: body.Hash, view: "overview", limit: 32}
		q.formulaData = body.FormulaData
	} else {
		if !indexMethod(w, r, http.MethodGet) {
			return
		}
		q, err = parseTableBlockQuery(r)
		if err != nil {
			jsonError(w, 400, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	target, err := a.bSelectedTarget(ctx, q.height)
	if err != nil {
		jsonError(w, 404, err)
		return
	}
	if q.hash != "" && target.HashDisplay != q.hash {
		jsonError(w, 409, fmt.Errorf("block at this height changed; reopen the block"))
		return
	}
	reply := map[string]any{"height": q.height, "block_hash": target.HashDisplay, "authority": target.ChainAuthority, "state": "missing_body", "rows": []map[string]any{}, "total": 0}
	var selected nativeTableHint
	body, err := a.tableOpenBlock(ctx, target, fetch)
	if !fetch && errors.Is(err, errTableMissing) {
		body, err = a.openSavedBitcoinTableBlock(ctx, target, &selected)
	}
	if errors.Is(err, errTableMissing) {
		writeJSON(w, reply)
		return
	}
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	b := &body.view
	reply["state"], reply["storage"] = "ready", body.storage
	if body.storage == "" {
		reply["storage"] = "temporary"
	}
	reply["verification"], reply["transaction_count"], reply["length"] = b.Verification, b.TransactionCount, b.SerializedBytes
	header := map[string]any{"block_hash": b.Hash, "offset": 0, "length": 80, "version": b.Version, "previous_hash": b.PreviousBlockHash, "merkle_root": b.MerkleRoot, "timestamp": b.Time, "bits": binary.LittleEndian.Uint32(b.verifiedRaw[72:76]), "nonce": b.Nonce}
	if q.formulaData {
		header["header_hex"] = hex.EncodeToString(b.verifiedRaw[:80])
		reply["body_end"] = len(b.verifiedRaw)
	}
	reply["header"] = header
	reply["count_offset"], reply["count_length"] = 80, b.Transactions[0].wireOffset-80
	if err = q.populate(ctx, b, reply); err != nil {
		jsonError(w, 400, err)
		return
	}
	if err = a.checkWorkbenchSelectedTarget(ctx, target); err != nil {
		jsonError(w, 409, err)
		return
	}
	if err = selected.confirm(a); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, reply)
}

func (q tableBlockQuery) populate(ctx context.Context, b *blockView, reply map[string]any) error {
	if q.view == "overview" || q.view == "" {
		return nil
	}
	if q.view == "transactions" {
		return q.page(ctx, reply, len(b.Transactions), &tableSheet{block: b})
	}
	if q.tx < 0 || q.tx >= len(b.Transactions) {
		return fmt.Errorf("transaction is outside this block")
	}
	t := &b.Transactions[q.tx]
	reply["tx_index"], reply["txid"], reply["has_witness"] = q.tx, t.TxID, t.Segwit
	if q.input >= len(t.Inputs) || q.output >= len(t.Outputs) {
		return fmt.Errorf("input or output is outside this transaction")
	}
	switch q.view {
	case "inputs":
		return q.page(ctx, reply, len(t.Inputs), &tableSheet{tx: t, block: b})
	case "outputs":
		if q.formulaData {
			// The transaction count prefixes, marker, flag and witness data
			// are outside the vector of serialized input records.
			bytes := 0
			for i := range t.Inputs {
				if i%4096 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				bytes += tableInputBytes(&t.Inputs[i])
			}
			reply["inputs_bytes"] = bytes
		}
		return q.page(ctx, reply, len(t.Outputs), &tableSheet{tx: t})
	case "witnesses", "script":
		return q.bytesView(ctx, b, t, reply)
	}
	return nil
}

func (q tableBlockQuery) bytesView(ctx context.Context, b *blockView, t *transactionView, reply map[string]any) error {
	var start, size int
	if q.input >= 0 && (q.view == "witnesses" || q.item >= 0) {
		in := &t.Inputs[q.input]
		reply["item_count"] = len(in.Witness)
		if !t.Segwit {
			if q.view == "witnesses" {
				return q.page(ctx, reply, 0, &tableSheet{})
			}
			if q.item >= 0 {
				return fmt.Errorf("transaction has no witness")
			}
			return nil
		}
		if q.item >= len(in.Witness) {
			return fmt.Errorf("witness item outside input")
		}
		p := byteParser{b: b.verifiedRaw, off: in.witnessOffset}
		count, prefix, err := p.varIntRaw()
		if err != nil || count != uint64(len(in.Witness)) {
			return fmt.Errorf("inconsistent witness stack")
		}
		reply["count_offset"], reply["count_length"] = in.witnessOffset, len(prefix)
		sheet := tableSheet{in: in, inputIndex: q.input}
		end := q.item + 1
		var prior tableSheet
		if q.view == "witnesses" {
			sheet.candidate = tableWitnessScriptCandidate(in.Witness)
			sheet.witnessBase, end, _ = q.scanWindow(len(in.Witness))
			sheet.witness = make([]tableWitnessPosition, 0, end-sheet.witnessBase)
			// Project skipped items in source order while decoding the stack.
			// Keep only one scratch witness position before this window.
			if q.formulaData && sheet.witnessBase > 0 && end > sheet.witnessBase {
				sheet.witnessPrior = newTablePrior(q.view)
				prior = tableSheet{in: in, inputIndex: q.input, witness: make([]tableWitnessPosition, 1)}
			}
		}
		for i := 0; i < end; i++ {
			if i%4096 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			off := p.off
			n, _, err := p.varIntRaw()
			if err != nil || n > uint64(p.remaining()) || int(n) != len(in.Witness[i])/2 {
				return fmt.Errorf("inconsistent witness item")
			}
			start, size = p.off, int(n)
			p.off += size
			if q.view == "witnesses" && i >= sheet.witnessBase {
				sheet.witness = append(sheet.witness, tableWitnessPosition{off, start})
			} else if sheet.witnessPrior != nil {
				prior.witnessBase = i
				prior.witness[0] = tableWitnessPosition{off, start}
				sheet.witnessPrior.add(&prior, i)
			}
		}
		if q.view == "witnesses" {
			return q.page(ctx, reply, len(in.Witness), &sheet)
		}
	} else if q.output >= 0 {
		out := &t.Outputs[q.output]
		start, size = out.scriptOffset, len(out.ScriptPubKey)/2
	} else {
		in := &t.Inputs[q.input]
		start, size = in.scriptOffset, len(in.ScriptSig)/2
	}
	reply["script_offset"], reply["script_length"] = start, size
	script := b.verifiedRaw[start : start+size]
	sheet := tableSheet{script: script, scriptStart: start}
	for pos := 0; pos < len(script); {
		if len(sheet.tokenStarts)%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		sheet.tokenStarts = append(sheet.tokenStarts, uint32(pos))
		t := recipeStreamScriptHeader(script, pos)
		if !t.valid {
			break
		}
		pos = t.end
	}
	if q.sort == "token_index" && !q.desc {
		q.sort = ""
	}
	return q.page(ctx, reply, len(sheet.tokenStarts), &sheet)
}

// Same shape-only annotation used by the Workbench. Confirming the spend
// type would additionally require the output being spent.
func tableWitnessScriptCandidate(stack []string) int {
	n := len(stack)
	if n >= 2 && strings.HasPrefix(stack[n-1], "50") {
		n--
	}
	if n < 2 {
		return -1
	}
	control := stack[n-1]
	size := len(control) / 2
	if size < 33 || size > 33+32*128 || (size-33)%32 != 0 || (control[:2] != "c0" && control[:2] != "c1") {
		return -1
	}
	return n - 2
}
