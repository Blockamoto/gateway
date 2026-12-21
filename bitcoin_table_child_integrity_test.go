package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestChildSearchScalarsMatchSecondary(t *testing.T) {
	for _, raw := range []string{
		`null`, `false`, `true`, `0`, `9007199254740993`, `-9007199254740993`, `1.25`, `1e3`,
		`""`, `"🚀"`, `"\uD800"`, `"line\n\"next\""`, `"\u003c"`,
		`{"$integer":"0"}`, `{"$integer":"-9007199254740993"}`, `{"$integer":"\u0037"}`,
		`{"$integer": "8"}`, `{"$integer":"1","extra":"2"}`, `{"$integer":1}`, `{}`, `[]`,
	} {
		var value any
		if err := decodeSecondaryJSON([]byte(raw), &value); err != nil {
			t.Fatal(err)
		}
		want, expected := secondaryScalar(value)
		got, err := childCell(raw).scalar()
		if (err == nil) != (expected == nil) || got != want {
			t.Errorf("%s became %v (%v), want %v (%v)", raw, got, err, want, expected)
		}
	}
}

func TestChildLargeDirectSearch(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	service := newTableSegments(a)
	// The long string fits in the saved column. Its encoded key would exceed
	// the secondary index limit. A direct search must still find other rows.
	raw := `[null,"","` + strings.Repeat("a", secondaryMaxKeyBytes/2) + `","x","😀","\ue000","Z",false,0,{"$integer":"7"},"\u0078"]`
	v := secondaryVector{Length: 11, Fields: map[string]json.RawMessage{"Value": json.RawMessage(raw)}}
	pin := childPagePin{ID: genesisHashDisplay, Revision: genesisHashDisplay}
	c := childPageRecipe{Parent: "blocks", Project: []string{"Value"}}
	for _, tc := range []struct {
		filter string
		want   []int
	}{
		{`"value":"x"`, []int{3, 10}},
		{`"value":"x","above":true`, []int{3, 4, 5, 10}},
		{`"no_lower":true,"upper":""`, []int{1}},
		{`"value":"😀","upper":"\ue000"`, []int{4, 5}},
		{`"kind":"integer","no_lower":true,"upper":"7"`, []int{8, 9}},
		{`"kind":"boolean","value":"false"`, []int{7}},
	} {
		var q childPageRequest
		if err := json.Unmarshal([]byte(`{"search":{"field":"Value",`+tc.filter+`}}`), &q); err != nil {
			t.Fatal(err)
		}
		if err := q.prepare(nil); err != nil {
			t.Fatal(err)
		}
		b := &childPageBlock{size: v.Length, columns: map[string]childPageColumn{}}
		windows := []childPageWindow{{height: 0, end: v.Length, block: b}}
		err := service.childColumns(context.Background(), &v, windows, pin, c, q, &childPageResponse{})
		if err != nil || !slices.Equal(b.matches, tc.want) {
			t.Errorf("filter %s matched %v, want %v, error %v", tc.filter, b.matches, tc.want, err)
		}
	}
}

func TestChildProjectionIntegrity(t *testing.T) {
	a, _, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 0, []string{"header"}, ""), 200)
	save := func(name, fingerprint, project string) childPagePin {
		t.Helper()
		r := makeRunExample("fields", name, genesisHashDisplay, 0)
		r.definition = fmt.Sprintf(`{"format":"gateway.table-run/1","runtime":"table-scan/1","mode":"fields","name":%q,
			"recipe":{"format":"gateway.table/1","runtime":"quickjs-wasm-0.32.0/table-js-1","expressions":"table-expression-v1",
			"fingerprint":%q,"dependencies":[],"recipe":{"child":{"name":"Example","parent":"blocks","fields":["Value = occurrence"],
			"count":"8","functions":[]%s}}}}`, name, recipeStoreHash([]byte(fingerprint)), project)
		r.values = fmt.Sprintf(`{"head":{"height":0,"block_hash":%q},"summary":{},"tables":{"blocks":{"layout":"columns","length":8,
			"parents":[{"height":0,"block_hash":%q,"start":0}],"fields":{"occurrence":[0,1,2,3,4,5,6,7],"transaction_ordinal":[0,1,2,3,4,5,6,7],
			"Value":[9007199254740993,-9007199254740993,9007199254740991,{"$integer":"9007199254740994"},null,"",false,0]}}}}`, genesisHashDisplay, genesisHashDisplay)
		x := runCall(t, h, tableRunsRoute, r.request("", primary.Revision), 200)
		return childPagePin{ID: x.ID, Revision: x.Revision}
	}
	base := save("base", "original", `,"project":["Value"]`)
	full := save("unprojected", "full workbook", "")
	stale := save("stale", "changed dependency", `,"project":["Value"]`)
	page := func(pins []childPagePin, extra string, status int) childPageResponse {
		t.Helper()
		raw, _ := json.Marshal(pins)
		request := fmt.Sprintf(`{"fields":["Value"],"sources":%s,"limit":10%s}`, raw, extra)
		reply := indexInterfaceCall(h, "POST", tableRunsRoute+"?child=page", request)
		var out childPageResponse
		if reply.Code != status || status == 200 && json.Unmarshal(reply.Body.Bytes(), &out) != nil {
			t.Errorf("wanted %d, got %d %.240s", status, reply.Code, reply.Body.String())
		}
		return out
	}
	browse := page([]childPagePin{base, full}, "", 200)
	if browse.Total != 8 || len(browse.Rows) != 8 {
		t.Fatal("unprojected and projected rows did not merge")
	}
	// Signed integer literals are valid saved values. Browser JSON parsing
	// would otherwise round them before the user could copy the exact key.
	for i, expected := range map[int]string{0: "9007199254740993", 1: "-9007199254740993", 3: "9007199254740994"} {
		if x, _ := browse.Rows[i]["Value"].(map[string]any); x["$integer"] != expected {
			t.Errorf("entry %d lost exact integer %s", i, expected)
		}
	}
	if browse.Rows[2]["Value"] != float64(9007199254740991) {
		t.Error("a safe integer lost its original encoding")
	}
	page([]childPagePin{base, stale}, "", 409)
	lookup := secondaryRequest{Source: base.source(), Table: "blocks", Field: "Value"}
	search := func(kind, value string) string {
		return fmt.Sprintf(`,"search":{"field":"Value","kind":%q,"value":%q}`, kind, value)
	}
	for _, indexed := range []bool{false, true} {
		if indexed {
			secondaryBuildTest(t, h, lookup, "")
		}
		for _, tc := range []struct {
			kind, value string
			ordinal     int
		}{
			{"integer", "9007199254740993", 0}, {"integer", "-9007199254740993", 1}, {"integer", "9007199254740994", 3},
			{"text", "", 5}, {"boolean", "false", 6}, {"integer", "0", 7},
		} {
			got := page([]childPagePin{base}, search(tc.kind, tc.value), 200)
			if got.Indexed != indexed || got.Total != 1 || len(got.Rows) != 1 || got.Rows[0]["occurrence"] != float64(tc.ordinal) {
				t.Errorf("wrong match for %s %q with index=%t", tc.kind, tc.value, indexed)
			}
		}
	}
	// A well-formed manifest can still describe the wrong number of rows.
	// A lookup must bind to the exact projection before reporting any result.
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	m := savedLiveIndex(t, pin, lookup)
	m.Pieces[0].Rows++
	if err := m.save(context.Background(), pin); err != nil {
		t.Fatal(err)
	}
	page([]childPagePin{base}, search("integer", "0"), 409)
}
