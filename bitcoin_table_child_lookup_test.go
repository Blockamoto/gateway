package main

import (
	"context"
	"fmt"
	"testing"
)

func TestSecondaryChildExact(t *testing.T) {
	a, headers := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	primary := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 1, []string{"header"}, ""), 200)
	digest := hash256(headers[80:160])
	anchor := reverseHex(digest[:])
	r := makeRunExample("fields", "custom keys", anchor, 1)
	r.values = fmt.Sprintf(`{"head":{"height":1,"block_hash":%q},"tables":{"records":[{"id":"007","occurrence":0},{"id":"008","occurrence":1},{"id":"007","occurrence":2}]},"summary":{}}`, anchor)
	saved := runCall(t, h, tableRunsRoute, r.request("", primary.Revision), 200)
	src := secondarySource{Kind: "calculation", ID: saved.ID, Revision: saved.Revision}
	s := newTableSegments(a)
	query := func(value string, ready bool) map[uint32]string {
		t.Helper()
		key := secondaryValue{Kind: "text", Value: value}
		seek, err := (secondaryRequest{Lower: &key, Upper: &key}).seek()
		if err != nil {
			t.Fatal(err)
		}
		got, used, err := s.childIndexedSeek(context.Background(), src, "records", "id", seek, 3)
		if err != nil || used != ready {
			t.Fatal(got, used, err)
		}
		return got
	}
	query("007", false)
	secondaryBuildTest(t, h, secondaryRequest{Action: "filter", Source: src, Table: "records", Field: "id"}, "")
	if got := query("007", true); len(got) != 2 || got[0] == "" || got[2] == "" {
		t.Fatal(got)
	}
	if got := query("7", true); len(got) != 0 {
		t.Fatal(got)
	}
}
