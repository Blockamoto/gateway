package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestBLookupSnapshot(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	handler := http.HandlerFunc(a.handleBLookup)
	url := "/api/v1/index/lookup?index=" + e.ID + "&revision=" + e.Revision + "&bottle=amounts"
	get := func(extra string, code int) bLookupResult {
		t.Helper()
		response := indexInterfaceCall(handler, "GET", url+extra, "")
		if response.Code != code {
			t.Fatalf("%s: HTTP %d: %s", extra, response.Code, response.Body)
		}
		var result bLookupResult
		if code == 200 {
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !recipeStoreHashValid(result.Snapshot) {
				t.Fatal(err, result)
			}
		} else if strings.Contains(response.Body.String(), `"matches"`) {
			t.Fatal("returned stale matches", response.Body)
		}
		return result
	}
	for _, bad := range []string{"", "x", strings.Repeat("A", 64), strings.Repeat("1", 64) + "&snapshot=" + strings.Repeat("1", 64)} {
		get("&snapshot="+bad, 400)
	}
	const exact = "&value=5000000000"
	const closed = "&from=0&to=1"
	const one = "&from=1&to=1"
	empty := get("", 200)
	publishBLookupTest(t, a, e, s, blocks[1], nil)
	get("&snapshot="+empty.Snapshot, 409)
	bounded := get(one, 200)
	open := get(exact, 200)
	sparse := get(closed, 200)
	if sparse.Missing != 1 || sparse.Total != 1 {
		t.Fatal(sparse)
	}
	// Fill a gap within the same pack. Paging the single-height window
	// remains valid, while both open and sparse searches have changed.
	publishBLookupTest(t, a, e, s, blocks[0], nil)
	pinned := get(one+"&snapshot="+bounded.Snapshot, 200)
	if pinned.Snapshot != bounded.Snapshot || pinned.Total != 1 {
		t.Fatal(pinned)
	}
	get(exact+"&snapshot="+open.Snapshot, 409)
	get(closed+"&offset=1&snapshot="+sparse.Snapshot, 409)
	for _, criteria := range []string{closed, exact} {
		first := get(criteria+"&limit=1", 200)
		second := get(criteria+"&limit=2&offset=1&snapshot="+first.Snapshot, 200)
		if first.Snapshot != second.Snapshot || first.Total != 2 || len(first.Matches) != 1 || len(second.Matches) != 1 || first.Matches[0].Height != 0 || second.Matches[0].Height != 1 {
			t.Fatal(first, second)
		}
		get(criteria+"&field=txid&snapshot="+first.Snapshot, 409)
	}
	// Switching from browse to exact cannot reuse a page even when all
	// values happen to match, and conversely.
	all := get(closed, 200)
	get(closed+exact+"&snapshot="+all.Snapshot, 409)
	raw := mainnetBlockOne(t)
	raw[76] ^= 1
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(raw[:80], 80)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	get(closed+"&offset=1&snapshot="+all.Snapshot, 409)
}
