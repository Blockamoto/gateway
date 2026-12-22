package main

import (
	"./internal/fieldhost"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The calculation page is an application-owned STA with a temporary WebView2
// profile. It has no access to the desktop session, general management
// endpoints, arbitrary files, or HTTP outside this short-lived listener.
// Every user-supplied JS function still runs in the stock, networkless
// QuickJS worker. Only the fixed, embedded orchestration page talks to Go.
type fieldRuntime struct {
	mu      sync.Mutex
	server  *http.Server
	host    string
	nonce   string
	cancel  context.CancelFunc
	done    chan struct{}
	service *tableSegments
	pin     tableStorePin
	tracks  []fieldRunTrack
	plans   map[string]string
	last    time.Time
	err     error
	updates map[string]fieldCompute
}
type fieldCompute struct {
	Proof   string `json:"proof,omitempty"`
	ID      string `json:"id"`
	State   string `json:"state"`
	Through int64  `json:"through"`
	Target  int64  `json:"target"`
	Message string `json:"message"`
}

var fieldScripts = []string{"table-expressions", "table-derived", "table-runs", "table-inputs", "table-continuous", "table-calculations", "table-segments", "table-export", "table-index-definitions", "table-sources", "table-track-live", "table-field-stream", "table-child-tracks", "table-track-jobs", "bitcoin-sheet", "table-background"}

func (f *fieldRunner) startRuntime(ctx context.Context) *fieldRuntime {
	if len(f.view.books) == 0 {
		return nil
	}
	rt := &fieldRuntime{pin: f.pin, service: f.service, plans: f.view.books, nonce: randomRequestID() + randomRequestID(), last: time.Now(), updates: map[string]fieldCompute{}}
	for _, t := range f.view.Tracks {
		if t.Formula != "" {
			rt.tracks = append(rt.tracks, t.fieldRunTrack)
		}
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		rt.err = fmt.Errorf("could not open the local Table worker: %w", err)
		return rt
	}
	child, cancel := context.WithCancel(ctx)
	rt.host = l.Addr().String()
	rt.done = make(chan struct{})
	rt.cancel = cancel
	rt.server = &http.Server{Handler: rt, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 95 * time.Second, WriteTimeout: 110 * time.Second, IdleTimeout: 10 * time.Second,
		MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return child }}
	go func() {
		if e := rt.server.Serve(l); e != nil && !errors.Is(e, http.ErrServerClosed) {
			rt.fail(e)
			cancel()
		}
	}()
	go func() {
		defer close(rt.done)
		e := fieldhost.Run(child, "http://"+rt.host+"/#"+rt.nonce)
		if e != nil {
			rt.fail(e)
		} else if child.Err() == nil {
			rt.fail(errors.New("the private calculation runtime exited. Review the field"))
		}
	}()
	return rt
}
func (rt *fieldRuntime) fail(e error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.err == nil {
		rt.err = e
	}
}
func (rt *fieldRuntime) close() {
	if rt == nil || rt.cancel == nil {
		return
	}
	rt.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if rt.server.Shutdown(ctx) != nil {
		_ = rt.server.Close()
	}
	<-rt.done
}
func (rt *fieldRuntime) progress(t *fieldRunProgress, tip int64) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if t.State == "error" {
		return
	}
	if rt.err == nil && time.Since(rt.last) > 90*time.Second {
		rt.err = errors.New("the private Table worker stopped responding. Check saved progress and review the field")
	}
	if rt.err != nil {
		t.State, t.Message = "error", rt.err.Error()
		return
	}
	t.Target = t.To
	if t.Follow {
		t.Target = max(t.To, tip)
	}
	t.First = t.From
	if t.Keep > 0 {
		t.First = max(t.First, t.Target-int64(t.Keep)+1)
	}
	u, ok := rt.updates[t.ID]
	if !ok {
		t.Through = t.First - 1
		t.State = "indexing"
		t.Message = "Checking saved Table calculations…"
		return
	}
	if u.Through > t.Target || u.Target > t.Target || u.Through > u.Target {
		// The header tip can advance during the poll. A newer status waits
		// for our own verified header snapshot, never the other way round.
		t.State = "indexing"
		t.Message = "Confirming the latest header…"
		return
	}
	t.Through = max(t.First-1, u.Through)
	t.Proof = u.Proof
	t.Message = u.Message
	t.State = u.State
	if t.State == "following" || t.State == "complete" {
		if t.Through != t.Target {
			t.State = "indexing"
		} else if t.Follow {
			t.State = "following"
		} else {
			t.State = "complete"
		}
	}
}
func (rt *fieldRuntime) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Host != rt.host || !safeLocalRequest(r) || r.Context().Err() != nil {
		http.Error(w, "private runtime", 403)
		return
	}
	path := r.URL.Path
	s := rt.service
	if r.Method == "GET" && path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; worker-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
		fmt.Fprint(w, "<!doctype html><meta charset=utf-8><title>Gateway Table</title>")
		for _, name := range fieldScripts {
			fmt.Fprintf(w, "<script src=\"/shell/%s.js\"></script>", name)
		}
		return
	}
	if r.Method == "GET" && strings.HasPrefix(path, "/shell/") {
		if path == "/shell/table-background.js" {
			code, err := gatewayShell.ReadFile("ui/shell/table-background.js")
			if err != nil {
				http.Error(w, "worker missing", 500)
				return
			}
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			_, _ = w.Write(code)
			return
		}
		for _, name := range append(fieldScripts[:len(fieldScripts):len(fieldScripts)], "table-worker", "table-runtime", "table-state", "table-scan") {
			if path == "/shell/"+name+".js" {
				s.app.handleShellAsset(w, r)
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	if !localTableRequest(r) || r.Header.Get("X-Table-Session") != rt.nonce {
		http.Error(w, "private runtime", 403)
		return
	}
	gatewayIndexFolderMu.RLock()
	e := rt.pin.check()
	gatewayIndexFolderMu.RUnlock()
	if e != nil {
		jsonError(w, 409, e)
		return
	}
	if path == "/request" && r.Method == "GET" {
		writeJSON(w, map[string]any{"tracks": rt.tracks, "books": rt.plans})
		return
	}
	if path == "/tick" && r.Method == "POST" {
		var p struct {
			Rows  []fieldCompute `json:"rows"`
			Error string         `json:"error"`
		}
		if !boundedIndexRequestBody(w, r, &p, 256<<10) {
			return
		}
		if len(p.Rows) > fieldRunLimit || len(p.Error) > 2048 {
			http.Error(w, "invalid progress", 400)
			return
		}
		rt.mu.Lock()
		rt.last = time.Now()
		if p.Error != "" {
			rt.err = errors.New(p.Error)
		}
		for _, row := range p.Rows {
			if len(row.Message) > 2048 || len(row.ID) > 2048 || row.Through < -1 || (row.Proof != "" && !recipeStoreHashValid(row.Proof)) {
				continue
			}
			switch row.State {
			case "indexing", "waiting", "following", "complete", "error":
				rt.updates[row.ID] = row
			}
		}
		rt.mu.Unlock()
		s.app.headerChainMu.RLock()
		v, err := s.app.openBlockHashesLocked()
		if err != nil {
			s.app.headerChainMu.RUnlock()
			jsonError(w, 409, err)
			return
		}
		tip := v.headerCount - 1
		end, err := v.at(tip)
		v.close()
		s.app.headerChainMu.RUnlock()
		if err != nil || !end.LocalHeader {
			http.Error(w, "check headers", 409)
			return
		}
		writeJSON(w, map[string]any{"height": tip, "hash": end.HashDisplay, "raw": s.app.rawRange.snapshot()})
		return
	}
	// Grant only the normal Table readers and writers needed by the shipped
	// calculation planner. Untrusted functions have neither fetch nor DOM access.
	r = r.WithContext(context.WithValue(r.Context(), fieldWorkKey{}, fieldWorkBoundary{pin: rt.pin, deadline: time.Now().Add(900 * time.Millisecond)}))
	switch path {
	case "/api/v1/table/blocks":
		if r.Method == "GET" {
			s.app.handleTableBlocks(w, r)
			return
		}
	case "/api/v1/table/bitcoin-fields":
		if r.Method == "GET" {
			s.app.handleBitcoinFields(w, r)
			return
		}
	case tableRunsRoute, tableLiveRunsRoute:
		s.handleRuns(w, r)
		return
	case tableSegmentsRoute, tableLiveRoute:
		s.handle(w, r)
		return
	case tableFieldPointRoute:
		s.handleFieldPoint(w, r)
		return
	case tableSecondaryRoute:
		s.handleSecondary(w, r)
		return
	case tableInputsRoute:
		s.handleInputs(w, r)
		return
	case tableSpaceRoute:
		s.handleTableSpace(w, r)
		return
	}
	http.NotFound(w, r)
}
