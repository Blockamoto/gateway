package main

import (
	"context"
	"encoding/hex"
	"os"
	"testing"
	"time"
)

func TestCanonicalTableHeaderView(t *testing.T) {
	a, raw, _ := tableHashFixture(t)
	ctx := context.Background()
	write := func(b []byte) {
		t.Helper()
		if err := os.WriteFile(a.headersPath, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	observe := func(n int64) {
		t.Helper()
		v := indexStatusView{Observation: statusObservation("progress", time.Now(), false)}
		a.refreshIndexStatusProgress(&v)
		a.observeIndexProgressChain(&v)
		if v.HeaderFields.Through != n || v.HeaderFields.Enabled != (n >= 0) {
			t.Fatal(v.HeaderFields, n)
		}
		if n >= 0 {
			digest := hash256(raw[n*80 : n*80+80])
			if v.HeaderFields.Hash != reverseHex(digest[:]) {
				t.Fatal(v.HeaderFields)
			}
		}
	}
	write(raw[:80])
	observe(0)
	n, e := a.appendCheckedHeaders(ctx, a.headersPath, 1, [][]byte{raw[80:160]})
	if e != nil || n != 2 {
		t.Fatal(n, e)
	}
	if a.tableHeaders.proof.count != 2 {
		t.Fatal("append did not inherit the checked prefix")
	}
	observe(1)
	a = &app{dataDir: a.dataDir, headersPath: a.headersPath}
	observe(1)
	n, e = a.appendCheckedHeaders(ctx, a.headersPath, 2, [][]byte{raw[160:240]})
	if e != nil || n != 3 {
		t.Fatal(n, e)
	}
	observe(2)
	h := indexInterfaceHandler(a)
	for _, q := range []string{"order=desc&limit=2&formula_data=1", "sort=nonce&formula_data=1", "heights=2,0&formula_data=1", "min.timestamp=1231006505&formula_data=1"} {
		page := sheetBlocksGET(t, h, q)
		if len(page.Rows) < 2 {
			t.Fatal(page)
		}
		for _, r := range page.Rows {
			header := raw[r.Height*80 : r.Height*80+80]
			digest := hash256(header)
			if r.SheetHeader == nil || *r.SheetHeader != *decodeSheetHeader(header) || r.HeaderHex != hex.EncodeToString(header) || r.Hash != reverseHex(digest[:]) {
				t.Fatal(q, r)
			}
		}
	}
	before, _ := os.Stat(a.headersPath)
	changed := append([]byte(nil), raw...)
	changed[90] ^= 1
	write(changed)
	if a.tableHeaders.watch != nil {
		if e := os.Chtimes(a.headersPath, before.ModTime(), before.ModTime()); e != nil {
			t.Fatal(e)
		}
	}
	observe(0)
	page := sheetBlocksGET(t, h, "sort=timestamp&formula_data=1")
	if len(page.Rows) != 3 || page.Rows[0].SheetHeader == nil || page.Rows[1].SheetHeader != nil || page.Rows[2].HeaderHex != "" {
		t.Fatal(page)
	}
	if got := sheetBlocksGET(t, h, "min.timestamp=1"); got.Total != 1 {
		t.Fatal(got)
	}
	write(raw[:159])
	observe(-1)
	if _, e := a.sheetBlocksPage(ctx, sheetBlocksQuery{limit: 1, to: -1}); e == nil {
		t.Fatal("torn header file accepted")
	}
	write(raw)
	observe(2)
	if e := os.Remove(a.headersPath); e != nil {
		t.Fatal(e)
	}
	observe(-1)
	if got := sheetBlocksGET(t, h, ""); got.Total != 0 {
		t.Fatal(got)
	}
}
