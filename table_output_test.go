package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const (
	savedValueID  = "outputs.value_sats"
	savedScriptID = "outputs.script_pubkey"
)

func buildOutputTracks(t *testing.T, a *app, to int64, ids ...string) tableStorePin {
	t.Helper()
	f := projectionRunner(t, a, to, ids...)
	for range 48 {
		more, e := f.turn(t.Context())
		if e != nil {
			t.Fatal(e, f.view)
		}
		if !more {
			break
		}
	}
	f.closeCoins()
	if f.view.State != "complete" {
		t.Fatal(f.view)
	}
	return f.pin
}

func TestOutputColumnMasks(t *testing.T) {
	for mask := byte(0); mask <= outputRoles; mask++ {
		t.Run(fmt.Sprintf("%03b", mask), func(t *testing.T) {
			ctx := t.Context()
			a, _, b := readyFixture(t, 20)
			fieldTest(t, a)
			stateFillSources(t, a, b, -1)
			ids := []string{locatorOutputs, locatorTransactions}
			if mask&outputSpend != 0 {
				ids = append([]string{locatorSpenders}, ids...)
			}
			if mask&outputValue != 0 {
				ids = append(ids, savedValueID)
			}
			if mask&outputScript != 0 {
				ids = append(ids, savedScriptID)
			}
			p := buildOutputTracks(t, a, 20, ids...)
			if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); e != nil {
				t.Fatal(e)
			}
			r, e := a.savedOutput(ctx, 9, 0, 0)
			if e != nil || r.Mask != mask || r.Row != 0 || r.Offset == nil || r.PositionSource != "locators" ||
				(r.Value != nil) != (mask&outputValue != 0) || (r.Script != nil) != (mask&outputScript != 0) || (r.Through != nil) != (mask&outputSpend != 0) {
				t.Fatalf("wrong roles %03b %+v %v", mask, r, e)
			}
			if r.Value != nil && *r.Value != 5000000000 || r.Script != nil && len(*r.Script) != 134 {
				t.Fatalf("wrong raw fields %+v", r)
			}
			if mask&outputSpend != 0 {
				h, e := readLocatorHead(p, locatorSpenders)
				if e != nil {
					t.Fatal(e)
				}
				target, e := a.blockHashTarget(9)
				if e != nil {
					t.Fatal(e)
				}
				group, e := h.position(ctx, p, target)
				if e != nil {
					t.Fatal(e)
				}
				if group.outputs.mask != mask|outputReference || len(group.outputs.keys) != 4 || len(r.TxID) != 64 {
					t.Fatal(group.outputs, r)
				}
			}
			if _, e = a.savedOutput(ctx, 9, 0, 1); !errors.Is(e, errLocatorOrdinal) {
				t.Fatal("child alias", e)
			}
			if _, e = a.savedOutput(ctx, 9, 1, 0); !errors.Is(e, errLocatorOrdinal) {
				t.Fatal("parent alias", e)
			}
		})
	}
}

func TestOutputJoinedHistory(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprint(shared), func(t *testing.T) {
			ctx := t.Context()
			a, _, b := readyFixture(t, 170)
			h := fieldTest(t, a)
			stateFillSources(t, a, b, -1)
			ids := []string{locatorSpenders, savedValueID, savedScriptID}
			if shared {
				ids = append(ids, locatorTransactions, locatorOutputs)
			}
			p := buildOutputTracks(t, a, 170, ids...)
			if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); e != nil {
				t.Fatal(e)
			}
			target, e := a.blockHashTarget(170)
			if e != nil {
				t.Fatal(e)
			}
			s, e := readLocatorHead(p, locatorSpenders)
			if e != nil {
				t.Fatal(e)
			}
			g, e := s.position(ctx, p, target)
			if e != nil {
				t.Fatal(e)
			}
			if s.Version != outputDirectoryFormat {
				t.Fatal("missing output layout version", s.Version)
			}
			if g.outputs.compact() != shared || g.outputs.count != 3 || g.outputs.mask&outputRoles != outputRoles {
				t.Fatal(g.outputs)
			}
			for _, c := range []struct {
				height        int64
				tx, vout, row int
				value         uint64
				state         string
			}{
				{0, 0, 0, 0, 5000000000, "excluded"}, {9, 0, 0, 0, 5000000000, "spent"},
				{170, 1, 0, 1, 1000000000, "unspent"}, {170, 1, 1, 2, 4000000000, "unspent"},
			} {
				r, e := a.savedOutput(ctx, c.height, c.tx, c.vout)
				if e != nil || r.Row != c.row || r.State != c.state || r.Mask != outputRoles || r.Through == nil || *r.Through != 170 || r.Value == nil || *r.Value != c.value || r.Script == nil || len(*r.Script) != 134 || len(r.TxID) != 64 {
					t.Fatalf("row %+v %+v %v", c, r, e)
				}
				if c.state == "spent" && (r.Spend == nil || r.Spend.Height != 170 || r.Spend.Tx != 1 || r.Spend.Input == nil || *r.Spend.Input != 0) {
					t.Fatal("spend", r)
				}
			}
			w := indexInterfaceCall(h, "POST", outputRowRoute, "{\"height\":170,\"tx_index\":1,\"vout\":1}")
			var r outputRow
			if json.Unmarshal(w.Body.Bytes(), &r) != nil || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || r.Row != 2 || r.Value == nil || *r.Value != 4000000000 {
				t.Fatalf("lookup %d %s", w.Code, w.Body.String())
			}
			if w := indexInterfaceCall(h, "GET", outputRowRoute, ""); w.Code != 405 {
				t.Fatal(w.Code)
			}
			for _, q := range []string{"null", "{}", "{\"height\":1,\"vout\":0}", "{\"height\":1,\"tx_index\":0,\"vout\":-1}", "{\"height\":1,\"tx_index\":1,\"vout\":0}", "{\"height\":1,\"tx_index\":0,\"vout\":0,\"peers\":true}"} {
				if w := indexInterfaceCall(h, "POST", outputRowRoute, q); w.Code != 400 {
					t.Fatal(w.Code, q)
				}
			}
			if shared {
				detachLookup(t, p, locatorTransactions)
				r, e = a.savedOutput(ctx, 9, 0, 0)
				if e != nil || r.State != "unknown" || r.Spend != nil || r.Value == nil || r.Script == nil || r.TxID != "" {
					t.Fatal("missing dependency", r, e)
				}
			}
		})
	}
}

func TestOutputStandaloneAndLaterFields(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 170, locatorSpenders)
	before, err := readLocatorHead(p, locatorSpenders)
	if err != nil || before.Revision == "" {
		t.Fatal("missing spend revision", before.Revision, err)
	}
	r, e := a.savedOutput(t.Context(), 9, 0, 0)
	if e != nil || r.State != "spent" || r.Mask != outputSpend || r.PositionSource != "spends" || r.Value != nil || r.Script != nil {
		t.Fatal(r, e)
	}
	buildOutputTracks(t, a, 100, savedValueID)
	p = buildOutputTracks(t, a, 170, savedScriptID)
	after, err := readLocatorHead(p, locatorSpenders)
	if err != nil || after.Revision != before.Revision {
		t.Fatal("column backfill changed spend revision", before.Revision, after.Revision, err)
	}
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); err != nil {
		t.Fatal(err)
	}
	fieldRestart(t, a)
	r, e = a.savedOutput(t.Context(), 9, 0, 0)
	if e != nil || r.Mask != outputRoles || r.Value == nil || *r.Value != 5000000000 || r.Script == nil || len(*r.Script) != 134 ||
		r.State != "spent" || r.Spend == nil || r.Spend.Height != 170 || r.Spend.Tx != 1 || r.Spend.Input == nil || *r.Spend.Input != 0 {
		t.Fatal(r, e)
	}
	r, e = a.savedOutput(t.Context(), 170, 1, 1)
	if e != nil || r.Mask != 6 || r.Value != nil || r.Script == nil || r.State != "unspent" {
		t.Fatal(r, e)
	}
}

func TestOutputDirectoryIntegrity(t *testing.T) {
	raw := appendOutputHeader(nil, outputSpend, 4)
	raw = append(raw, make([]byte, 64)...)
	raw = append(raw, 1, 3)
	d, e := decodeOutputDirectory(raw, 2, 260)
	if e != nil {
		t.Fatal(e)
	}
	if n, count, _, e := d.at(1, 2); e != nil || n != 3 || count != 3 {
		t.Fatal(n, count, e)
	}
	for i := 1; i < len(raw); i++ {
		if _, e := decodeOutputDirectory(raw[:i], 2, 260); e == nil {
			t.Fatal("truncation accepted", i)
		}
	}
	for _, i := range []int{0, len(outputMagic), len(outputMagic) + 1, len(raw) - 1} {
		b := bytes.Clone(raw)
		b[i] ^= 32
		if _, e := decodeOutputDirectory(b, 2, 260); e == nil {
			t.Fatal("bad directory", i)
		}
	}
	if d, e := decodeOutputDirectory(nil, 1, 81); e != nil || d.mask != 0 {
		t.Fatal("legacy", e)
	}
}

func TestOutputRawEngineReads(t *testing.T) {
	for _, n := range []int{0, 1, 252, 253, 65535, 65536} {
		for _, value := range []uint64{0, 1, 1 << 40} {
			raw := make([]byte, 90)
			binary.LittleEndian.PutUint64(raw[82:], value)
			switch {
			case n < 253:
				raw = append(raw, byte(n))
			case n <= 65535:
				raw = binary.LittleEndian.AppendUint16(append(raw, 253), uint16(n))
			default:
				raw = binary.LittleEndian.AppendUint32(append(raw, 254), uint32(n))
			}
			at := len(raw)
			raw = append(raw, make([]byte, n)...)
			r := beginIndex(&blockView{verifiedRaw: raw, TransactionCount: 1}, outputColumnProgram)
			r.V[rvOutputStart] = 82
			if outputColumnProgram.value(&r.Row) != value || outputColumnProgram.scriptAt(&r.Row) != uint64(at) || outputColumnProgram.scriptLen(&r.Row) != uint64(n) || r.Err != nil {
				t.Fatal(n, value, r.Err)
			}
			r.Raw = raw[:at-1]
			_ = outputColumnProgram.scriptLen(&r.Row)
			if r.Err == nil {
				t.Fatal("truncated prefix", n)
			}
		}
	}
}

// A short hint only narrows the disk search. Force a collision across
// multiple pages and at the same height. No reference may use the first hit.
func TestOutputPrefixIsNotIdentity(t *testing.T) {
	ctx := t.Context()
	a, _, blocks := readyFixture(t, 170)
	p := windowPin(t, a)
	tx := locatorTransactions
	h, e := readLocatorHead(p, tx)
	if e != nil {
		t.Fatal(e)
	}
	q := locatorBatchForTest(t, blocks, tx, 0, 170)
	prefix := []byte{0, 1, 2, 3}
	for i := range q.Keys {
		copy(q.Keys[i][:], prefix)
		binary.BigEndian.PutUint32(q.Keys[i][4:8], uint32(i))
	}
	want := fmt.Sprintf("%x", q.Keys[len(q.Keys)-1][:32])
	if e = h.append(ctx, p, fieldRunTrack{ID: tx, From: 0, To: 170}, q); e != nil {
		t.Fatal(e)
	}
	h, e = readLocatorHead(p, tx)
	if e != nil {
		t.Fatal(e)
	}
	target, e := a.blockHashTarget(170)
	if e != nil {
		t.Fatal(e)
	}
	got, e := h.reverseTransaction(ctx, p, target, 1, prefix)
	if e != nil || got != want {
		t.Fatal(got, want, e)
	}
	if _, e = h.reverseTransaction(ctx, p, target, 2, prefix); !errors.Is(e, errLocatorDamage) {
		t.Fatal("position absent", e)
	}
	if _, e = a.savedOutput(ctx, 170, 1, 1); !errors.Is(e, errLocatorMissing) {
		t.Fatal("invented an output", e)
	}
	if e = h.visitSearch(ctx, p, prefix, func([]byte) error { return nil }); !errors.Is(e, errLocatorDamage) {
		t.Fatal("accepted short public search", e)
	}
}

func TestOutputPartialSpendsAndDamage(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 20, locatorSpenders, savedValueID, savedScriptID)
	ctx := t.Context()
	r, e := a.savedOutput(ctx, 9, 0, 0)
	if e != nil || r.State != "unknown" || r.Through == nil || *r.Through != 20 || r.Tip != 170 || r.Spend != nil {
		t.Fatal("incomplete negative", r, e)
	}
	// A positive hit is useful even when there is an intervening gap.
	h, e := readLocatorHead(p, locatorSpenders)
	if e != nil {
		t.Fatal(e)
	}
	q := locatorBatchForTest(t, b, locatorSpenders, 170, 170) // old blocks have no reverse directory
	if e = h.append(ctx, p, fieldRunTrack{ID: h.ID, From: 170, To: 170}, q); e != nil {
		t.Fatal(e)
	}
	r, e = a.savedOutput(ctx, 9, 0, 0)
	if e != nil || r.State != "spent" || r.Spend == nil || r.Spend.Height != 170 || *r.Through != 20 {
		t.Fatal("sparse positive", r, e)
	}
	// Corrupt just the saved column payload. The raw block is still present
	// and must not be used to conceal corruption in the selected data.
	ids, e := p.listHeads()
	if e != nil || len(ids) != 1 {
		t.Fatal(ids, e)
	}
	head, e := p.readHead(ids[0])
	if e != nil {
		t.Fatal(e)
	}
	ref, e := head.ref(p, 0)
	if e != nil {
		t.Fatal(e)
	}
	path, offset, n := testTxSpan(t, p, ref.Hash, ref.From, txColumns)
	flipTxByte(t, path, offset+n-1, 0x40)
	if r, e := a.savedOutput(ctx, 9, 0, 0); e == nil || r.Value != nil || r.Spend != nil {
		t.Fatal("damaged column", r, e)
	}
}

func TestOutputZeroAndEmptyArePresent(t *testing.T) {
	f, e := parseBitcoinFields([]string{"header", savedValueID, savedScriptID})
	if e != nil {
		t.Fatal(e)
	}
	s := bitcoinFieldSet{meta: newBitcoinFieldMeta(1, 1, f), headers: []bitcoinHeaderRecord{{TxCount: 1}}, transactions: []bitcoinTxRecord{{OutputCount: 1}}, outputs: []bitcoinOutputRecord{{}}, amounts: []uint64{0}}
	r := outputRow{Height: 1}
	if e = r.column(&s); e != nil || r.Value == nil || r.Script == nil || *r.Value != 0 || *r.Script != "" || r.excluded {
		t.Fatal("empty versus missing", r, e)
	}
	raw, e := json.Marshal(r)
	if e != nil || !bytes.Contains(raw, []byte("\"value_sats\":0")) || !bytes.Contains(raw, []byte("\"script_pubkey\":\"\"")) {
		t.Fatal(string(raw), e)
	}
	s.amounts[0] = 1
	if e = r.column(&s); !errors.Is(e, errTableSegmentDamage) {
		t.Fatal("conflicting copies", e)
	}
	s.amounts[0] = 0
	s.transactions[0].OutputCount = 2
	if e = r.column(&s); !errors.Is(e, errTableSegmentDamage) {
		t.Fatal("different shape", e)
	}
}

func TestOutputLaterSpendLeavesHistoryUnchanged(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 169, savedValueID, savedScriptID, locatorSpenders)
	ids, e := p.listHeads()
	if e != nil || len(ids) != 1 {
		t.Fatal(ids, e)
	}
	h, e := p.readHead(ids[0])
	if e != nil {
		t.Fatal(e)
	}
	before, e := h.ref(p, 0)
	if e != nil {
		t.Fatal(e)
	}
	// Extend Spends by one block using the same native writer.
	spend, e := readLocatorHead(p, locatorSpenders)
	if e != nil {
		t.Fatal(e)
	}
	x, e := parseBlockAtTarget(columnTarget(170, b[170][:80]), b[170], "test", false)
	if e != nil {
		t.Fatal(e)
	}
	q := &locatorBatch{ID: locatorSpenders, From: 170, outputs: outputSpend}
	if e = appendLocatorBlock(&x, q); e != nil {
		t.Fatal(e)
	}
	if e = spend.append(t.Context(), p, fieldRunTrack{ID: locatorSpenders, From: 170, To: 170}, q); e != nil {
		t.Fatal(e)
	}
	row, e := a.savedOutput(t.Context(), 9, 0, 0)
	if e != nil || row.State != "spent" || row.Spend.Height != 170 || row.Mask != 7 {
		t.Fatal(row, e)
	}
	after, e := p.readHead(ids[0])
	if e != nil || after.Checksum != h.Checksum {
		t.Fatal("rewritten history", e)
	}
	ref, e := after.ref(p, 0)
	if e != nil || ref != before {
		t.Fatal("changed immutable reference", ref, e)
	}
}
