package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSecondaryColumnFiltersAndAllPages(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	digest := hash256(headers[80:160])
	anchor := reverseHex(digest[:])
	r := makeRunExample("fields", "Column coverage", anchor, 1)
	records := []bitcoinRow{}
	for i := range 820 {
		records = append(records, bitcoinRow{"height": i / 410, "output_index": i % 410, "tx_index": i % 3, "block_hash": []string{genesisHashDisplay, anchor}[i/410],
			"Amount": map[string]string{"$integer": strconv.Itoa(i % 4)}})
	}
	records = append(records, bitcoinRow{"height": 1, "Amount": nil}, bitcoinRow{"height": 1, "Amount": "000100"},
		bitcoinRow{"height": 1, "Amount": map[string]string{"$integer": "99999999999999999999999999"}})
	b, _ := json.Marshal(records)
	r.values = fmt.Sprintf(`{"head":{"height":1,"block_hash":%q},"tables":{"records":%s},"summary":{}}`, anchor, b)
	saved := runCall(t, h, tableRunsRoute, r.request("", primary.Revision), 200)
	src := secondarySource{Kind: "calculation", ID: saved.ID, Revision: saved.Revision}
	base := secondaryRequest{Action: "filter", Source: src, Table: "records", Field: "Amount"}
	for _, mode := range []string{"scan", "index"} {
		if mode == "index" {
			secondaryBuildTest(t, h, base, "")
		}
		for _, reverse := range []bool{false, true} {
			q := base
			q.Sort = "output_index"
			q.Reverse = reverse
			q.Lower = &secondaryValue{"integer", "1"}
			q.Upper = &secondaryValue{"integer", "2"}
			q.Where = []secondaryCondition{{Column: "tx_index", Min: "1", Max: "2"}, {Column: "height", Min: "1"},
				{Column: "block_hash", Contains: strings.ToUpper(anchor[16:22])}, {Column: "output_index", Max: "380"}}
			var want, got []uint32
			for i := 410; i < 820; i++ {
				if i%3 >= 1 && i%4 >= 1 && i%4 <= 2 && i%410 <= 380 {
					want = append(want, uint32(i))
				}
			}
			if reverse {
				slices.Reverse(want)
			}
			if len(want) < 100 {
				t.Fatal("small test")
			}
			var first secondaryPage
			q.Limit = 7
			for page := 0; page < 100; page++ {
				var current secondaryPage
				secondaryCall(t, h, q, 200, &current)
				if page == 0 {
					first = current
				}
				if current.Total != int64(len(want)) || current.Query != first.Query || current.Mode != mode || current.Missing != 1 {
					t.Fatal(page, current.Total, current.Missing, current.Mode)
				}
				for _, item := range current.Rows {
					got = append(got, item.Row)
				}
				if current.Next == "" {
					break
				}
				q.Cursor = current.Next
			}
			if !slices.Equal(got, want) {
				t.Fatal("incorrect order", got, want)
			}
			stale := q
			stale.Sort = "height"
			stale.Cursor = first.Next
			secondaryCall(t, h, stale, 409, nil)
			q.Export = true
			q.Cursor = ""
			q.Limit = 0
			var all secondaryPage
			secondaryCall(t, h, q, 200, &all)
			if len(all.Rows) != len(want) || all.Next != "" || all.Query != first.Query || all.Mode != mode {
				t.Fatal("truncated export", len(all.Rows))
			}
			for n, x := range all.Rows {
				if x.Row != want[n] || x.Key.Value != strconv.Itoa(int(x.Row)%4) {
					t.Fatal(n, x)
				}
			}
		}
		q := base
		q.Export = true
		var all secondaryPage
		secondaryCall(t, h, q, 200, &all)
		if len(all.Rows) != 822 || all.Missing != 1 || all.Rows[820].Key.Value != "99999999999999999999999999" ||
			all.Rows[821].Key.Value != "000100" {
			t.Fatal("missing, rounded or reordered matches", len(all.Rows))
		}
		q.Where = []secondaryCondition{{Column: "value", Contains: "001"}}
		var text secondaryPage
		secondaryCall(t, h, q, 200, &text)
		if len(text.Rows) != 1 || text.Rows[0].Row != 821 {
			t.Fatal(text)
		}
		q.Where = []secondaryCondition{{Column: "type", Equals: "boolean"}}
		var none secondaryPage
		secondaryCall(t, h, q, 200, &none)
		if none.Total != 0 || len(none.Rows) != 0 || none.Rows == nil || none.Next != "" {
			t.Fatal(none)
		}
	}
	for _, c := range []secondaryCondition{{Column: "script", Equals: "A"}, {Column: "height", Min: "99", Max: "2"}, {Column: "part", Min: "-1"},
		{Column: "part", Contains: "1"}, {Column: "type", Contains: "abc", Equals: "abc"}, {Column: "type"}} {
		bad := base
		bad.Where = []secondaryCondition{c}
		secondaryCall(t, h, bad, 400, nil)
	}
	q := base
	q.Export = true
	q.Cursor = "x"
	secondaryCall(t, h, q, 400, nil)
	q = base
	q.Action = "build"
	q.Sort = "row"
	secondaryCall(t, h, q, 400, nil)
	q = base
	q.Sort = "__proto__"
	secondaryCall(t, h, q, 400, nil)
}
func TestSecondaryColumnBoundedExport(t *testing.T) {
	rows := secondaryRows{Count: secondaryMaxExportRows + 1, At: func(n uint32) (any, error) { return n, nil }, Locate: func(n uint32) (bitcoinRow, error) { return bitcoinRow{"height": 1}, nil }}
	d := secondaryData{Parts: []secondaryPart{{Open: func(context.Context, string, string) (secondaryRows, error) { return rows, nil }}}}
	q := secondaryRequest{Action: "filter", Table: "outputs", Field: "Amount", Export: true}
	out, err := q.filter(context.Background(), tableStorePin{}, d, nil)
	if err == nil || !strings.Contains(err.Error(), "Narrow") || len(out.Rows) != 0 {
		t.Fatal("returned a truncated file", err, len(out.Rows))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = q.filter(ctx, tableStorePin{}, d, nil); err == nil {
		t.Fatal("ignored a cancelled export")
	}
}
