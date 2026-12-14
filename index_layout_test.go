package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The order endpoint projects only the current catalogue. The hierarchy and
// compatibility endpoints share a file and must retain older placements there.
func registeredIndexLayoutHandler(a *app) http.Handler {
	mux := http.NewServeMux()
	a.registerGatewayRoutes(mux)
	a.registerIndexRoutes(mux)
	return a.guardGateway(mux)
}

func checkLegacyOrderRoundTrip(t *testing.T, root string, old indexLayoutDocument, visible map[string][]string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"order": visible})
	if err != nil {
		t.Fatal(err)
	}
	w := indexInterfaceCall(registeredIndexLayoutHandler(&app{dataDir: root}), "POST", "/api/v1/index/layout", string(payload))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	// Verify the persisted document independently from the filtered response.
	saved, err := readStoredIndexLayout(context.Background(), root)
	if err != nil || saved.Revision != old.Revision+1 || !reflect.DeepEqual(saved.Order, old.Order) {
		t.Fatal("rewriting the known subset lost saved identities or order", saved, err)
	}
	w = indexInterfaceCall(registeredIndexLayoutHandler(&app{dataDir: root}), "GET", "/api/v1/index/layout", "")
	var view indexLayoutDocument
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &view) != nil ||
		view.Revision != saved.Revision || !reflect.DeepEqual(view.Order, visible) || view.Checksum != "" {
		t.Fatal("restart changed the public layout", w.Code, w.Body.String())
	}
}

func TestIndexLayoutProjectsSavedOrdinalsReadOnly(t *testing.T) {
	for _, schema := range []int{1, 2} {
		t.Run(fmt.Sprint(schema), func(t *testing.T) {
			ctx, root := context.Background(), t.TempDir()
			stored := indexLayoutDocument{Schema: schema, Revision: 11, Order: map[string][]string{
				"root":       {"group:blocks", "group:txio", "group:addresses", "inscriptions", "group:bitmap"},
				"group:txio": {"txio-values", "txio-sat-ranges", "txio-links", "utxo-state"},
			}}
			stored.Checksum = indexLayoutDigest(stored)
			if err := atomicWriteJSON(indexLayoutPath(root), stored); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(indexLayoutPath(root))
			if err != nil {
				t.Fatal(err)
			}
			view, err := readIndexLayout(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			projected := projectSavedOrdinalsLayout(stored.Order)
			if strings.Join(projected["root"], ",") != "group:blocks,group:txio,group:addresses,group:ordinals,group:bitmap" || strings.Join(projected["group:ordinals"], ",") != "txio-sat-ranges,inscriptions" || strings.Join(projected["group:txio"], ",") != "txio-values,txio-links,utxo-state" {
				t.Fatal("Ordinals projection changed saved identities/order", projected)
			}
			if view.Schema != 2 || view.Revision != 11 || !reflect.DeepEqual(view.Order, map[string][]string{"root": {"group:blocks"}}) {
				t.Fatal("inactive groups became available on the timeline", view)
			}
			after, err := os.ReadFile(indexLayoutPath(root))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("read projection rewrote saved layout", err)
			}
			normalized, err := normalizeIndexLayout(ctx, root, view.Order)
			if err != nil || !reflect.DeepEqual(normalized, view.Order) {
				t.Fatal("projected layout cannot be saved", normalized, err)
			}
			checkLegacyOrderRoundTrip(t, root, stored, view.Order)
			for _, wrong := range []map[string][]string{{"root": {"headers"}}, {"root": {"blocks"}}, {"root": {blockHeightIndex}}, {"group:blocks": {"group:blocks"}}} {
				if _, err := normalizeIndexLayout(ctx, root, wrong); err == nil {
					t.Fatal("new request accepted obsolete/foreign parent", wrong)
				}
			}
			for _, path := range []string{"run.json", "live.json", "job.json", "queue.json"} {
				if _, err := os.Stat(filepath.Join(root, "indexes", path)); !os.IsNotExist(err) {
					t.Fatal("layout touched execution state", path, err)
				}
			}
		})
	}
}

func TestIndexLayoutOrdinalsProjectionPreservesExplicitOrder(t *testing.T) {
	order := map[string][]string{
		"root":           {"inscriptions", "group:bitmap", "group:ordinals", "group:txio"},
		"group:ordinals": {"inscriptions", "txio-sat-ranges"},
		"group:txio":     {"txio-sat-ranges", "txio-links"},
	}
	before, _ := json.Marshal(order)
	view := projectSavedOrdinalsLayout(order)
	if strings.Join(view["root"], ",") != "group:bitmap,group:ordinals,group:txio" || strings.Join(view["group:ordinals"], ",") != "inscriptions,txio-sat-ranges" || strings.Join(view["group:txio"], ",") != "txio-links" {
		t.Fatal(view)
	}
	after, _ := json.Marshal(order)
	if !bytes.Equal(before, after) {
		t.Fatal("projection mutated input map")
	}
	satOnly := projectSavedOrdinalsLayout(map[string][]string{"root": {"group:addresses", "group:bitmap"}, "group:txio": {"txio-sat-ranges"}})
	if strings.Join(satOnly["root"], ",") != "group:addresses,group:ordinals,group:bitmap" || strings.Join(satOnly["group:ordinals"], ",") != "txio-sat-ranges" {
		t.Fatal(satOnly)
	}
	defaultRoot := projectSavedOrdinalsLayout(map[string][]string{"group:txio": {"txio-sat-ranges"}})
	if len(defaultRoot["root"]) != 0 || strings.Join(defaultRoot["group:ordinals"], ",") != "txio-sat-ranges" {
		t.Fatal("child-only saved order displaced the default root order", defaultRoot)
	}
}

func TestIndexLayoutPersistsAcrossPortsWithoutChangingIndexing(t *testing.T) {
	root := t.TempDir()
	request := func(a *app, port, method, body string) *httptest.ResponseRecorder {
		origin := "http://127.0.0.1:" + port
		r := httptest.NewRequest(method, origin+"/api/v1/index/layout", strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		registeredIndexLayoutHandler(a).ServeHTTP(w, r)
		return w
	}
	a := &app{dataDir: root}
	if w := request(a, "50101", "GET", ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := os.Stat(indexLayoutPath(root)); !os.IsNotExist(err) {
		t.Fatal("reading layout wrote a file")
	}
	want := map[string][]string{"root": {"group:blocks"}, "group:blocks": {blockHeightIndex, "blocks", "headers"}}
	w := request(a, "50101", "POST", `{"order":{"root":["group:blocks"],"group:blocks":["block-height","blocks","headers"]}}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	restarted := &app{dataDir: root}
	w = request(restarted, "50999", "GET", "")
	var got indexLayoutDocument
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Schema != 2 || got.Revision != 1 || !reflect.DeepEqual(got.Order, want) {
		t.Fatal(w.Code, w.Body.String())
	}
	if got.Checksum != "" {
		t.Fatal("internal file checksum leaked into public layout DTO")
	}
	for _, path := range []string{"run.json", "live.json", "job.json", "queue.json"} {
		if _, err := os.Stat(filepath.Join(root, "indexes", path)); !os.IsNotExist(err) {
			t.Fatal("layout changed indexing state:", path)
		}
	}
	w = request(restarted, "50999", "POST", `{"order":{"root":["headers"]}}`)
	if w.Code != 400 {
		t.Fatal("reparent accepted", w.Code, w.Body.String())
	}
	w = request(restarted, "50999", "GET", "")
	var afterReject indexLayoutDocument
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &afterReject) != nil || !reflect.DeepEqual(afterReject, got) {
		t.Fatal("invalid layout overwrote saved order", w.Code, w.Body.String())
	}
	w = request(restarted, "50999", "POST", `{"order":{"root":["group:ordinals","group:bitmap","group:txio","group:blocks"],"group:bitmap":["bitmap-districts"],"group:blocks":["unknown-old-track","headers","headers","blocks"]}}`)
	var filtered indexLayoutDocument
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &filtered) != nil || filtered.Revision != 2 ||
		!reflect.DeepEqual(filtered.Order, map[string][]string{"root": {"group:blocks"}, "group:blocks": {"headers", "blocks"}}) {
		t.Fatal("stale/duplicate identities not filtered", w.Code, w.Body.String())
	}
	stored, err := readStoredIndexLayout(context.Background(), root)
	if err != nil || !reflect.DeepEqual(stored.Order, filtered.Order) {
		t.Fatal("request-only unknown tracks were persisted", stored, err)
	}
}

func TestIndexLayoutRetainsSavedParcelOrderWithoutExposingInactiveTracks(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	district := bitmapTestCreateProfile(t, root, "Custom District", 1, true)
	instances, err := bitmapProfileInstances(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var parcel, chain string
	for _, i := range instances {
		if i.DistrictInstance == district.ID {
			if i.Kind == "parcel" {
				parcel = i.ID
			} else if i.Kind == "chain" {
				chain = i.ID
			}
		}
	}
	if parcel == "" || chain == "" {
		t.Fatal("missing linked fixtures")
	}
	legacy := indexLayoutDocument{Schema: 1, Revision: 7, Order: map[string][]string{
		"root":                      {"group:bitmap", "group:txio"},
		"group:bitmap":              {parcel, "bitmap-parcels", district.ID, "bitmap-districts"},
		"district:" + district.ID:   {chain},
		"district:bitmap-districts": {"bitmap-chain"},
	}}
	legacy.Checksum = indexLayoutDigest(legacy)
	if err = atomicWriteJSON(indexLayoutPath(root), legacy); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(indexLayoutPath(root))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readIndexLayout(ctx, root)
	if err != nil || got.Schema != 2 || got.Revision != 7 {
		t.Fatal(got, err)
	}
	if !reflect.DeepEqual(got.Order, map[string][]string{"root": {}}) {
		t.Fatal("inactive District or Parcel tracks appeared in the public order", got.Order)
	}
	after, err := os.ReadFile(indexLayoutPath(root))
	if err != nil || string(before) != string(after) {
		t.Fatal("reading migration rewrote saved layout", err)
	}
	if _, err = normalizeIndexLayout(ctx, root, map[string][]string{"district:bitmap-districts": {parcel}}); err == nil {
		t.Fatal("Parcel moved to a different District")
	}
	if filtered, err := normalizeIndexLayout(ctx, root, map[string][]string{"group:bitmap": {parcel}}); err != nil || len(filtered) != 0 {
		t.Fatal("new layout exposed an inactive parcel", filtered, err)
	}
	checkLegacyOrderRoundTrip(t, root, legacy, got.Order)
}

func TestIndexLayoutAndHierarchyRejectDamagedSharedFile(t *testing.T) {
	root := t.TempDir()
	stored := indexLayoutDocument{
		Schema: 3, Revision: 8,
		Order:     map[string][]string{"root": {"group:blocks"}},
		Hierarchy: []indexPresentationNode{{ID: "track-a", Kind: "track", Name: "Headers", Index: "headers"}},
	}
	stored.Checksum = indexLayoutDigest(stored)
	stored.Hierarchy[0].Name = "Changed after checksum"
	if err := atomicWriteJSON(indexLayoutPath(root), stored); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(indexLayoutPath(root))
	if err != nil {
		t.Fatal(err)
	}
	handler := registeredIndexLayoutHandler(&app{dataDir: root})
	for _, tc := range []struct{ path, body string }{
		{"/api/v1/index/layout", `{"order":{"root":["group:blocks"]}}`},
		{"/api/v1/index/layout/hierarchy", `{"expected_revision":8,"nodes":[]}`},
	} {
		for _, method := range []string{"GET", "POST"} {
			body := ""
			if method == "POST" {
				body = tc.body
			}
			w := indexInterfaceCall(handler, method, tc.path, body)
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "damaged") {
				t.Fatalf("%s %s returned %d %s", method, tc.path, w.Code, w.Body.String())
			}
			after, err := os.ReadFile(indexLayoutPath(root))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("damaged layout was overwritten", method, tc.path, err)
			}
		}
	}
}

func TestIndexLayoutRejectsForeignOriginAndNonJSON(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	for _, tc := range []struct {
		origin, content, body string
		want                  int
	}{
		{"https://untrusted.invalid", "application/json", `{"order":{}}`, 403},
		{"http://127.0.0.1:5000", "text/plain", `{"order":{}}`, 400},
		{"http://127.0.0.1:5000", "application/json", `{"order":{},"unexpected":true}`, 400},
		{"http://127.0.0.1:5000", "application/json", `{"order":{}} {}`, 400},
	} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:5000/api/v1/index/layout", strings.NewReader(tc.body))
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.content)
		w := httptest.NewRecorder()
		a.handleIndexLayout(w, r)
		if w.Code != tc.want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if _, err := os.Stat(indexLayoutPath(a.dataDir)); !os.IsNotExist(err) {
		t.Fatal("rejected requests created layout state")
	}
}

func TestIndexLayoutKeepsRetiredTransactionIndexesReadOnly(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	stored := indexLayoutDocument{Schema: 2, Revision: 4, Order: map[string][]string{
		"root":       {"inscriptions", "tx-locator", "utxo-state", "group:txio", "group:blocks"},
		"group:txio": {"txio-scripts", "txio-links", "txio-values", "txio-sat-ranges"},
	}}
	stored.Checksum = indexLayoutDigest(stored)
	if err := atomicWriteJSON(indexLayoutPath(root), stored); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(indexLayoutPath(root))
	if err != nil {
		t.Fatal(err)
	}
	view, err := readIndexLayout(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(view.Order, map[string][]string{"root": {"group:blocks"}}) || view.Revision != 4 {
		t.Fatal("retired transaction indexes changed the visible block order", view)
	}
	after, err := os.ReadFile(indexLayoutPath(root))
	if err != nil || string(after) != string(before) {
		t.Fatal("read migration wrote saved layout", err)
	}
	if filtered, err := normalizeIndexLayout(ctx, root, map[string][]string{"root": {"tx-locator"}}); err != nil || len(filtered["root"]) != 0 {
		t.Fatal("new layout exposed a standalone Transaction Index", filtered, err)
	}
	checkLegacyOrderRoundTrip(t, root, stored, view.Order)
	for _, path := range []string{"run.json", "live.json", "job.json"} {
		if _, err := os.Stat(filepath.Join(root, "indexes", path)); !os.IsNotExist(err) {
			t.Fatal("layout migration touched indexing state", path, err)
		}
	}
}

func TestIndexLayoutPreservesSavedNestedParcelsWhenBitmapIsUnavailable(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	stored := indexLayoutDocument{Schema: 2, Revision: 4, Order: map[string][]string{"group:bitmap": {bitmapCanonicalV1DistrictID}, "district:" + bitmapCanonicalV1DistrictID: {bitmapCanonicalV1ParcelID}}}
	stored.Checksum = indexLayoutDigest(stored)
	if err := atomicWriteJSON(indexLayoutPath(root), stored); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(indexLayoutPath(root))
	if err != nil {
		t.Fatal(err)
	}
	view, err := readIndexLayout(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Order) != 0 || view.Revision != 4 {
		t.Fatal(view)
	}
	after, err := os.ReadFile(indexLayoutPath(root))
	if err != nil || string(after) != string(before) {
		t.Fatal("read-only layout migration changed saved file", err)
	}
	if filtered, err := normalizeIndexLayout(ctx, root, map[string][]string{"group:bitmap": {bitmapCanonicalDistrictID, bitmapCanonicalParcelID}}); err != nil || len(filtered) != 0 {
		t.Fatal("current Bitmap identities appeared in a source-only layout", filtered, err)
	}
	checkLegacyOrderRoundTrip(t, root, stored, view.Order)
}
