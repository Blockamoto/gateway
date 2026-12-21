package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func import079Sorted[V any](m map[string]V) []string {
	list := make([]string, 0, len(m))
	for k := range m {
		list = append(list, k)
	}
	sort.Strings(list)
	return list
}
func import079Optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func (j *import079Job) convertIndexes() error {
	for _, f := range j.report.Families {
		if f.State == "unmapped" {
			j.note(f.ID + " remains at source. No supported 0.7.9 record type was identified.")
		}
	}
	j.revealLocators = make(map[int64]string)
	for _, id := range []string{"tx-locator", "txo-spender", inscriptionLocatorIndex, "inscriptions", "inscription-numbering", "bitmap", "bitmap-compatibility", "bitmap-districts", "bitmap-parcels", "bitmap-chain"} {
		if e := j.walkBatches(id, func(b indexBatch) error { return j.projectBatch(b, "range") }); e != nil {
			return e
		}
	}
	if e := j.browse(); e != nil {
		return fmt.Errorf("individual saved heights: %w", e)
	}
	if e := j.convertState(); e != nil {
		return e
	}
	if e := j.satlineTraces(); e != nil {
		return fmt.Errorf("stored Satline traces: %w", e)
	}
	if e := j.convertBitmap(); e != nil {
		return e
	}
	return nil
}
func (j *import079Job) sourceBlock(height int64) (*blockView, error) {
	if height < 0 || height >= int64(len(j.flags)) {
		return nil, fmt.Errorf("invalid source height")
	}
	if j.flags[height]&import079Raw == 0 {
		return nil, nil
	}
	// Several observations may point at a single reveal. Reuse the checked
	// transaction list while processing that height, never across jobs.
	if j.lastBlock != nil && j.lastBlock.Height == height {
		return j.lastBlock, nil
	}
	j.lastBlock = nil
	t, _ := j.target(height)
	r, e := rawSegmentReceiptAt(j.ctx, j.root, t)
	if e != nil || r == nil {
		return nil, fmt.Errorf("cannot find retained block %d", height)
	}
	_, v, e := readRawSegment(j.root, t, r)
	if e != nil {
		return nil, e
	}
	j.lastBlock = &v
	return j.lastBlock, nil
}
func (j *import079Job) projectBatch(b indexBatch, scope string) error {
	c := b.Checkpoint
	h := c.Height
	v, e := j.sourceBlock(h)
	if e != nil {
		return e
	}
	var count int
	var mode string
	switch id := c.Definition; id {
	case "tx-locator", inscriptionLocatorIndex:
		rows := transactionBatchEntries(b)
		count = len(rows)
		mode = "legacy"
		if b.TransactionLocator != nil {
			p := b.TransactionLocator
			mode = p.Selection + " · " + p.Completeness
			if v != nil && p.Block.TransactionCount != nil && uint64(*p.Block.TransactionCount) != v.TransactionCount {
				return fmt.Errorf("transaction count differs from block")
			}
		}
		if id == "tx-locator" && v != nil {
			if uint64(len(rows)) != v.TransactionCount {
				return fmt.Errorf("incomplete full transaction locator")
			}
			j.flags[h] |= import079TX
		}
		// A complete native TX source already contains these keys. Preserve
		// dedicated reveal scope and any facts that lack a retained source.
		var w *import079Writer
		if id == inscriptionLocatorIndex {
			if v == nil && scope == "range" && b.TransactionLocator != nil {
				j.revealLocators[h] = c.Commitment
			}
			w = j.writer("reveal_transactions", "Reveal transactions", "Reveals only. No general TX coverage.", "height block_hash tx_index txid coordinate selection source_commitment", "txid coordinate")
		} else if v == nil {
			w = j.writer("transaction_locations", "Transaction locations", "Saved positions without retained bodies.", "height block_hash tx_index txid coordinate selection source_commitment", "txid coordinate")
		}
		if w != nil {
			w.span(h, h)
		}
		for _, r := range rows {
			if v != nil && (uint64(r.TxIndex) >= v.TransactionCount || v.Transactions[r.TxIndex].TxID != r.TxID) {
				return fmt.Errorf("transaction identity differs from retained body at %d", r.TxIndex)
			}
			if w != nil {
				var src any
				if b.TransactionLocator != nil {
					src = import079Optional(b.TransactionLocator.SourceCommitment)
				}
				if e = w.row(h, c.BlockHash, r.TxIndex, r.TxID, fmt.Sprintf("%d.%d", r.TxIndex, h), mode, src); e != nil {
					return e
				}
			}
		}
	case "txo-spender":
		count = len(b.Spenders.Rows)
		mode = fmt.Sprintf("TXIO v%d", b.Spenders.Version)
		if e = j.spends(b, v); e != nil {
			return e
		}
	case "inscriptions":
		count = len(inscriptionBatchCoordinates(b))
		mode = inscriptionBatchMode(b)
		if e = j.inscriptions(b, v); e != nil {
			return e
		}
	case "inscription-numbering":
		if b.Numbering == nil {
			return fmt.Errorf("missing numbering checkpoint")
		}
		if e = j.numbering(c, b.Numbering); e != nil {
			return e
		}
	default:
		if !strings.HasPrefix(id, "bitmap") {
			return fmt.Errorf("unrecognized historical source")
		}
		count = len(b.Bitmap)
		mode = "historical"
		w := j.writer("bitmap_archive", "Earlier Bitmap observations", "Historical rules only. Never validated by a later generation.", "height block_hash source inscription_id district content content_hash source_accepted reason earlier_winner compatibility record", "inscription_id district")
		w.span(h, h)
		for _, r := range b.Bitmap {
			if r.Height != h {
				return fmt.Errorf("historical Bitmap row has wrong block height")
			}
			if e = w.row(h, c.BlockHash, id, r.Inscription, r.District, r.Content, r.ContentHash, r.Accepted, r.Reason, r.EarlierWinner, r.Compatibility, r); e != nil {
				return e
			}
		}
	}
	receipts := j.writer("source_receipts", "Source receipts", "A zero row count marks an evaluated empty block. An absent receipt means unknown coverage.", "height block_hash family scope mode records commitment rules evidence", "height")
	receipts.span(h, h)
	proof := "receipt only"
	if v != nil {
		proof = "receipt with verified block"
	}
	return receipts.row(h, c.BlockHash, c.Definition, scope, mode, count, c.Commitment, c.RuleHash, proof)
}
func (j *import079Job) spends(b indexBatch, v *blockView) error {
	p := b.Spenders
	c := b.Checkpoint
	h := c.Height
	origins := p.Origins
	parents := map[string]string{}
	store := &indexStore{dir: filepath.Join(j.source, "indexes", "txo-spender"), profileRoot: j.source, locatorContext: j.ctx}
	if p.Version == 3 {
		tr, e := store.readTXIOTranslation(j.ctx, p.LocatorRef)
		if e != nil {
			return e
		}
		if tr.Height != h || tr.BlockHash != c.BlockHash || len(tr.Transactions) != int(p.TransactionCount) || len(p.OutputCounts) != len(tr.Transactions) {
			return fmt.Errorf("incorrect TXIO translation anchor")
		}
		origins = tr.Transactions
		for _, r := range tr.Parents {
			pos, err := parseTXIOPosition("output", r.Output)
			if err != nil {
				return err
			}
			if err = j.anchor(pos.Height, r.BlockHash); err != nil {
				return err
			}
			parents[r.Output] = r.TxID
		}
	}
	if v != nil && len(origins) > 0 && len(origins) != len(v.Transactions) {
		return fmt.Errorf("TXIO transaction count mismatch")
	}
	for key, hash := range p.CreationAnchors {
		height, e := strconv.ParseInt(key, 10, 64)
		if e != nil || height > h || j.anchor(height, hash) != nil {
			return fmt.Errorf("TXIO creation proof mismatch")
		}
	}
	for i, o := range origins {
		if o.TxIndex != i || !validHash(o.TxID) || p.Version == 3 && p.OutputCounts[i] != o.Outputs {
			return fmt.Errorf("TXIO origin mismatch")
		}
		if v != nil {
			tx := v.Transactions[i]
			if o.TxID != tx.TxID || int(o.Outputs) != len(tx.Outputs) || o.Coinbase != tx.Coinbase {
				return fmt.Errorf("TXIO origin differs from transaction %d", i)
			}
		} else {
			w := j.writer("output_origins", "Output origins", "Saved cardinalities. An origin does not prove that an output remains unspent.", "height block_hash tx_index txid output_count coinbase", "txid")
			w.span(h, h)
			if e := w.row(h, c.BlockHash, i, o.TxID, o.Outputs, o.Coinbase); e != nil {
				return e
			}
		}
	}
	w := j.writer("spending_links", "TXIO links", "Spend evidence in recorded ranges. An absent link cannot prove an unspent output.", "height block_hash tx_index input_index coordinate txid previous_output prev_txid prev_vout creation_hash pending_translation", "coordinate previous_output")
	w.span(h, h)
	pending := make(map[uint32]string, len(p.PendingTranslations))
	for _, r := range p.PendingTranslations {
		pending[r.Row] = r.PrevTxID
	}
	for i, r := range p.Rows {
		if p.Version != 3 {
			r = txioSpendRow(p, i)
		} else {
			if r.TxIndex < 0 || r.TxIndex >= len(origins) {
				return fmt.Errorf("spending transaction outside origin table")
			}
			r.TxID = origins[r.TxIndex].TxID
			r.PrevTxID = pending[uint32(i)]
			if tx := parents[r.Output]; tx != "" {
				r.PrevTxID = tx
			}
		}
		var anchor any
		if r.Output != "" {
			pos, e := parseTXIOPosition("output", r.Output)
			if e != nil || pos.Height > h || pos.IOIndex != int(r.Vout) {
				return fmt.Errorf("incorrect TXIO creation position")
			}
			anchor = import079Optional(p.CreationAnchors[strconv.FormatInt(pos.Height, 10)])
			if pos.Height == h && pos.TxIndex >= 0 && pos.TxIndex < len(origins) {
				r.PrevTxID = origins[pos.TxIndex].TxID
			}
		}
		if v != nil {
			if r.TxIndex < 1 || r.TxIndex >= len(v.Transactions) || r.Vin < 0 || r.Vin >= len(v.Transactions[r.TxIndex].Inputs) {
				return fmt.Errorf("spending coordinate outside transaction")
			}
			tx := v.Transactions[r.TxIndex]
			in := tx.Inputs[r.Vin]
			if tx.TxID != r.TxID || in.PrevVout != r.Vout || r.PrevTxID != "" && in.PrevTxID != r.PrevTxID {
				return fmt.Errorf("spend differs from retained body")
			}
			r.PrevTxID = in.PrevTxID
		}
		if e := w.row(h, c.BlockHash, r.TxIndex, r.Vin, inputCoordinate(r.Vin, r.TxIndex, h), r.TxID, import079Optional(r.Output), import079Optional(r.PrevTxID), r.Vout, anchor, pending[uint32(i)] != ""); e != nil {
			return e
		}
	}
	if v != nil {
		j.flags[h] |= import079Spend
	}
	if e := j.outputLayer(c.Height, c.BlockHash, p.OutputFacts, p.Values, p.Scripts, v, "TXIO"); e != nil {
		return e
	}
	more, ok, e := store.txioEnrichmentContext(j.ctx, h, c.BlockHash)
	if e != nil {
		return e
	}
	if ok {
		return j.outputLayer(h, c.BlockHash, more.OutputFacts, more.Values, more.Scripts, v, "enrichment")
	}
	return nil
}
func (j *import079Job) outputLayer(h int64, hash string, refs map[string]outputFactRef, values, scripts bool, v *blockView, source string) error {
	if !values && !scripts && len(refs) == 0 {
		return nil
	}
	if e := j.anchor(h, hash); e != nil {
		return e
	}
	pages := map[string]outputFactPage{}
	expected := 0
	if v != nil {
		for _, tx := range v.Transactions {
			expected += len(tx.Outputs)
		}
	}
	full := v != nil && len(refs) == expected
	for _, pos := range import079Sorted(refs) {
		ref := refs[pos]
		page, ok := pages[ref.Page]
		if !ok {
			var e error
			page, e = readOutputFactPageContext(j.ctx, j.source, ref.Page)
			if e != nil {
				return e
			}
			if len(pages) > 32 {
				pages = map[string]outputFactPage{}
			}
			pages[ref.Page] = page
		}
		if page.Height != h || page.BlockHash != hash || int(ref.Row) >= len(page.Rows) || values && !page.Values || scripts && !page.Scripts {
			return fmt.Errorf("output fact evidence mismatch")
		}
		line := page.Rows[ref.Row]
		if line.TxIndex < 0 || outputCoordinate(int(line.Vout), line.TxIndex, h) != pos {
			return fmt.Errorf("misplaced output fact")
		}
		var val, script any
		if values {
			if line.Value == nil {
				return fmt.Errorf("missing output value")
			}
			val = *line.Value
		}
		if scripts {
			if line.Script == nil {
				return fmt.Errorf("missing output script")
			}
			script = *line.Script
		}
		if v != nil {
			if line.TxIndex >= len(v.Transactions) || int(line.Vout) >= len(v.Transactions[line.TxIndex].Outputs) {
				return fmt.Errorf("output outside block")
			}
			out := v.Transactions[line.TxIndex].Outputs[line.Vout]
			if values && out.ValueSats != *line.Value || scripts && out.ScriptPubKey != *line.Script {
				return fmt.Errorf("output differs from retained bytes at %s", pos)
			}
		}
		if !full {
			w := j.writer("output_facts", "Output facts", "Only the saved values and scripts at the original positions are available.", "height block_hash tx_index output_index coordinate value_sats script_pubkey source", "coordinate")
			w.span(h, h)
			if e := w.row(h, hash, line.TxIndex, line.Vout, pos, val, script, source); e != nil {
				return e
			}
		}
	}
	if full {
		if values {
			j.flags[h] |= import079Value
		}
		if scripts {
			j.flags[h] |= import079Script
		}
	}
	return nil
}
func (j *import079Job) inscriptions(b indexBatch, v *blockView) error {
	c := b.Checkpoint
	h := c.Height
	mode := inscriptionBatchMode(b)
	t := j.writer("reveal_records", "Inscription records", "Original observations. Where a verified block exists, payloads stay in its witness. Only available witness data can be recalculated with the editable Inscriptions table.", "height block_hash tx_index input_index item_index occurrence coordinate inscription_id txid inscription_ordinal script_offset script_sha256 has_body body_bytes body_sha256 content_type body_hex envelope flags numbering sat_number profile block_order wtxid verification_state source_mode payload_source ordered_pushes_hex has_content_type numbering_known numbering_profile numbering_state source_verification", "inscription_id coordinate")
	t.span(h, h)
	names := map[int]string{}
	if b.InscriptionBlock != nil {
		if v != nil && uint64(b.InscriptionBlock.TransactionCount) != v.TransactionCount {
			return fmt.Errorf("incorrect reveal transaction count")
		}
		for _, entry := range b.InscriptionBlock.ConventionalIDs {
			names[int(entry.TxIndex)] = entry.TxID
		}
	}
	if receipt, ok := j.revealLocators[h]; ok && mode == "lean" && v == nil {
		s := &indexStore{dir: filepath.Join(j.source, "indexes", inscriptionLocatorIndex), profileRoot: j.source, definition: import079Sources[inscriptionLocatorIndex]}
		related, e := j.batch(s, receipt)
		if e != nil {
			return e
		}
		if loc := related.TransactionLocator; loc != nil && loc.SourceCommitment == c.Commitment {
			if err := validateSparseInscriptionSource(loc, b); err != nil {
				return err
			}
			for _, entry := range loc.Block.Transactions {
				if previous := names[int(entry.TxIndex)]; previous != "" && previous != entry.TxID {
					return fmt.Errorf("conflicting reveal transaction identities")
				}
				names[int(entry.TxIndex)] = entry.TxID
			}
		}
	}
	if v != nil {
		j.flags[h] |= import079Witness
	}
	for i, s := range inscriptionBatchCoordinates(b) {
		pos, ok := parseBODCoordinate(s)
		if !ok || pos.Kind != coordInscription || pos.Height != h || pos.TxIndex < 1 || pos.InscriptionIndex < 0 {
			return fmt.Errorf("invalid reveal coordinate")
		}
		txid := names[pos.TxIndex]
		if v != nil {
			if pos.TxIndex >= len(v.Transactions) || txid != "" && v.Transactions[pos.TxIndex].TxID != txid {
				return fmt.Errorf("reveal identity differs from verified transaction")
			}
			txid = v.Transactions[pos.TxIndex].TxID
		}
		if mode == "lean" {
			var id any
			if txid != "" {
				id = fmt.Sprintf("%si%d", txid, pos.InscriptionIndex)
			}
			var payload any
			if v != nil {
				payload = "retained witness"
			} else {
				j.note("Some lean observations contain coordinates only. Missing witness details and bodies are unavailable.")
			}
			if e := t.row(h, c.BlockHash, pos.TxIndex, nil, nil, nil, s, id, import079Optional(txid), pos.InscriptionIndex, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, mode, payload, nil, nil, nil, nil, nil, nil); e != nil {
				return e
			}
			continue
		}
		if i >= len(b.Inscriptions) {
			return fmt.Errorf("missing full occurrence")
		}
		r := b.Inscriptions[i]
		if r.BlockHeight != h || r.BlockHash != c.BlockHash || r.TxIndex != pos.TxIndex || int(r.Index) != pos.InscriptionIndex || !validHash(r.TxID) || r.ID != fmt.Sprintf("%si%d", r.TxID, r.Index) || txid != "" && txid != r.TxID || import079Sum(r.Body) != r.ContentSHA256 || r.InputIndex < 0 || r.WitnessScriptIndex < 0 || r.EnvelopeIndex < 0 {
			return fmt.Errorf("invalid saved inscription at %s", s)
		}
		if v != nil {
			tx := v.Transactions[r.TxIndex]
			if r.InputIndex >= len(tx.Inputs) || r.WitnessScriptIndex >= len(tx.Inputs[r.InputIndex].Witness) {
				return fmt.Errorf("saved witness position missing at %s", s)
			}
			script, e := hex.DecodeString(tx.Inputs[r.InputIndex].Witness[r.WitnessScriptIndex])
			if e != nil || fmt.Sprintf("%x", sha256.Sum256(script)) != r.ScriptSHA256 || r.ScriptOffset < 0 || r.ScriptOffset >= len(script) {
				return fmt.Errorf("witness anchor mismatch at %s", s)
			}
		}
		var size, hash, body, ctype any
		if r.Envelope.HasBody {
			size = len(r.Body)
			hash = r.ContentSHA256
			if v == nil {
				body = hex.EncodeToString(r.Body)
			}
		} else if len(r.Body) > 0 {
			return fmt.Errorf("inconsistent absent inscription body")
		}
		if r.HasContentType {
			ctype = r.Envelope.ContentType
		}
		source := "retained witness"
		var ordered any
		if v == nil {
			source = "old Full record"
			ordered = r.PayloadHex
		}
		if e := t.row(h, c.BlockHash, r.TxIndex, r.InputIndex, r.WitnessScriptIndex, r.EnvelopeIndex, s, r.ID, r.TxID, r.Index, r.ScriptOffset, r.ScriptSHA256, r.Envelope.HasBody, size, hash, ctype, body, r.Envelope, r.ParserFlags, r.CanonicalNumber, r.SatNumber, r.ParserProfile, r.BlockOrder, r.WTxID, r.VerificationState, mode, source, ordered, r.HasContentType, r.CanonicalNumberKnown, import079Optional(r.NumberingProfile), import079Optional(r.NumberingState), r.Verification); e != nil {
			return e
		}
	}
	if len(b.Diagnostics) > 0 {
		w := j.writer("reveal_diagnostics", "Reveal diagnostics", "Original extraction observations only.", "height block_hash tx_index input_index script_offset code", "")
		w.span(h, h)
		for _, d := range b.Diagnostics {
			if e := w.row(h, c.BlockHash, d.TxIndex, d.InputIndex, d.ScriptOffset, d.Code); e != nil {
				return e
			}
		}
	}
	if b.Numbering != nil {
		return j.numbering(c, b.Numbering)
	}
	return nil
}
func (j *import079Job) numbering(c indexCheckpoint, n *inscriptionNumberingSnapshot) error {
	// Walk the newest complete root of each historical generation once.
	// Earlier heights still retain their own counts and root references.
	if n.State == "complete" && n.RecordsRoot != "" && !j.numbered[c.Definition] {
		if e := j.numberedState(c, n); e != nil {
			return e
		}
		if j.numbered == nil {
			j.numbered = map[string]bool{}
		}
		j.numbered[c.Definition] = true
	}
	w := j.writer("numbering_checkpoints", "Numbering checkpoints", "Original profile and numbering checkpoint. Unknown numbering remains unavailable.", "height block_hash profile state reason state_root records_root blessed cursed sequence source", "height")
	w.span(c.Height, c.Height)
	return w.row(c.Height, c.BlockHash, n.Profile, n.State, n.Reason, n.StateRoot, n.RecordsRoot, n.Blessed, n.Cursed, n.Sequence, c.Definition)
}

func (j *import079Job) browse() error {
	for _, id := range []string{"tx-locator", "inscriptions", "txo-spender", "inscription-tx-locator", "txio-values", "txio-scripts"} {
		dir := filepath.Join(j.source, "indexes", "browse", id)
		var head indexBrowseHead
		e := import079JSON(filepath.Join(dir, "head.json"), 64<<20, &head)
		if os.IsNotExist(e) {
			if id != "tx-locator" {
				continue
			}
			e = nil
			head = indexBrowseHead{Schema: 1, Blocks: map[string]string{}}
		}
		if e != nil || head.Schema != 1 || head.Blocks == nil {
			return fmt.Errorf("invalid %s singleton directory", id)
		}
		if id == "tx-locator" {
			// A newer point or window supersedes the singleton head, as in
			// the original reader. Discard the reverse caches and derive
			// current secondary keys from the authenticated commit itself.
			err := walkBrowseTXPoints(j.ctx, j.source, func(p indexBrowseTXPoint) error {
				if e := j.anchor(p.Height, p.BlockHash); e != nil {
					return e
				}
				head.Blocks[strconv.FormatInt(p.Height, 10)] = p.Commitment
				return nil
			})
			if err != nil {
				return err
			}
		}
		for _, key := range import079Sorted(head.Blocks) {
			h, err := strconv.ParseInt(key, 10, 64)
			if err != nil || h < 0 || key != strconv.FormatInt(h, 10) {
				return fmt.Errorf("invalid singleton height")
			}
			digest := head.Blocks[key]
			if id == "txio-values" || id == "txio-scripts" {
				r, e := readSparseOutputLayer(j.source, id, digest)
				if e != nil {
					return e
				}
				if r.Height != h {
					return fmt.Errorf("incorrect sparse output height")
				}
				v, e := j.sourceBlock(h)
				if e != nil {
					return e
				}
				if e = j.outputLayer(h, r.BlockHash, r.OutputFacts, id == "txio-values", id == "txio-scripts", v, id); e != nil {
					return e
				}
				continue
			}
			s := &indexStore{dir: dir, definition: import079Sources[id], profileRoot: j.source}
			b, e := j.batch(s, digest)
			if e != nil {
				return e
			}
			if b.Checkpoint.Height != h || b.Checkpoint.From != h || b.Checkpoint.PreviousCommitment != "" {
				return fmt.Errorf("invalid singleton identity")
			}
			if e = j.projectBatch(b, "singleton"); e != nil {
				return e
			}
		}
	}
	return nil
}
