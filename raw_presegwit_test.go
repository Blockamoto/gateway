package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRawPreSegwit434499(t *testing.T) {
	path := os.Getenv("GATEWAY_QA_434499")
	if path == "" {
		t.Skip("requires public block 434499")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h, e := os.ReadFile(strings.TrimSuffix(path, ".block") + ".header")
	if e != nil || len(h) != 80 {
		t.Fatal("missing checked header", e)
	}
	const hash = "0000000000000000010821c880d75e6e325705bf19f01f3a5a9399fa5d4f06e6"
	ctx := context.Background()
	v, e := parseBlockDetailed(434499, hash, h, b, "checked", false)
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range []struct {
		height int64
		header []byte
	}{{434499, nil}, {-1, nil}, {481824, h}} {
		if _, err := parseBlockDetailed(c.height, hash, c.header, b, "strict", false); err == nil || !strings.Contains(err.Error(), "coinbase witness") {
			t.Fatal("missing strict witness rejection", err)
		}
	}
	if _, err := recipeBlockBodySourceEvent(ctx, v); err != nil {
		t.Error(err)
	}
	if _, err := recipeOrderedSourceFromBlock(ctx, v); err != nil {
		t.Error(err)
	}
	v.verifiedRaw[len(v.verifiedRaw)-1] ^= 1
	if _, err := recipeBlockBodySourceEvent(ctx, v); err == nil {
		t.Fatal("changed bytes accepted")
	}
}
func TestRawPauseResume434499(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		a := runTestApp(t)
		ctx := context.Background()
		b := mainnetBlockOne(t)
		h := hash256(b[:80])
		path := filepath.Join(a.dataDir, "indexes", "sources", reverseHex(h[:])+".block")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		zero, one := int64(0), int64(1)
		req := indexRunRequest{In: &zero, Out: &one, Consumers: []indexRunSelection{{Index: "blocks", Armed: true, Live: true}}}
		start := func() {
			p, e := a.planIndexRun(ctx, req)
			if e != nil || !p.Ready {
				t.Fatal(e, p)
			}
			if _, e = a.startIndexRun(ctx, req, p.PlanID); e != nil {
				t.Fatal(e)
			}
		}
		start()
		w := waitRunCondition(t, a, func(d indexRunDocument) bool { return d.Run != nil && d.Run.State == "waiting" })
		if _, e := a.controlIndexRun(ctx, w.Run.ID, "pause"); e != nil {
			t.Fatal(e)
		}
		d := waitRun(t, a)
		if d.Run.State != "paused" || d.Run.Consumers[0].Height != 0 {
			t.Fatal(d.Run)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		if cancel {
			if _, e := a.controlIndexRun(ctx, d.Run.ID, "cancel"); e != nil {
				t.Fatal(e)
			}
			a = &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus()}
			start()
		} else if _, e := a.controlIndexRun(ctx, d.Run.ID, "resume"); e != nil {
			t.Fatal(e)
		}
		done := waitRun(t, a)
		if done.Run.State != "complete" || done.Run.Consumers[0].Height != 1 {
			t.Fatal(done.Run)
		}
		t.Log("cancel then restart", cancel, "reads", done.Run.Counts.SourceReads)
	}
}
