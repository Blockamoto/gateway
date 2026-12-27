package main

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Exercise real process termination. The helper owns a newly created test
// folder, syncs a batch, starts another, then exits with no DB.Close.
func TestRetentionUnexpectedExit(t *testing.T) {
	const flag = "GATEWAY_TEST_RETENTION_EXIT"
	const code = 71
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	if path := os.Getenv(flag); path != "" {
		if filepath.Base(path) != "exit-only" {
			t.Fatal("invalid test path")
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		a := &app{dataDir: path}
		p := windowPin(t, a)
		p.live = false
		f := fieldRunner{pin: p, view: fieldRunView{Tracks: []fieldRunProgress{{fieldRunTrack: fieldRunTrack{ID: coinTrack, Amounts: true, Scripts: true}}}}}
		b, e := f.beginCoins(ctx)
		if e != nil {
			t.Fatal(e)
		}
		// Only use already packed fixture bytes, never an initialized client.
		data, e := os.ReadFile("testdata/table-0-170.bin")
		if e != nil {
			t.Fatal(e)
		}
		var blocks [][]byte
		for len(data) > 0 {
			n := int(binary.LittleEndian.Uint32(data[4:8]))
			if n < 81 || n > len(data)-8 {
				t.Fatal("bad fixture")
			}
			blocks = append(blocks, data[8:8+n])
			data = data[8+n:]
		}
		for h := int64(0); h <= 170; h++ {
			v := stateViewTest(t, blocks, h)
			rule, e := b.coins(v)
			if e != nil {
				t.Fatal(e)
			}
			if e = projectCheckedBlock(ctx, v, nil, rule); e != nil {
				t.Fatal(e)
			}
			if h == 169 {
				if e = f.publishCoins(ctx, b); e != nil {
					t.Fatal(e)
				}
				b, e = f.beginCoins(ctx)
				if e != nil {
					t.Fatal(e)
				}
			}
		}
		if b.head.tip().Rows != 171 {
			t.Fatal("expected unsaved changes")
		}
		os.Exit(code)
	}
	path := filepath.Join(t.TempDir(), "exit-only")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestRetentionUnexpectedExit$")
	cmd.Env = append(os.Environ(), flag+"="+path)
	if out, e := cmd.CombinedOutput(); e == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("helper failed %v %s", e, out)
	}
	a := &app{dataDir: path}
	before := checkedTipTest(t, a)
	if tip := before.tip(); tip.Height != 169 || tip.Rows != 169 || tip.Total != 845000000000 {
		t.Fatal(tip)
	}
	p := windowPin(t, a)
	p.live = false
	f := fieldRunner{pin: p, coinHead: before, view: fieldRunView{Tracks: []fieldRunProgress{{fieldRunTrack: fieldRunTrack{ID: coinTrack, Amounts: true, Scripts: true}}}}}
	defer f.closeCoins()
	b, e := f.beginCoins(ctx)
	if e != nil {
		t.Fatal(e)
	}
	_, _, blocks := readyFixture(t, 170)
	v := stateViewTest(t, blocks, 170)
	r, e := b.coins(v)
	if e != nil {
		t.Fatal(e)
	}
	if e = projectCheckedBlock(ctx, v, nil, r); e != nil {
		t.Fatal(e)
	}
	if e = f.publishCoins(ctx, b); e != nil {
		t.Fatal(e)
	}
	f.closeCoins()
	if tip := checkedTipTest(t, a).tip(); tip.Height != 170 || tip.Rows != 171 || tip.Total != 850000000000 {
		t.Fatal(tip)
	}
}
