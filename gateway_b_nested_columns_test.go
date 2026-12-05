package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func bNestedRoundtrip(t *testing.T, raw []byte) []byte {
	t.Helper()
	packed, ok := bPackNestedJSON(raw)
	if !ok || len(packed) >= len(raw) {
		t.Fatalf("didn't pack %d bytes (%q)", len(raw), raw[:min(len(raw), 128)])
	}
	got, err := bUnpackNestedJSON(packed, len(raw))
	if err != nil || !bytes.Equal(raw, got) {
		t.Fatalf("failed nested roundtrip: %v, %d vs %d", err, len(got), len(raw))
	}
	if _, err = bUnpackNestedJSON(packed, len(raw)-1); err == nil {
		t.Fatal("accepted value over limit")
	}
	return packed
}

func TestBNestedBitcoinCodec(t *testing.T) {
	hash := strings.Repeat("fe", 32)
	header := `{"version":-2147483648,"previous_hash":"` + hash + `","merkle_root":"` + hash + `","timestamp":4294967295,"bits":3,"nonce":0}`
	item := `{"data_length":0,"data":""}`
	witness := `{"data_length":2,"data":"00ff"}`
	input := `{"prev_txid":"` + hash + `","prev_vout":4294967295,"script_length":0,"script_sig":"","sequence":4294967295`
	output := `{"value_sats":18446744073709551615,"script_length":1,"script_pubkey":"ac"}`
	seg := input + `,"witness_count":2,"witness":[` + item + "," + witness + "]}"
	empty := input + `,"witness_count":0,"witness":[]}`
	tx := `{"version":-1,"marker":0,"flag":1,"input_count":2,"inputs":[` + empty + "," + seg + `],"output_count":1,"outputs":[` + output + `],"locktime":0}`
	tx2 := `{"version":1,"input_count":1,"inputs":[` + input + `}],"output_count":1,"outputs":[` + output + `],"locktime":42}`
	block := `{"header":` + header + `,"transaction_count":3,"transactions":[` + tx2 + "," + tx + "," + tx2 + "]}"
	for _, value := range []string{header, item, witness, input + "}", seg, empty, output, tx, tx2, block} {
		raw, _ := json.Marshal(value)
		packed := bNestedRoundtrip(t, raw)
		for i := 0; i < len(packed); i++ {
			if _, err := bUnpackNestedJSON(packed[:i], len(raw)); err == nil {
				t.Fatalf("accepted truncation at %d", i)
			}
		}
		if _, err := bUnpackNestedJSON(append(packed, 1), len(raw)); err == nil {
			t.Fatal("accepted trailing data")
		}
	}
	for _, other := range []string{`{"unrecognised":2}`, strings.Replace(witness, "00ff", "00FF", 1), strings.Replace(witness, "2", "3", 1), strings.Replace(tx, "-1", "-0", 1), strings.Replace(tx, "-1", "00", 1), strings.Replace(tx, "-1", "-2147483649", 1), strings.Replace(output, "18446744073709551615", "18446744073709551616", 1), strings.Replace(block, "transactions", "tx", 1), tx + " ", strings.Replace(witness, "00ff", "gggg", 1)} {
		raw, _ := json.Marshal(other)
		if _, ok := bPackNestedJSON(raw); ok {
			t.Fatal("silently reinterpreted unknown value", other)
		}
	}
}

func TestBNestedBitcoinRealBlocks(t *testing.T) {
	python := os.Getenv("GATEWAY_B_PYTHON")
	if python == "" {
		python = "python"
	}
	if _, err := exec.LookPath(python); err != nil {
		python = "python3"
		if _, err := exec.LookPath(python); err != nil {
			t.Skip("Python unavailable")
		}
	}
	for _, height := range []int{0, 908657} {
		if height == 908657 {
			if _, err := os.Stat("experiment-b/fixtures/908657.raw"); os.IsNotExist(err) {
				t.Log("optional mainnet fixture unavailable")
				continue
			}
		}
		cmd := exec.Command(python, "-B", "-c", `import sys,pathlib,bitcoin,alchemy_fields as fields,json
height=int(sys.argv[1])
raw=pathlib.Path("fixtures",str(height)+".raw").read_bytes()
b=bitcoin.parse_block(raw,selected_mainnet_height=height)
sys.stdout.write(json.dumps(fields._block_value(raw,height,b,"stored_block")))`, strconv.Itoa(height))
		cmd.Dir = "experiment-b"
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture %d: %v %s", height, err, raw[:min(len(raw), 256)])
		}
		packed := bNestedRoundtrip(t, raw)
		t.Logf("height %d: %d bytes of escaped decoded JSON, %d bytes of nested columns", height, len(raw), len(packed))
		if height == 908657 {
			_, k := binary.Uvarint(packed[3:])
			dir := packed[3+k:]
			for i := 0; i < bnColumns; i++ {
				n, k := binary.Uvarint(dir)
				dir = dir[k:]
				if i == bnAmount && n != 9571*8 || i == bnInputEnd && n != 3113*4 || i == bnWitnessEnd && n != 7697*4 || i == bnItemEnd && n != 13030*4 {
					t.Fatalf("unexpected directory column %d size %d", i, n)
				}
			}
		}
	}
}
