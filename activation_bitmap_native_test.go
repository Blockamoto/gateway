package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBitmapNativeAndCoreRejectDistrictAndParcelHandoff(t *testing.T) {
	a := &app{dataDir: t.TempDir(), runtimeURL: "http://127.0.0.1:19078"}
	if err := writeRuntimeInfo(a.dataDir, a.runtimeURL); err != nil {
		t.Fatal(err)
	}
	info, err := readRuntimeInfo(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	request := func(action, address, token string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"action": action, "address": address, "version": appVersion})
		r := httptest.NewRequest("POST", a.runtimeURL+"/api/v1/native", strings.NewReader(string(body)))
		r.Header.Set("X-Gateway-Token", token)
		w := httptest.NewRecorder()
		a.handleNativeControl(w, r)
		return w
	}
	if w := request("validate", "0.792435.bitmap", "wrong"); w.Code != 403 {
		t.Fatal("native Bitmap request escaped its selected runtime token")
	}
	for _, resource := range []string{"0.bitmap", "792435.BITMAP", "0.792435.bitmap", "123.792435.BITMAP", "bitmap.gateway", "bitmap.", ".bitmap", "god://0.bitmap", "god://open.gateway/?address=0.792435.bitmap", "http://0.bitmap", "https://0.792435.bitmap/"} {
		if parsed, err := parseLocalResolverTarget(resource); err == nil || validGatewayHost(resource) {
			t.Fatalf("registered retired host %s: %+v", resource, parsed)
		}
		w := httptest.NewRecorder()
		a.handleLocalResolve(w, httptest.NewRequest("GET", "/api/v1/resolve?target="+url.QueryEscape(resource), nil))
		if w.Code != 400 {
			t.Fatalf("resolve %s: %d %s", resource, w.Code, w.Body.String())
		}
		if _, err := a.resolveSearchInputContext(context.Background(), resource); err == nil || !strings.Contains(err.Error(), "unrecognised query") {
			t.Fatalf("search %s: %v", resource, err)
		}
		if w := request("validate", resource, info.Token); w.Code != 200 || !strings.Contains(w.Body.String(), "\"valid\":false") {
			t.Fatalf("native validate %s: %d %s", resource, w.Code, w.Body.String())
		}
		if w := request("open", resource, info.Token); w.Code != 400 {
			t.Fatalf("native open %s: %d %s", resource, w.Code, w.Body.String())
		}
	}
	for _, invalid := range []string{"01.bitmap", "00.1.bitmap", "1.01.bitmap", "1.2.3.bitmap", "-1.bitmap", "+1.bitmap", "1e3.bitmap", "9007199254740992.bitmap", "0.9007199254740992.bitmap", "18446744073709551616.bitmap", "0.bitmap.evil", "0.bitmap/path", "0.bitmap?x=1", "what is 0.bitmap"} {
		w := request("validate", invalid, info.Token)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"valid":false`) {
			t.Fatalf("invalid Bitmap search was accepted: %s: %d %s", invalid, w.Code, w.Body.String())
		}
	}
	if len(a.activations) != 0 {
		t.Fatal("retired addresses created activations")
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, "indexes")); !os.IsNotExist(err) {
		t.Fatalf("retired address created an index: %v", err)
	}
}

func TestBitmapInscriptionBadgesAreNotExposed(t *testing.T) {
	rec := ordRecord{BitmapAddresses: []ordBitmapAddress{{Address: "0.bitmap"}}}
	body, err := json.Marshal(rec)
	if err != nil || strings.Contains(string(body), "bitmap") {
		t.Fatalf("inscription leaked a retired address: %s %v", body, err)
	}
}
