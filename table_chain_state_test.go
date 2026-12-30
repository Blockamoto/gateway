package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The small historical fixture has a spend, two outputs in one transaction,
// and a genesis reward which must never appear in the live set. Reconstruct
// the entire answer from the other tracks after taking the bodies offline.
// Use the checked transaction search keys to recover the ID at each position.
// Neither the historical value nor the script column includes those IDs.
func TestChainStateMatchesSavedTransactions(t *testing.T) {
	ctx := t.Context()
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	r := projectionRunner(t, a, 170, coinTrack, locatorTransactions, locatorOutputs, locatorSpenders, "outputs.value_sats", "outputs.script_pubkey")
	r.view.Tracks[0].Scripts = true
	for i := 0; i < 16; i++ {
		more, err := r.turn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
	}
	r.closeCoins()
	if r.view.State != "complete" {
		t.Fatal(r.view)
	}
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	p := r.pin
	view, err := a.openBlockHashesLocked()
	if err != nil {
		t.Fatal(err)
	}
	defer view.close()
	read := func(id string) locatorHead {
		head, e := readLocatorHead(p, id)
		if e != nil {
			t.Fatal(e)
		}
		spans := head.coverage()
		if len(spans) != 1 || spans[0] != (bitcoinSpan{0, 170}) || head.checkSearchTip(view) != nil {
			t.Fatal(id, spans)
		}
		return head
	}
	txs, outputs, spends := read(locatorTransactions), read(locatorOutputs), read(locatorSpenders)
	type pos struct {
		height int64
		tx     uint32
	}
	ids := map[pos]string{}
	for _, run := range txs.Runs {
		part, e := run.open(p, locatorTransactions)
		if e != nil {
			t.Fatal(e)
		}
		cursor := locatorCursor{part: part}
		for {
			if e := cursor.advance(); e != nil {
				part.close()
				t.Fatal(e)
			}
			k := cursor.next
			if k == nil {
				break
			}
			ident := pos{int64(binary.BigEndian.Uint32(k[32:])), uint32(binary.BigEndian.Uint16(k[36:]))}
			ids[ident] = hex.EncodeToString(k[:32])
		}
		part.close()
	}
	if len(ids) != 172 {
		t.Fatal("transaction positions", len(ids))
	}
	list, e := p.listHeads()
	if e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
	head, e := p.readHead(list[0])
	if e != nil || head.Plan.From != 0 || head.Through != 170 || !head.Plan.Fields.has("outputs.value_sats") || !head.Plan.Fields.has("outputs.script_pubkey") || head.Plan.Fields.has("transactions.txid") || head.Plan.Fields.has("block") {
		t.Fatal(head.Plan, e)
	}
	expected := make(map[string]currentCoin)
	var spent, excluded int
	for i := 0; i < head.segments(); i++ {
		set, _, e := head.openChunk(ctx, p, i)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = set.verifyLocked(ctx, a); e != nil {
			t.Fatal(e)
		}
		for j, out := range set.outputs {
			tx := set.transactions[out.Tx]
			at := set.meta.From + int64(tx.Block)
			id := ids[pos{at, tx.Index}]
			target, err := view.at(at)
			if err != nil || id == "" {
				t.Fatal(at, id, err)
			}
			b, err := outputs.position(ctx, p, target)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, n, e := b.at(int(tx.Index), int(out.Index)); e != nil || uint32(n) != tx.OutputCount {
				t.Fatal(n, e)
			}
			script := set.scriptBytes(out.Script)
			if !bitcoinOutputEligible(at, script) {
				excluded++
				continue
			}
			found, e := spends.search(ctx, p, view, id, &out.Index)
			if e != nil {
				t.Fatal(e)
			}
			if len(found) > 0 {
				if len(found) != 1 || found[0].Height != 170 || found[0].Tx != 1 || found[0].Input == nil || *found[0].Input != 0 || at != 9 {
					t.Fatal(found)
				}
				spent++
				continue
			}
			expected[fmt.Sprintf("%s:%d", id, out.Index)] = currentCoin{at, int(tx.Index), set.amounts[j], script}
		}
	}
	if spent != 1 || excluded != 1 || len(expected) != 171 {
		t.Fatal(spent, excluded, len(expected))
	}
	q := chainStateQuery{}
	for i := 0; i < 8; i++ {
		r := chainStateReply(t, h, q)
		if r.State != "ready" || r.Page == nil || r.Height != 170 || r.Rows != 171 {
			t.Fatal(r)
		}
		for _, m := range r.Page.Entries {
			key := fmt.Sprintf("%s:%d", m.TxID, m.Vout)
			want, ok := expected[key]
			if !ok || m.Height != want.Height || m.Tx != want.Tx || m.Amount == nil || *m.Amount != want.Amount || m.Script == nil || *m.Script != hex.EncodeToString(want.Script) {
				t.Fatalf("unexpected coin %s", key)
			}
			delete(expected, key)
		}
		if r.Page.Next == "" {
			break
		}
		q.After, q.Revision = r.Page.Next, r.Revision
	}
	if len(expected) > 0 {
		t.Fatalf("%d unspent outputs missing", len(expected))
	}
}

func chainStateReply(t *testing.T, h http.Handler, q chainStateQuery) coinReport {
	t.Helper()
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	w := indexInterfaceCall(h, "POST", chainStateRoute, string(raw))
	var r coinReport
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.ID != coinTrack {
		t.Fatalf("bad response %d %s", w.Code, w.Body.String())
	}
	return r
}

func TestChainStatePages(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	legacyCoinFixture(t, a)
	h := fieldTest(t, a)
	p := windowPin(t, a)
	if r := chainStateReply(t, h, chainStateQuery{}); r.State != "empty" || r.Page != nil {
		t.Fatal(r)
	}
	if _, err := os.Stat(statePath(p)); !os.IsNotExist(err) {
		t.Fatal("opened an empty set for writing", err)
	}
	if w := indexInterfaceCall(h, "GET", chainStateRoute, ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
	for _, q := range []string{`null`, `{"txid":"bad"}`, `{"vout":2}`, `{"revision":"bad"}`, `{"after":"bad"}`, `{"extra":0}`, `{"txid":"","txid":""}`, `{"after":"` + strings.Repeat("0", 72) + `"}`} {
		if w := indexInterfaceCall(h, "POST", chainStateRoute, q); w.Code != 400 {
			t.Fatal(q, w.Code)
		}
	}
	stateFillSources(t, a, blocks, -1)
	c := fieldSelect(t, a, coinTrack, 0, 170, false)
	c.Amounts, c.Scripts = true, true
	fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{c}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	fieldRestart(t, a)
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	before, err := inspectState(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	var total uint64
	q := chainStateQuery{}
	var last string
	for n := 0; n < 10; n++ {
		r := chainStateReply(t, h, q)
		if r.State != "ready" || r.Page == nil || !r.Current || r.Rows != 171 || r.Height != 170 || r.Hash != c.ToHash || len(r.Page.Entries) != min(171-len(seen), chainStatePageSize) {
			t.Fatal(n, r)
		}
		if n == 0 {
			q.Revision = r.Revision
		}
		for _, m := range r.Page.Entries {
			key, err := coinKey(m.TxID, m.Vout)
			if err != nil || seen[key] || key <= last || m.Amount == nil || m.Script == nil || m.Status != "unspent" || m.Hash == "" || m.Coinbase != (m.Tx == 0) {
				t.Fatal(m, err)
			}
			seen[key] = true
			last = key
			total += *m.Amount
		}
		if r.Page.Next == "" {
			break
		}
		q.After = r.Page.Next
	}
	if len(seen) != 171 || total != 850000000000 {
		t.Fatal(len(seen), total)
	}
	payment := stateViewTest(t, blocks, 170).Transactions[1].TxID
	spent := stateViewTest(t, blocks, 9).Transactions[0].TxID
	for _, x := range []struct {
		id    string
		count int
	}{{payment, 2}, {spent, 0}, {strings.Repeat("0", 64), 0}} {
		r := chainStateReply(t, h, chainStateQuery{TxID: x.id})
		if r.State != "ready" || r.Page == nil || r.Page.Next != "" || len(r.Page.Entries) != x.count {
			t.Fatal(r)
		}
	}
	idx := uint32(1)
	one := chainStateReply(t, h, chainStateQuery{TxID: payment, Vout: &idx})
	if one.Page == nil || len(one.Page.Entries) != 1 || one.Page.Entries[0].Vout != 1 || *one.Page.Entries[0].Amount != 4000000000 || one.Page.Entries[0].Tx != 1 {
		t.Fatal(one)
	}
	q.Revision = strings.Repeat("0", 64)
	if r := chainStateReply(t, h, q); r.State != "changed" || r.Page != nil {
		t.Fatal(r)
	}
	if w := indexInterfaceCall(h, "POST", chainStateRoute, fmt.Sprintf(`{"txid":"%s","revision":"%s","after":"%s"}`, payment, q.Revision, strings.Repeat("f", 72))); w.Code != 400 {
		t.Fatal(w.Code)
	}
	after, err := inspectState(t.Context(), p)
	if err != nil || before.revision() != after.revision() {
		t.Fatal("browsing changed the store", err)
	}
	var headers []byte
	for _, b := range blocks {
		headers = append(headers, b[:80]...)
	}
	fieldHeaders(t, a, headers, 169)
	if r := chainStateReply(t, h, chainStateQuery{}); r.State != "recovery" || r.Page != nil || r.Current {
		t.Fatal("reported invalidated coins", r)
	}
}

func TestChainStateFieldSelection(t *testing.T) {
	for _, flags := range []int{0, 1, 2, 3} {
		a, _, blocks := readyFixture(t, 2)
		legacyCoinFixture(t, a)
		h := fieldTest(t, a)
		stateFillSources(t, a, blocks, -1)
		c := fieldSelect(t, a, coinTrack, 0, 1, false)
		c.Amounts, c.Scripts, c.NoUndo = flags&1 != 0, flags&2 != 0, true
		fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{c}}, 200)
		fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
		v := chainStateReply(t, h, chainStateQuery{})
		if v.State != "ready" || v.Current || v.Height != 1 || v.Page == nil || len(v.Page.Entries) != 1 || v.UndoLimit != 0 {
			t.Fatal(v)
		}
		m := v.Page.Entries[0]
		if (m.Amount != nil) != c.Amounts || (m.Script != nil) != c.Scripts || !m.Coinbase || m.MatureAt != 101 || m.Height != 1 {
			t.Fatal(m)
		}
	}
}
