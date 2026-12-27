package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func outputGroupSample(from, to int64, hash string, values []byte) tableRunSummary {
	def := []byte(`{"format":"gateway.table-run/1","runtime":"table-scan/1","mode":"fields","name":"outputs","recipe":{}}`)
	return tableRunSummary{Definition: def, ID: recipeStoreHash(def), SourceRevision: genesisHashDisplay, BlockHash: hash, From: from, To: to, Values: values, ValuesHash: recipeStoreHash(values)}
}
func checkGroupRoundTrip(t *testing.T, s tableRunSummary, packed, withIDs bool) {
	t.Helper()
	for _, segmented := range []bool{false, true} {
		if segmented {
			s.SourceID = genesisHashDisplay
		}
		magic := tableRunMagic
		if segmented {
			magic = tableRunSegmentsMagic
		}
		if withIDs {
			magic = tableRunOutputIDsMagic
			if segmented {
				magic = tableRunSegmentOutputIDsMagic
			}
		} else if packed {
			magic = tableRunOutputMagic
			if segmented {
				magic = tableRunSegmentOutputMagic
			}
		}
		raw, e := s.encode()
		if e != nil {
			t.Fatal(e)
		}
		if string(raw[:8]) != magic {
			t.Fatalf("wrong encoding %q want %q", raw[:8], magic)
		}
		if packed && len(raw) >= binary.Size(tableRunHeader{})+32+len(s.Values)+len(s.Definition) {
			t.Fatal("encoding grew")
		}
		dir := t.TempDir()
		file := filepath.Join(dir, s.ID+".bin")
		if e = os.WriteFile(file, raw, 0600); e != nil {
			t.Fatal(e)
		}
		for _, values := range []bool{false, true} {
			got, e := readTableRun(dir, s.ID, values)
			if e != nil || got.State == "damaged" || got.Revision != recipeStoreHash(raw) || got.ValuesHash != s.ValuesHash || got.SourceID != s.SourceID || got.SourceRevision != s.SourceRevision || got.Bytes != int64(len(raw)) || values && !bytes.Equal(got.Values, s.Values) || !values && got.Values != nil {
				t.Fatal("reopen failed", e, got.State, values, len(got.Values))
			}
		}
		for _, pos := range []int{binary.Size(tableRunHeader{}), len(raw) - len(s.Values)/8, len(raw) - 1} {
			if pos < 0 {
				continue
			}
			raw[pos] ^= 0xff
			if e = os.WriteFile(file, raw, 0600); e != nil {
				t.Fatal(e)
			}
			for _, values := range []bool{false, true} {
				got, e := readTableRun(dir, s.ID, values)
				if e != nil || got.State != "damaged" || got.Values != nil {
					t.Fatal("damage not detected", e, pos, values)
				}
			}
			raw[pos] ^= 0xff
		}
	}
}

func TestTableOutputGroupsLosslessAndFallback(t *testing.T) {
	data := strings.ReplaceAll(`{"tables":{"outputs":{"layout":"columns","length":3,"parents":[{"start":0,"height":170,"block_hash":"HASH","tx_index":0},{"start":1,"height":170,"block_hash":"HASH","tx_index":1}],"fields":{"output_index":[0,0,1],"Amount":[{"$integer":"900719925474099312345"},null,{"$unknown":true}],"Flags":[true,false,"<empty>"]}}},"head":{"height":170,"block_hash":"HASH"},"summary":{}}`, "HASH", genesisHashDisplay)
	s := outputGroupSample(170, 170, genesisHashDisplay, []byte(data))
	checkGroupRoundTrip(t, s, true, false)
	for _, tc := range [][2]string{
		{"[0,0,1]", "[0,0,2]"}, {"[0,0,1]", "[0,1,0]"},
		{`"tx_index":1`, `"tx_index":2`}, {`"height":170`, `"height":169`},
		{`"start":1`, `"start":0`}, {`"start":0`, `"start":1`},
		{`"start":0`, `"start":0,"txid":"a"`},
		{genesisHashDisplay, strings.Repeat("a", 64)},
		{`"Flags":[true,false,`, `"Flags":[false,`},
		{`"output_index"`, `"input_index"`},
	} {
		changed := strings.Replace(data, tc[0], tc[1], 1)
		if changed == data {
			t.Fatal(tc)
		}
		x := outputGroupSample(s.From, s.To, s.BlockHash, []byte(changed))
		if x.compactOutputs() != nil {
			t.Fatal("lost explicit identities", tc)
		}
		if tc[0] == "[0,0,1]" {
			checkGroupRoundTrip(t, x, false, false)
		}
	}
	for _, def := range []string{`{"mode":"match"}`, `{"mode":"project"}`, `{"mode":"fields","recipe":{"child":{}}}`, `{"mode":"fields","recipe":{"filter":"where"}}`} {
		x := s
		x.Definition = json.RawMessage(def)
		if x.compactOutputs() != nil {
			t.Fatal("non-canonical result compacted", def)
		}
	}
	packed := s.compactOutputs().data
	for _, off := range []int{0, 4, 40, 44, 48} {
		bad := bytes.Clone(packed)
		binary.LittleEndian.PutUint32(bad[off:], ^uint32(0))
		if restoreOutputGroups(bad, 170, 170, false) != nil {
			t.Fatal("invalid boundary", off)
		}
	}
	for n := 0; n < len(packed); n++ {
		if restoreOutputGroups(packed[:n], 170, 170, false) != nil {
			t.Fatal("truncated output", n)
		}
	}
}

// The worker includes txid when it has the full transaction identity.
// Preserve it even when the lookup index is off or the block is pruned.
func TestTableOutputGroupsWithTransactionIDs(t *testing.T) {
	hash1, hash2 := genesisHashDisplay, strings.Repeat("d", 64)
	id1, id2, id3 := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	data := strings.NewReplacer("H0", hash1, "H1", hash2, "T0", id1, "T1", id2, "T2", id3).Replace(`{"tables":{"outputs":{"layout":"columns","length":5,"parents":[{"start":0,"height":0,"block_hash":"H0","txid":"T0","tx_index":0},{"start":1,"height":1,"block_hash":"H1","txid":"T1","tx_index":0},{"start":3,"height":1,"block_hash":"H1","txid":"T2","tx_index":1}],"fields":{"output_index":[0,0,1,0,1],"Amount":[{"$integer":"5000000000"},null,{"$unknown":true},false,{"$integer":"900719925474099312345"}]}}},"head":{"height":1,"block_hash":"H1"},"summary":{}}`)
	s := outputGroupSample(0, 1, hash2, []byte(data))
	checkGroupRoundTrip(t, s, true, true)
	p := s.compactOutputs()
	if p == nil || !p.withIDs || !bytes.Equal(restoreOutputGroups(p.data, 0, 1, true), s.Values) {
		t.Fatal("lost parent identities")
	}
	if restoreOutputGroups(p.data, 0, 1, false) != nil {
		t.Fatal("accepted identified groups with wrong stride")
	}
	for n := 0; n < len(p.data); n++ {
		if restoreOutputGroups(p.data[:n], 0, 1, true) != nil {
			t.Fatal("truncated identified group", n)
		}
	}
	for _, at := range []int{0, 4, 40, 76, 112, 148, 184} {
		broken := bytes.Clone(p.data)
		binary.LittleEndian.PutUint32(broken[at:], ^uint32(0))
		if restoreOutputGroups(broken, 0, 1, true) != nil {
			t.Fatal("bad count or boundary", at)
		}
	}
	for _, bad := range []string{
		strings.Replace(data, `,"txid":"`+id1+`"`, "", 1),
		strings.Replace(data, `,"txid":"`+id2+`"`, "", 1),
		strings.Replace(data, id2, strings.ToUpper(id2), 1),
		strings.Replace(data, id2, "deadbeef", 1),
		strings.Replace(data, "[0,0,1,0,1]", "[0,0,0,0,1]", 1),
	} {
		if bad == data {
			t.Fatal("test did not change the result")
		}
		x := outputGroupSample(0, 1, hash2, []byte(bad))
		if x.compactOutputs() != nil {
			t.Fatal("must keep explicit identities")
		}
		checkGroupRoundTrip(t, x, false, false)
	}
}
