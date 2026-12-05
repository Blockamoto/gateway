package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"

	"sync/atomic"
	"testing"
)

func TestPeerChartProvider(t *testing.T) {
	var calls int32
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Method string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Method != "getpeerinfo" {
			t.Errorf("unexpected RPC: %q %v", q.Method, err)
		}
		atomic.AddInt32(&calls, 1)
		w.Write([]byte(`{"result":[{"addr":"127.0.0.1:8333","bytesrecv":42}],"error":null}`))
	}))
	defer rpc.Close()
	for _, tc := range []struct {
		name                        string
		rpcOff, filesOff, onboarded bool
		want                        string
		wantRPC, offline            bool
	}{
		{"gateway", true, true, true, "gateway", false, false},
		{"skip setup", false, false, false, "gateway", false, false},
		{"core files", true, false, true, "gateway", false, false},
		{"core files offline", true, false, true, "gateway", false, true},
		{"core RPC", false, true, true, "core", true, false},
		{"core both", false, false, true, "core", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := appSettings{NetworkDisabled: tc.offline, Onboarded: tc.onboarded, CoreDisabled: tc.rpcOff, CoreMountDisabled: tc.filesOff, BitcoinDataDir: t.TempDir(), RPCPort: rpc.Listener.Addr().(*net.TCPAddr).Port, RPCAuthMode: "userpass", RPCUser: "test", RPCPassword: "test"}
			a := &app{settings: s}
			before := atomic.LoadInt32(&calls)
			w := httptest.NewRecorder()
			a.handlePeers(w, httptest.NewRequest("GET", "/api/v1/peers?core=1", nil))
			var got struct {
				Offline  bool             `json:"peer_network_disabled"`
				Provider string           `json:"peer_provider"`
				Peers    []map[string]any `json:"core_peers"`
				Err      string           `json:"core_error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Provider != tc.want || (atomic.LoadInt32(&calls) > before) != tc.wantRPC || (len(got.Peers) == 1) != tc.wantRPC || got.Err != "" || got.Offline != tc.offline {
				t.Fatalf("unexpected peer response %+v", got)
			}
		})
	}
}
func TestSwitchPeerProvider(t *testing.T) {
	for _, tc := range []struct {
		name, response   string
		offline, success bool
	}{
		{"RPC unavailable", `{"error":{"code":-28,"message":"Starting up"}}`, false, false},
		{"invalid response", `{"result":null}`, false, false},
		{"no peers yet", `{"result":[]}`, false, true},
		{"preserve offline", `{"result":[{"addr":"127.0.0.1:8333"}]}`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var calls int32
			rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct{ Method string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Method != "getpeerinfo" {
					t.Errorf("unexpected request %v: %v", payload, err)
				}
				atomic.AddInt32(&calls, 1)
				w.Write([]byte(tc.response))
			}))
			defer rpc.Close()
			previous := appSettings{Onboarded: true, CoreDisabled: true, CoreMountDisabled: false, PrepareMountedFiles: true, NetworkDisabled: tc.offline, BitcoinDataDir: dir, BitcoinPeers: []string{"127.0.0.1:1234"}, RPCPort: rpc.Listener.Addr().(*net.TCPAddr).Port, RPCAuthMode: "userpass", RPCUser: "test", RPCPassword: "test"}
			a := &app{dataDir: dir, settings: previous}
			if err := a.saveSettings(previous); err != nil {
				t.Fatal(err)
			}
			read := func() []byte {
				b, e := os.ReadFile(a.settingsPath())
				if e != nil {
					t.Fatal(e)
				}
				return b
			}
			initial := read()
			action := func(name string) int {
				w := httptest.NewRecorder()
				a.handlePeers(w, httptest.NewRequest("POST", "/api/v1/peers", bytes.NewBufferString(`{"action":"`+name+`"}`)))
				return w.Code
			}
			status := action("use-core")
			if atomic.LoadInt32(&calls) != 1 {
				t.Fatal("switch did not probe Core exactly once")
			}
			if !tc.success {
				if status != http.StatusBadGateway || !reflect.DeepEqual(a.settings, previous) || !bytes.Equal(read(), initial) {
					t.Fatal("failed probe modified settings or returned the wrong status")
				}
				return
			}
			expected := previous
			expected.CoreDisabled = false
			expected.NetworkDisabled = true
			expected.NetworkDisabledByCore = !tc.offline
			var disk appSettings
			if status != http.StatusOK || !reflect.DeepEqual(a.settings, expected) || json.Unmarshal(read(), &disk) != nil || disk.CoreDisabled || !disk.NetworkDisabled || disk.NetworkDisabledByCore != expected.NetworkDisabledByCore {
				t.Fatal("Core settings were not committed correctly")
			}
			if action("use-gateway") != http.StatusOK || !reflect.DeepEqual(a.settings, previous) || !bytes.Equal(read(), initial) || atomic.LoadInt32(&calls) != 1 {
				t.Fatal("Gateway did not restore the original connection preferences")
			}
		})
	}
}
