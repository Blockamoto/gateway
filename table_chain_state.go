package main

// Chain State is the built-in secondary sheet for the checked unspent
// projection. Browse the maintained keys in place, without saving a second
// result or holding a database snapshot open between browser requests.
import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"time"

	"./internal/leveldb/opt"
	"./internal/leveldb/util"
)

const chainStateRoute = coinRoute + "/page"
const chainStatePageSize = 25

type chainStateQuery struct {
	TxID     string  `json:"txid,omitempty"`
	Vout     *uint32 `json:"vout,omitempty"`
	Revision string  `json:"revision,omitempty"`
	After    string  `json:"after,omitempty"`
}

type chainStatePage struct {
	Entries []coinLookup `json:"entries"`
	Next    string       `json:"next,omitempty"`
}

func (q chainStateQuery) bounds() (*util.Range, []byte, error) {
	var span *util.Range
	if q.TxID != "" {
		if !recipeStoreHashValid(q.TxID) {
			return nil, nil, errStateData
		}
		n := uint32(0)
		if q.Vout != nil {
			n = *q.Vout
		}
		key, err := coinKey(q.TxID, n)
		if err != nil {
			return nil, nil, err
		}
		if q.Vout == nil {
			key = key[:32]
		}
		span = util.BytesPrefix([]byte(key))
	} else if q.Vout != nil {
		return nil, nil, errStateData
	}
	if q.Revision != "" && !recipeStoreHashValid(q.Revision) {
		return nil, nil, errStateData
	}
	if q.After == "" {
		return span, nil, nil
	}
	key, err := hex.DecodeString(q.After)
	if err != nil || len(key) != 36 || q.Revision == "" || q.Vout != nil || span != nil && !bytes.HasPrefix(key, span.Start) {
		return nil, nil, errStateData
	}
	return span, key, nil
}

func (q chainStateQuery) read(ctx context.Context, d *tableStateDB, h stateHead, v blockHashLookup, p tableStorePin) (*chainStatePage, error) {
	span, after, err := q.bounds()
	if err != nil {
		return nil, err
	}
	it := d.db.NewIterator(span, &opt.ReadOptions{Strict: opt.StrictAll, DontFillCache: true})
	defer it.Release()
	if after != nil {
		if !it.Seek(after) || !bytes.Equal(it.Key(), after) {
			if err := it.Error(); err != nil {
				return nil, err
			}
			return nil, errStateChanged
		}
	}
	page := &chainStatePage{Entries: make([]coinLookup, 0, chainStatePageSize)}
	var last string
	rows := chainStateRows{pin: p, undo: undoColumnView{db: d.db, through: h.tip().Height}}
	for it.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := it.Key()
		// The keyspace is shared with the manifest, frames and undo.
		// Outpoints can begin with any byte, including 'f' and 'u'.
		if len(key) != 36 {
			if bytes.Equal(key, stateHeadKey) || len(key) == 5 && (key[0] == 'f' || key[0] == 'u') {
				continue
			}
			return nil, errStateData
		}
		if len(page.Entries) == chainStatePageSize {
			page.Next = last
			break
		}
		c, err := decodeCurrentCoin(h.Policy, it.Value(), h.tip().Height)
		if err != nil {
			return nil, err
		}
		m := coinLookup{TxID: reverseHex(key[:32]), Vout: binary.BigEndian.Uint32(key[32:])}
		if h.Policy.positionsOnly() {
			if e := rows.hydrate(ctx, v, &m, &c); e != nil {
				return nil, e
			}
		}
		if err := m.setCoin(c, h.Policy, v); err != nil {
			return nil, err
		}
		page.Entries = append(page.Entries, m)
		if len(page.Entries) == chainStatePageSize {
			last = hex.EncodeToString(key)
		}
	}
	if err := it.Error(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if span == nil && after == nil && (uint64(len(page.Entries)) != min(h.tip().Rows, uint64(chainStatePageSize)) || (page.Next != "") != (h.tip().Rows > chainStatePageSize)) {
		return nil, errStateData
	}
	return page, nil
}

func (a *app) handleChainState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("no URL parameters expected"))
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
	var q *chainStateQuery
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&q) != nil || q == nil {
		jsonError(w, 400, fmt.Errorf("invalid Chain State request"))
		return
	}
	if _, _, err := q.bounds(); err != nil {
		jsonError(w, 400, fmt.Errorf("invalid transaction, output number or page cursor"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, a.readCoinReport(ctx, nil, "", q))
}
