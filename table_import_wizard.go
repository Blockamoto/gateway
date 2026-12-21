package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed ui/import079/index.html ui/import079/wizard.css ui/import079/wizard.js
var import079UI embed.FS

// The optional standalone Windows executable starts the same migration
// command on double-click. Its only default entry point is the review UI.
var import079Entry = "client"

type import079Status struct {
	Source      string            `json:"source,omitempty"`
	Destination string            `json:"destination,omitempty"`
	Active      bool              `json:"active"`
	Action      string            `json:"action"`
	Progress    import079Progress `json:"progress"`
	Result      *import079Report  `json:"result,omitempty"`
	Error       string            `json:"error,omitempty"`
}
type import079Session struct {
	mu                        sync.Mutex
	ctx                       context.Context
	exit                      context.CancelFunc
	cancel                    context.CancelFunc
	host, token               string
	state                     import079Status
	current, review, opened   import079Request
	last                      time.Time
	choosing, manual, closing bool
}

func import079Wizard(ctx context.Context, args []string) error {
	if len(args) > 0 {
		args = args[1:]
	}
	opts := flag.NewFlagSet("table-import wizard", flag.ContinueOnError)
	manual := opts.Bool("no-open", false, "Show the private local link without opening it automatically")
	if e := opts.Parse(args); e != nil {
		return e
	}
	if opts.NArg() != 0 {
		return fmt.Errorf("open the migrator without paths. Use Inspect to review a source")
	}
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return e
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer ln.Close()
	ctx, end := context.WithCancel(ctx)
	defer end()
	session := &import079Session{ctx: ctx, exit: end, host: ln.Addr().String(), token: hex.EncodeToString(b), last: time.Now(), manual: *manual}
	srv := &http.Server{Handler: session, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(ln) }()
	url := "http://" + session.host + "/#" + session.token
	if *manual {
		fmt.Println(url)
	} else if e = openBrowser(url); e != nil {
		srv.Close()
		return e
	}
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			srv.Close()
			// Do not exit the process while a writer is syncing a completed chunk.
			for {
				session.mu.Lock()
				busy := session.state.Active
				session.mu.Unlock()
				if !busy {
					return nil
				}
				time.Sleep(80 * time.Millisecond)
			}
		case e = <-serverErr:
			if e == http.ErrServerClosed {
				return nil
			}
			return e
		case <-timer.C:
			session.mu.Lock()
			idle := !session.state.Active && !session.choosing && time.Since(session.last) > 15*time.Minute
			session.mu.Unlock()
			if idle {
				end()
			}
		}
	}
}
func (s *import079Session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; object-src 'none'")
	address, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil || !net.ParseIP(address).IsLoopback() || r.Host != s.host || r.URL.RawQuery != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
		http.Error(w, "local access required", 403)
		return
	}
	if r.Method == http.MethodGet {
		name, kind := "", ""
		switch r.URL.Path {
		case "/":
			name = "index.html"
			kind = "text/html"
		case "/wizard.js":
			name = "wizard.js"
			kind = "text/javascript"
		case "/wizard.css":
			name = "wizard.css"
			kind = "text/css"
		default:
			http.NotFound(w, r)
			return
		}
		data, e := import079UI.ReadFile("ui/import079/" + name)
		if e != nil {
			http.Error(w, "missing interface", 500)
			return
		}
		w.Header().Set("Content-Type", kind+"; charset=utf-8")
		w.Write(data)
		return
	}
	if r.URL.Path != "/session" || r.Method != http.MethodPost || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != "http://"+s.host || len(r.Header.Values("X-Gateway-Import")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Import")), []byte(s.token)) != 1 {
		http.Error(w, "reopen the private migrator window", 403)
		return
	}
	kind, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || kind != "application/json" {
		http.Error(w, "use JSON", 415)
		return
	}
	var req import079Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid action", 400)
		return
	}
	out, e := s.command(req)
	if e != nil {
		jsonError(w, 409, e)
		return
	}
	writeJSON(w, out)
}
func (s *import079Session) command(r import079Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = time.Now()
	if s.closing || s.ctx.Err() != nil {
		return nil, errors.New("the migration session has ended")
	}
	if r.Action == "status" {
		return s.state, nil
	}
	if r.Action == "cancel" {
		if s.cancel != nil {
			s.cancel()
		}
		return s.state, nil
	}
	if s.state.Active || s.choosing {
		return nil, errors.New("a job or folder selection is still active")
	}
	switch r.Action {
	case "quit":
		s.closing = true
		time.AfterFunc(250*time.Millisecond, s.exit)
		return s.state, nil
	case "select-source", "select-parent", "select-existing":
		s.choosing = true
		s.mu.Unlock()
		prompt := "Choose the stopped Gateway 0.7.9 data folder"
		if r.Action == "select-parent" {
			prompt = "Choose a parent folder for the new Table copy"
		}
		if r.Action == "select-existing" {
			prompt = "Choose the import folder containing Table import.json"
		}
		p, e := pickSetupFolder(prompt)
		s.mu.Lock()
		s.choosing = false
		if e != nil {
			return nil, e
		}
		if r.Action == "select-parent" && p != "" {
			p = filepath.Join(p, "Gateway Table Import")
		}
		return map[string]any{"path": p}, nil
	case "open":
		if s.opened.Destination == "" || s.opened.Expected != r.Expected || s.opened.Destination != r.Destination || s.opened.Source != r.Source {
			return nil, errors.New("compare this finished copy before opening it")
		}
		dir := filepath.Join(s.opened.Destination, import079Folder)
		if _, e := import079Path(dir); e != nil {
			return nil, e
		}
		if err := import079Quiet(dir); err != nil {
			return nil, errors.New("the converted profile may already be open")
		}
		var settings appSettings
		if e := import079JSON(filepath.Join(dir, "settings.json"), 1<<20, &settings); e != nil || !settings.NetworkDisabled || !settings.CoreDisabled || !settings.CoreMountDisabled || settings.ServeData || settings.ServeGatewayData ||
			!settings.HeadersPaused || settings.ShareCore || settings.ShareCache || settings.LANDiscovery || settings.ArchiveDir != "" || settings.BitcoinDataDir != "" || settings.BitcoinBlocksDir != "" || import079Absent(indexChoiceFile(dir)) != nil {
			return nil, errors.New("the copy no longer has its original offline settings. Open it directly in Gateway")
		}
		exe, e := os.Executable()
		if e != nil {
			return nil, e
		}
		args := []string{"-data", dir, "-gateway-listen", "127.0.0.1:0"}
		if s.manual {
			args = append(args, "-no-open", "-no-tray")
		}
		child := exec.Command(exe, args...)
		hideUpdateHelper(child)
		if e = child.Start(); e != nil {
			return nil, e
		}
		s.opened = import079Request{}
		go child.Wait()
		return map[string]any{"opened": true, "pid": child.Process.Pid}, nil
	case "inspect":
		s.review = import079Request{}
		s.opened = import079Request{}
	case "stage", "resume", "verify":
		if strings.TrimSpace(r.Destination) == "" || r.Source != s.review.Source || r.Destination != s.review.Destination || r.Expected == "" || r.Expected != s.review.Expected {
			return nil, errors.New("inspect these exact folders before proceeding")
		}
		s.opened = import079Request{}
	default:
		return nil, errors.New("unknown local request")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	s.current = r
	s.state = import079Status{Source: r.Source, Destination: r.Destination, Active: true, Action: r.Action, Progress: import079Progress{Step: "Review local folders", Total: -1}}
	go func() {
		defer cancel()
		report, err := import079Run(ctx, r, func(p import079Progress) { s.mu.Lock(); s.state.Progress = p; s.mu.Unlock() })
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel = nil
		s.state.Active = false
		s.last = time.Now()
		if err != nil {
			s.state.Error = err.Error()
			if errors.Is(err, context.Canceled) {
				s.state.Error = "Stopped safely. The source is unchanged."
			}
			return
		}
		s.state.Result = &report
		if r.Action == "inspect" {
			r.Expected = report.Identity
			s.review = r
		}
		if report.Status == "compared" || report.Status == "staged" {
			s.opened = r
		}
	}()
	return s.state, nil
}
