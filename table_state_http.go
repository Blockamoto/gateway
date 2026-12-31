package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"time"

	"./internal/leveldb"
)

const coinRoute = "/api/v1/table/utxo"

type coinRequest struct {
	TxID   string  `json:"txid"`
	Vout   *uint32 `json:"vout"`
	Height *int64  `json:"height,omitempty"`
	Tx     *uint16 `json:"tx_index,omitempty"`
	Hash   string  `json:"block_hash,omitempty"`
}
type coinLookup struct {
	Status   string  `json:"status"`
	Message  string  `json:"message"`
	TxID     string  `json:"txid"`
	Vout     uint32  `json:"vout"`
	Height   int64   `json:"height"`
	Tx       int     `json:"tx_index"`
	Hash     string  `json:"block_hash,omitempty"`
	Coinbase bool    `json:"coinbase"`
	MatureAt int64   `json:"mature_at,omitempty"`
	Amount   *uint64 `json:"value_sats,omitempty"`
	Script   *string `json:"script_pubkey,omitempty"`
}
type coinReport struct {
	Derived      bool          `json:"derived,omitempty"`
	SourceHeight *int64        `json:"sources_through,omitempty"`
	ID           string        `json:"id"`
	State        string        `json:"state"`
	Message      string        `json:"message"`
	Coverage     []bitcoinSpan `json:"coverage"`
	Height       int64         `json:"height"`
	Hash         string        `json:"block_hash,omitempty"`
	Tip          int64         `json:"tip"`
	TipHash      string        `json:"tip_hash,omitempty"`
	Current      bool          `json:"current"`
	Revision     string        `json:"revision,omitempty"`
	Rows         uint64        `json:"rows"`
	Bytes        int64         `json:"bytes"`
	Amounts      bool          `json:"amounts"`
	Scripts      bool          `json:"scripts"`
	Total        *uint64       `json:"total_sats,omitempty"`
	Earliest     int64         `json:"earliest"`
	Depth        int64         `json:"undo"`
	UndoLimit    int           `json:"undo_limit"`
	UndoReview   string        `json:"undo_review,omitempty"`
	UndoMax      int           `json:"undo_max,omitempty"`
	// Only a recovery preview. Membership and coverage stay unknown until
	// the worker has checked the branch again and committed the rewind.
	RecoverTo *int64          `json:"recover_to,omitempty"`
	Match     *coinLookup     `json:"match,omitempty"`
	Page      *chainStatePage `json:"page,omitempty"`
}

func (a *app) coinReport(ctx context.Context, q *coinRequest) coinReport {
	return a.reportCoinRevision(ctx, q, "")
}
func (a *app) reportCoinRevision(ctx context.Context, q *coinRequest, revision string) coinReport {
	return a.readCoinReport(ctx, q, revision, nil)
}

// Point lookups and the Chain State sheet share a single checked snapshot.
// The page cursor identifies the saved state, not an editable recipe revision.
func (a *app) readCoinReport(ctx context.Context, q *coinRequest, revision string, page *chainStateQuery) coinReport {
	r := coinReport{ID: coinTrack, State: "empty", Height: -1, Tip: -1, Earliest: -1, Coverage: []bitcoinSpan{}, Message: "No UTXO Set saved. Arm it and choose Play to start from genesis."}
	if q != nil {
		r.Match = &coinLookup{Status: "unknown", TxID: q.TxID, Vout: *q.Vout, Message: "No checked UTXO Set is available."}
	}
	fail := func(e error) coinReport {
		r.State = "unavailable"
		r.UndoReview = ""
		r.Message = e.Error()
		r.Coverage = []bitcoinSpan{}
		r.RecoverTo = nil
		r.Total = nil
		r.Rows = 0
		r.Current = false
		r.Page = nil
		if r.Match != nil {
			r.Match.Status = "unknown"
			r.Match.Message = r.Message
		}
		return r
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return fail(e)
	}
	if revision != "" {
		r.Message = "No state saved for this recipe. Choose a local range from block 0."
		if err := p.bindProgram(coinTrack, revision); err != nil {
			return fail(err)
		}
	}
	if revision == "" && !p.legacyTransactions {
		if e = p.pinTransactions(); e != nil {
			return fail(e)
		}
		if !p.book.hasRole(coinTrack) {
			r.Message = "Create a Chain State definition in Index recipes to derive the unspent set."
			return r
		}
		end := p.book.commonThrough()
		r.Derived = true
		r.SourceHeight = &end
		r.Message = "Chain State is built automatically from Spends, Value and Locking Script. Index all three from genesis in Transactions."
		if end >= 0 {
			r.Message = fmt.Sprintf("Transactions covers through block %d. Run the three fields together to build Chain State.", end)
		}
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return fail(e)
	}
	defer v.close()
	r.Tip = v.headerCount - 1
	if r.SourceHeight != nil && *r.SourceHeight > r.Tip {
		*r.SourceHeight = r.Tip
	}
	if r.Tip >= 0 {
		x, e := v.at(r.Tip)
		if e != nil || !x.LocalHeader {
			return fail(fmt.Errorf("waiting for checked block headers"))
		}
		r.TipHash = x.HashDisplay
	}
	e = p.readCoinData(ctx, q == nil && page == nil, func(d *tableStateDB, h stateHead) error {
		if r.Derived && (h.Revision == "" || h.Policy.positionsOnly()) || p.customState().stateful() {
			r.UndoLimit = p.recoveryPolicy(h).Depth
			r.UndoMax = maxStateUndo
			if q == nil && page == nil && p.writable() == nil {
				r.UndoReview = p.undoReview(h)
			}
		}
		if revision != "" {
			r.Revision = h.Revision
		}
		if d == nil && len(h.Frames) == 0 && (revision == "" || h.Revision == "") {
			return nil
		}
		// The Timeline reports disk usage. Browsing a page only needs the
		// saved checkpoint and its keys, even on a multi-file store.
		if page == nil && !p.legacyTransactions {
			r.Bytes = h.logicalBytes
		} else if page == nil {
			n, e := managedBytes(ctx, statePath(p))
			if errors.Is(e, os.ErrNotExist) {
				// A compaction can retire a file between enumeration and stat.
				n, e = managedBytes(ctx, statePath(p))
			}
			if e != nil {
				return e
			}
			r.Bytes = n
		}
		if len(h.Frames) == 0 {
			return nil
		}
		tip := h.tip()
		r.Derived = h.Policy.positionsOnly()
		if !r.Derived {
			r.SourceHeight = nil
		}
		r.Height, r.Hash, r.Revision = tip.Height, tip.Hash, h.Revision
		r.Earliest = h.Frames[0].Height
		r.Depth = r.Height - r.Earliest
		r.UndoLimit = h.Policy.Depth
		r.Amounts, r.Scripts = h.Policy.Amounts, h.Policy.Scripts
		common, e := h.common(v)
		if e != nil {
			return e
		}
		if common < tip.Height {
			r.State = "recovery"
			r.UndoReview = ""
			r.RecoverTo = &common
			r.Message = fmt.Sprintf("Branch changed. Resume Transactions to restore the end of block %d. Membership is unknown until recovery.", common)
			if !r.Derived {
				r.Message = fmt.Sprintf("Branch changed. Resume the saved recipe to recover through block %d.", common)
			}
			if r.Match != nil {
				r.Match.Message = r.Message
			}
			return nil
		}
		if e = p.checkSecondary(ctx, h, v); e != nil {
			return e
		}
		r.Current = tip.Height == r.Tip && tip.Hash == r.TipHash
		r.Rows = tip.Rows
		if r.Amounts {
			r.Total = &tip.Total
		}
		r.State = "ready"
		r.Message = fmt.Sprintf("Checked through block %d. Later membership is unknown.", r.Height)
		if r.Current {
			r.Message = "At the selected header tip. This projection does not check spending scripts."
		}
		if r.Derived {
			r.Message = fmt.Sprintf("Derived from Transactions through block %d. Values and locking scripts are read from their original rows.", r.Height)
			if !r.Current {
				r.Message += " Later membership is unknown."
			}
		}
		r.Coverage = []bitcoinSpan{{0, tip.Height}}
		if page != nil {
			if d == nil {
				return errStateChanged
			}
			if page.Revision != "" && page.Revision != h.Revision {
				r.State = "changed"
				r.Message = "Chain State has advanced or changed. Refresh to browse from the first page."
				return nil
			}
			result, err := page.read(ctx, d, h, v, p)
			if err != nil {
				return err
			}
			r.Page = result
			return nil
		}
		if q == nil {
			return nil
		}
		if d == nil {
			return errStateChanged
		}
		m := r.Match
		if q.Height != nil {
			if *q.Height > tip.Height {
				m.Message = "This output is later than the checked set."
				return nil
			}
			if q.Hash != "" {
				at, e := v.at(*q.Height)
				if e != nil || !at.LocalHeader || at.HashDisplay != q.Hash {
					m.Message = "The output belongs to a different or unavailable block."
					return nil
				}
			}
		}
		k, e := coinKey(q.TxID, *q.Vout)
		if e != nil {
			return e
		}
		val, e := d.db.Get([]byte(k), nil)
		if errors.Is(e, leveldb.ErrNotFound) {
			m.Status = "absent"
			m.Message = "Absent from this set. Absence alone does not prove a spend."
			return nil
		}
		if e != nil {
			return e
		}
		coin, e := decodeCurrentCoin(h.Policy, val, tip.Height)
		if e != nil {
			return e
		}
		if q.Height != nil && (*q.Height != coin.Height || int(*q.Tx) != coin.Tx) {
			m.Message = "The saved entry is a different occurrence of this transaction ID."
			return nil
		}
		if h.Policy.positionsOnly() {
			rows := chainStateRows{pin: p, undo: undoColumnView{db: d.db, through: tip.Height}}
			if e := rows.hydrate(ctx, v, m, &coin); e != nil {
				return e
			}
		}
		if e := m.setCoin(coin, h.Policy, v); e != nil {
			return e
		}
		m.Message = fmt.Sprintf("Unspent at block %d.", tip.Height)
		return nil
	})
	if e != nil {
		return fail(e)
	}
	return r
}

func (m *coinLookup) setCoin(coin currentCoin, policy statePolicy, v blockHashLookup) error {
	created, err := v.at(coin.Height)
	if err != nil || !created.LocalHeader {
		return errStateData
	}
	m.Height, m.Hash, m.Tx = coin.Height, created.HashDisplay, coin.Tx
	m.Status = "unspent"
	m.Coinbase = coin.Tx == 0
	if m.Coinbase {
		m.MatureAt = coin.Height + 100
	}
	if policy.Amounts {
		m.Amount = &coin.Amount
	}
	if policy.Scripts {
		script := hex.EncodeToString(coin.Script)
		m.Script = &script
	}
	return nil
}

func (a *app) handleCurrentOutputs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("no URL parameters expected"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		writeJSON(w, a.coinReport(ctx, nil))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		jsonError(w, 415, fmt.Errorf("JSON required"))
		return
	}
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, 4096) {
		return
	}
	var q coinRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&q) != nil || !recipeStoreHashValid(q.TxID) || q.Vout == nil ||
		(q.Height == nil) != (q.Tx == nil) || q.Height != nil && (*q.Height < 0 || *q.Height > 1<<31-1) || q.Hash != "" && (q.Height == nil || !recipeStoreHashValid(q.Hash)) {
		jsonError(w, 400, fmt.Errorf("enter a transaction ID and a zero-based output number"))
		return
	}
	writeJSON(w, a.coinReport(ctx, &q))
}
