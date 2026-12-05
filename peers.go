package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"time"
)

type livePeerView struct {
	Gateway         bool      `json:"gateway"`
	BOD             bool      `json:"bod"`
	Services        uint64    `json:"services"`
	ProtocolVersion int32     `json:"protocol_version"`
	Source          string    `json:"discovery_source"`
	Owner           string    `json:"owner"`
	Role            string    `json:"role"`
	ID              string    `json:"id"`
	Address         string    `json:"address"`
	Direction       string    `json:"direction"`
	State           string    `json:"state"`
	Protocols       []string  `json:"protocols"`
	Connected       time.Time `json:"connected"`
	Messages        uint64    `json:"messages"`
	conn            net.Conn
}

func (s *overlayServer) observeConn(c net.Conn, state string, protocol string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		s.live = map[string]*livePeerView{}
	}
	id := c.RemoteAddr().String()
	p, ok := s.live[id]
	if !ok {
		p = &livePeerView{ID: id, Address: id, Direction: "inbound", Source: "incoming_connection", Owner: "Gateway", Role: "inbound", Connected: time.Now(), conn: c}
		s.live[id] = p
	}
	p.State = state
	p.Messages++
	if protocol != "" {
		found := false
		for _, x := range p.Protocols {
			if x == protocol {
				found = true
			}
		}
		if !found {
			p.Protocols = append(p.Protocols, protocol)
		}
	}
}
func (s *overlayServer) forgetConn(c net.Conn) {
	s.mu.Lock()
	delete(s.live, c.RemoteAddr().String())
	s.mu.Unlock()
}
func corePeerList(ctx context.Context, s appSettings) ([]map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := newCoreRPC(s)
	if err != nil {
		return nil, err
	}
	var peers []map[string]any
	if err = c.callContext(ctx, "getpeerinfo", nil, &peers); err != nil {
		return nil, err
	}
	if peers == nil {
		return nil, fmt.Errorf("Bitcoin Core did not return a peer list")
	}
	return peers, nil
}

// Verify a candidate without interrupting the active connection. The probe
// runs outside the settings lock, so reject a stale result before persisting.
func (a *app) switchPeerProvider(ctx context.Context, core bool) (int, error) {
	a.settingsMu.RLock()
	previous := a.settings
	a.settingsMu.RUnlock()
	next := previous
	next.CoreDisabled = !core
	offline := previous.NetworkDisabled && !previous.NetworkDisabledByCore
	next.NetworkDisabled = core || offline
	next.NetworkDisabledByCore = core && !offline
	if core {
		if _, err := corePeerList(ctx, next); err != nil {
			return http.StatusBadGateway, fmt.Errorf("Bitcoin Core RPC could not provide its peer list. Check that Core is running and its RPC settings are correct. The current connection is unchanged.")
		}
	}
	a.settingsMu.Lock()
	if !reflect.DeepEqual(a.settings, previous) {
		a.settingsMu.Unlock()
		return http.StatusConflict, fmt.Errorf("Connection settings changed. Retry with the new settings.")
	}
	if err := ctx.Err(); err != nil {
		a.settingsMu.Unlock()
		return http.StatusRequestTimeout, err
	}
	if reflect.DeepEqual(next, previous) {
		a.settingsMu.Unlock()
		return http.StatusOK, nil
	}
	if err := a.saveSettings(next); err != nil {
		a.settingsMu.Unlock()
		return http.StatusInternalServerError, fmt.Errorf("Could not save the peer provider. The current connection is unchanged.")
	}
	a.settings = next
	a.settingsMu.Unlock()
	a.applyPeerNetworkSettings()
	return http.StatusOK, nil
}

func (a *app) handlePeers(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var q struct {
			Action  string `json:"action"`
			Address string `json:"address"`
		}
		if !satlineBody(w, r, &q) {
			return
		}
		switch q.Action {
		case "use-core", "use-gateway":
			if status, err := a.switchPeerProvider(r.Context(), q.Action == "use-core"); err != nil {
				jsonError(w, status, err)
				return
			}
		case "refresh", "retry":
			if a.network != nil {
				a.network.retry()
			}
			a.refreshPeersAsync()
		case "add":
			if !releaseHTTPFeature(w, "gateway-peerhood") {
				return
			}
			if e := a.setGatewayBootstrapPeers([]string{q.Address}, true); e != nil {
				jsonError(w, 400, e)
				return
			}
			a.peerMu.Lock()
			a.peerScanAt = time.Time{}
			a.peerMu.Unlock()
			a.refreshPeersAsync()
		case "disconnect":
			if a.network != nil && a.network.disconnect(q.Address) {
				break
			}
			if a.source == nil {
				jsonError(w, 404, fmt.Errorf("connection not found"))
				return
			}
			a.source.mu.Lock()
			p, ok := a.source.live[q.Address]
			if ok && p.conn != nil {
				p.conn.Close()
			}
			a.source.mu.Unlock()
			if !ok {
				jsonError(w, 404, fmt.Errorf("this connection is not owned by Gateway; Core peers are read-only here"))
				return
			}
		default:
			jsonError(w, 400, fmt.Errorf("unsupported peer operation"))
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	live := []livePeerView{}
	if a.source != nil {
		a.source.mu.Lock()
		for _, p := range a.source.live {
			v := *p
			v.Protocols = append([]string(nil), p.Protocols...)
			live = append(live, v)
		}
		a.source.mu.Unlock()
	}
	discovered := a.cachedOverlayPeers()
	a.settingsMu.RLock()
	s := a.settings
	a.settingsMu.RUnlock()
	var corePeers []map[string]any
	var coreErr string
	// Local block files never supply live peers. Before setup, Core
	// capabilities are enabled for detection only. Never change provider
	// just because an RPC request fails.
	provider := "gateway"
	if !s.CoreDisabled && (s.Onboarded || s.NetworkDisabled || s.CoreMountDisabled || s.PrepareMountedFiles) {
		provider = "core"
	}
	if provider == "core" && r.URL.Query().Get("core") == "1" {
		var e error
		corePeers, e = corePeerList(r.Context(), s)
		if e != nil {
			coreErr = e.Error()
		}
	}
	network := map[string]any{"connections": []networkPeerView{}, "recent": []networkPeerView{}, "connected": 0}
	if a.network != nil {
		network = a.network.snapshot()
	}
	rows := []any{}
	managed := make(map[string]bool)
	if outbound, ok := network["connections"].([]networkPeerView); ok {
		for _, p := range outbound {
			rows = append(rows, p)
			managed[p.Address] = true
		}
	}
	for _, p := range live {
		if !managed[p.Address] {
			rows = append(rows, p)
		}
	}
	var listener any
	if a.source != nil {
		listener = a.source.bitcoinServingStatus()
	}
	writeJSON(w, map[string]any{"peer_provider": provider, "peer_network_disabled": s.NetworkDisabled, "connections": rows, "network": network, "discovered": discovered, "core_peers": corePeers, "core_error": coreErr, "header_connection": a.getStatus().HeaderSource, "listener": listener, "protocols": []gatewayProtocolSupport{}, "gateway_locked": true, "gateway_lock_reason": releaseLockReason("gateway-peerhood"), "note": "Bitcoin peers supply headers and requested blocks. Core peers are shown separately. Gateway peerhood is locked in this testing build."})
}
