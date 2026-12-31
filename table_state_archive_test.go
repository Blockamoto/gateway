package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"./internal/leveldb"
)

// Feed Bitcoin Core's hash_serialized_3 preimage, for a state with both
// optional columns. LevelDB orders the keys by wire hash and output number.
func writeCoinDigest(w io.Writer, key []byte, c currentCoin) {
	var tmp [19]byte
	binary.LittleEndian.PutUint32(tmp[0:], binary.BigEndian.Uint32(key[32:]))
	code := uint32(c.Height) << 1
	if c.Tx == 0 {
		code++
	}
	binary.LittleEndian.PutUint32(tmp[4:], code)
	binary.LittleEndian.PutUint64(tmp[8:], c.Amount)
	n := len(c.Script)
	end := 17
	if n < 253 {
		tmp[16] = byte(n)
	} else {
		tmp[16] = 253
		binary.LittleEndian.PutUint16(tmp[17:], uint16(n))
		end = 19
	}
	w.Write(key[:32])
	w.Write(tmp[:end])
	w.Write(c.Script)
}

// Explicit read-only fixture. Never point the writer, application, recovery
// helpers or budget at the archive. All new files live in the test profile.
// The reference map does not use the engine's transition, undo or storage.
func TestEngineArchiveReplay(t *testing.T) {
	root := os.Getenv("GATEWAY_ENGINE_READ_ONLY_ARCHIVE")
	if root == "" {
		t.Skip("optional mainnet archive")
	}
	end, e := strconv.ParseInt(os.Getenv("GATEWAY_ENGINE_LAST_HEIGHT"), 10, 64)
	if e != nil || end < 170 || end > 250000 {
		t.Fatal("choose an explicit bounded prefix through 170 to 250000")
	}
	begin := time.Now()
	ctx := context.Background()
	a, _, _ := readyFixture(t, 170)
	headers, e := os.Open(filepath.Join(root, "headers", "headers.bin"))
	if e != nil {
		t.Fatal(e)
	}
	defer headers.Close()
	rawHeaders := make([]byte, (end+1)*80)
	if _, e = io.ReadFull(headers, rawHeaders); e != nil {
		t.Fatal(e)
	}
	fieldHeaders(t, a, rawHeaders, int(end))
	// Use the same public role-assignment route as the blank editor.
	// The raw archive is opened read-only and never used as a result path.
	timeline := os.Getenv("GATEWAY_ENGINE_EXTERNAL_STATE") == "timeline"
	if timeline {
		a.sourcesOnly = true
		handler := fieldTest(t, a)
		for _, d := range authoredTimeline() {
			assignTimeline(t, handler, d, 200)
		}
		fieldRestart(t, a)
	}
	p := windowPin(t, a)
	p.live = false
	if timeline {
		if e = p.resolveTimeline(); e != nil {
			t.Fatal(e)
		}
		for _, id := range []string{locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders, timelineColumns, coinTrack} {
			prog := p.program(id)
			if prog == nil || prog == reviewedPrograms[id] || prog == outputColumnProgram {
				t.Fatal("expected user-assigned role", id)
			}
			t.Log("assigned", id, prog.hash)
		}
		ctx = context.WithValue(ctx, columnProgramKey{}, p.program(timelineColumns))
	}
	selection := fieldRunTrack{ID: coinTrack, Amounts: true, Scripts: true}
	// Exercise a user-supplied recipe with exactly the same source, reference
	// map and serialized coin digest as the built-in projection. The only
	// conversion to a currentCoin happens in the comparison below.
	external := os.Getenv("GATEWAY_ENGINE_EXTERNAL_STATE") == "unspent"
	decode := decodeCurrentCoin
	if external {
		prog, err := compileIndex(publicRecipe(t, "unspent"))
		if err != nil {
			t.Fatal(err)
		}
		if err = p.saveProgram(ctx, prog); err != nil {
			t.Fatal(err)
		}
		if err = p.bindProgram(prog.id, prog.hash); err != nil {
			t.Fatal(err)
		}
		selection = fieldRunTrack{ID: prog.id, Recipe: prog.hash}
		decode = func(_ statePolicy, b []byte, h int64) (currentCoin, error) {
			row, err := decodeKeyed(b, h)
			return currentCoin{Height: int64(row.height), Tx: int(row.tx), Amount: row.value, Script: row.data}, err
		}
		t.Logf("external state recipe %s", prog.hash)
	}
	f := fieldRunner{pin: p, view: fieldRunView{Tracks: []fieldRunProgress{{fieldRunTrack: selection}}}}
	defer f.closeCoins()
	type reference struct {
		height int64
		tx     int
		amount uint64
		script string
	}
	ref := map[string]reference{}
	var body *os.File
	defer func() {
		if body != nil {
			body.Close()
		}
	}()
	var catalog []byte
	var width int
	var batch *stateBatch
	var file uint32
	var total, txs, inputs, outputs, rawBytes, duplicates uint64
	var chunks int
	var baseRows, baseSats uint64
	for h := int64(0); h <= end; h++ {
		if h%rawSegmentMapRows == 0 {
			path := rawBodyCatalogHeightPath(root, h)
			width = rawMapWidth(path)
			catalog, e = os.ReadFile(path)
			if e != nil {
				t.Fatal(h, e)
			}
		}
		at := int(h%rawSegmentMapRows) * width
		if at+width > len(catalog) {
			t.Fatal("short catalog", h)
		}
		r, ok := decodeRawBodyCatalog(catalog[at : at+width])
		target := columnTarget(h, rawHeaders[h*80:h*80+80])
		if !ok || r.Height != h || r.Hash != target.HashDisplay {
			t.Fatal("catalog", h)
		}
		if body == nil || file != r.Location.File {
			if body != nil {
				body.Close()
			}
			file = r.Location.File
			body, e = os.Open(rawSegmentPath(root, file))
			if e != nil {
				t.Fatal(e)
			}
		}
		framed := make([]byte, rawSegmentFrameBytes+int(r.Bytes))
		if _, e = body.ReadAt(framed, r.Location.Offset); e != nil {
			t.Fatal(h, e)
		}
		if !rawSegmentFrameMatches(framed[:rawSegmentFrameBytes], target, &indexedRawBody{Bytes: int(r.Bytes)}) {
			t.Fatal("frame", h)
		}
		raw, e := logicalRaw(framed[:rawSegmentFrameBytes], framed[rawSegmentFrameBytes:])
		if e != nil {
			t.Fatal(h, e)
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != r.SHA256 {
			t.Fatal("digest", h)
		}
		v, e := parseBlockAtTarget(target, raw, "archive replay", false)
		if e != nil {
			t.Fatal(h, e)
		}
		if batch == nil {
			batch, e = f.beginCoins(ctx)
			if e != nil {
				t.Fatal(e)
			}
		}
		if external || timeline {
			batch.program = p.program(selection.ID)
		}
		rule, e := batch.stateProjection(ctx, &v)
		if e != nil {
			t.Fatal(h, e)
		}
		var tracks []*locatorBatch
		for _, id := range locatorIDs {
			tracks = append(tracks, &locatorBatch{ID: id, From: h, program: p.program(id)})
		}
		sinks := []tableProjection{rule}
		var set bitcoinFieldSet
		if timeline {
			columns := columnMask("outputs.value_sats") | columnMask("outputs.script_pubkey")
			set.meta = newBitcoinFieldMeta(h, h, columns)
			sinks = append(sinks, set.columnProjection(ctx, &v, 0, columns.readMask()))
		}
		if e = projectCheckedBlock(ctx, &v, tracks, sinks...); e != nil {
			t.Fatal(h, e)
		}
		if sha256.Sum256(raw) != digest {
			t.Fatal("changed source", h)
		}
		txs += uint64(len(v.Transactions))
		inputs += uint64(v.InputCount)
		outputs += uint64(v.OutputCount)
		rawBytes += uint64(len(raw))
		outputNumber := 0
		if timeline && (len(set.outputs) != v.OutputCount || len(set.amounts) != v.OutputCount) {
			t.Fatal("wrong number of output rows", h)
		}
		for i, tx := range v.Transactions {
			if i > 0 {
				for _, in := range tx.Inputs {
					k := fmt.Sprintf("%s:%d", in.PrevTxID, in.PrevVout)
					old, ok := ref[k]
					if !ok {
						t.Fatal("missing reference", h)
					}
					total -= old.amount
					delete(ref, k)
				}
			}
			for j, out := range tx.Outputs {
				if timeline {
					stored := set.outputs[outputNumber]
					if set.amounts[outputNumber] != out.ValueSats || int(stored.Script.Offset) != out.scriptOffset || int(stored.Script.Size)*2 != len(out.ScriptPubKey) {
						t.Fatal("user column differs from raw transaction", h, i, j)
					}
					outputNumber++
				}
				if h == 0 || len(out.ScriptPubKey) > 20000 || len(out.ScriptPubKey) >= 2 && out.ScriptPubKey[:2] == "6a" {
					continue
				}
				k := fmt.Sprintf("%s:%d", tx.TxID, j)
				if prior, exists := ref[k]; exists {
					if h != 91842 && h != 91880 {
						t.Fatal("duplicate reference", h)
					}
					duplicates++
					total -= prior.amount
				}
				ref[k] = reference{h, i, out.ValueSats, out.ScriptPubKey}
				total += out.ValueSats
			}
		}
		tip := batch.head.tip()
		if h == max(0, end-288) {
			baseRows, baseSats = tip.Rows, tip.Total
		}
		if tip.Rows != uint64(len(ref)) || tip.Total != total {
			t.Fatal("totals", h, tip.Rows, len(ref), tip.Total, total)
		}
		if h%512 == 511 || batch.charge > 12<<20 || h == end {
			if e = f.publishCoins(ctx, batch); e != nil {
				t.Fatal(h, e)
			}
			batch = nil
			chunks++
		}
		if h%10000 == 0 {
			t.Logf("height=%d rows=%d elapsed=%v", h, len(ref), time.Since(begin))
		}
	}
	var stats leveldb.DBStats
	if e := f.coinStore.db.Stats(&stats); e != nil {
		t.Fatal(e)
	}
	t.Logf("LevelDB before close io_read=%d io_write=%d level_read=%v level_write=%v", stats.IORead, stats.IOWrite, stats.LevelRead, stats.LevelWrite)
	f.closeCoins()
	for _, kind := range []string{"cold", "repeat"} {
		start := time.Now()
		if external {
			r, err := a.readKeyedReport(ctx, selection.Recipe, nil)
			if err != nil || !r.Current || r.Height != end || r.Rows != uint64(len(ref)) || r.Sum != fmt.Sprint(total) {
				t.Fatal("external summary mismatch", r, err)
			}
			t.Logf("%s summary=%v selected header=%s", kind, time.Since(start), r.Hash)
			continue
		}
		summary := a.coinReport(ctx, nil)
		if !summary.Current || summary.Height != end || summary.Rows != uint64(len(ref)) || summary.Total == nil || *summary.Total != total {
			t.Fatal("summary mismatch", summary)
		}
		t.Logf("%s summary=%v selected header=%s", kind, time.Since(start), summary.Hash)
	}
	// Time one reopen and measure actual, successful live-key lookups with
	// the same handle. This is diagnostic and never a machine-speed gate.
	var probes [][]byte
	for k := range ref {
		value, err := strconv.ParseUint(k[65:], 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		id, err := coinKey(k[:64], uint32(value))
		if err != nil {
			t.Fatal(err)
		}
		probes = append(probes, []byte(id))
		if len(probes) == 1024 {
			break
		}
	}
	readStart := time.Now()
	if e = p.readCoins(ctx, func(d *tableStateDB, h stateHead) error {
		if h.tip().Height != end || h.tip().Total != total || h.tip().Rows != uint64(len(ref)) {
			return fmt.Errorf("reopen mismatch")
		}
		pointStart := time.Now()
		for _, key := range probes {
			value, err := d.db.Get(key, nil)
			if err != nil {
				return err
			}
			if _, err = decode(h.Policy, value, end); err != nil {
				return err
			}
		}
		t.Logf("read-only reopen=%v, %d random live keys on open handle=%v", pointStart.Sub(readStart), len(probes), time.Since(pointStart))
		it := d.db.NewIterator(nil, nil)
		defer it.Release()
		var journal, frames int
		var logical, undo, checkpoints int64
		var groups int
		var last [32]byte
		hasher := sha256.New()
		for it.Next() {
			k := it.Key()
			if len(k) == 5 && k[0] == 'f' {
				frames++
				checkpoints += int64(len(k) + len(it.Value()))
				continue
			}
			if len(k) == 5 && k[0] == 'u' {
				journal++
				undo += int64(len(k) + len(it.Value()))
				continue
			}
			if bytes.Equal(k, stateHeadKey) {
				checkpoints += int64(len(k) + len(it.Value()))
				continue
			}
			if len(k) != 36 {
				return fmt.Errorf("unexpected record")
			}
			logical += int64(len(k) + len(it.Value()))
			key := fmt.Sprintf("%s:%d", reverseHex(k[:32]), binary.BigEndian.Uint32(k[32:]))
			coin, e := decode(h.Policy, it.Value(), end)
			expected, ok := ref[key]
			if e != nil || !ok || coin.Height != expected.height || coin.Tx != expected.tx || coin.Amount != expected.amount || hex.EncodeToString(coin.Script) != expected.script {
				return fmt.Errorf("wrong coin at %s", key)
			}
			delete(ref, key)
			if groups == 0 || !bytes.Equal(last[:], k[:32]) {
				copy(last[:], k[:32])
				groups++
			}
			writeCoinDigest(hasher, k, coin)
		}
		if e := it.Error(); e != nil {
			return e
		}
		if len(ref) != 0 || frames != journal+1 || journal != int(min(end, int64(288))) {
			return fmt.Errorf("coverage gap or undo leak, %d missing coins and %d undo", len(ref), journal)
		}
		t.Logf("frames=%d count=%d satoshis=%d live bytes=%d journal bytes=%d", journal, h.tip().Rows, h.tip().Total, logical, undo)
		t.Logf("checkpoint bytes=%d (base and undo anchors, manifest)", checkpoints)
		hash := sha256.Sum256(hasher.Sum(nil))
		t.Logf("height=%d tx_groups=%d hash_serialized_3=%s", end, groups, reverseHex(hash[:]))
		if want := os.Getenv("GATEWAY_ENGINE_REFERENCE_DIGEST"); want != "" && want != reverseHex(hash[:]) {
			return fmt.Errorf("coin digest differs from expected reference")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	inventory, e := inspectState(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("through=%d tx=%d inputs=%d outputs=%d BIP30=%d raw bytes=%d files=%d disk bytes=%d commits=%d cold compare=%v elapsed=%v", end, txs, inputs, outputs, duplicates, rawBytes, len(inventory.Names), inventory.Size, chunks, time.Since(readStart), time.Since(begin))
	for {
		b, e := f.beginCoins(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if b.head.tip().Height == max(0, end-288) {
			if b.head.tip().Rows != baseRows || b.head.tip().Total != baseSats || !errors.Is(b.rewind(ctx), errStateBranch) {
				t.Fatal("rollback boundary failed")
			}
			t.Logf("rewound to %d with rows=%d satoshis=%d, refused earlier rewind", b.head.tip().Height, baseRows, baseSats)
			break
		}
		for b.head.tip().Height > max(0, end-288) && b.charge < 16<<20 {
			if e = b.rewind(ctx); e != nil {
				t.Fatal(e)
			}
		}
		if e = f.publishCoins(ctx, b); e != nil {
			t.Fatal(e)
		}
		f.closeCoins()
	}
}
