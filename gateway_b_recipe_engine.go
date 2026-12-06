package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// The Go node owns the HTTP API, selected chain, acquisition, verifier and Raw store.
// Its private Python child implements the byte language and never binds a socket.
// Only legacy anchor receipts are bundled. Every indexed height comes from the node.
//
//go:embed experiment-b/node_worker.py experiment-b/recipe_api.py experiment-b/engine.py experiment-b/alchemy.py experiment-b/alchemy_operations.py experiment-b/alchemy_protocols.py experiment-b/alchemy_brc20.py experiment-b/alchemy_ord.py experiment-b/alchemy_positions.py experiment-b/alchemy_colour.py experiment-b/alchemy_allocation.py experiment-b/alchemy_fields.py experiment-b/alchemy_structure.py experiment-b/alchemy_ledger.py experiment-b/alchemy_address.py experiment-b/alchemy_parse.py experiment-b/sources.py experiment-b/bitcoin.py experiment-b/script_flow.py experiment-b/cbor_reader.py experiment-b/tutorials/*.json experiment-b/fixtures/selected-headers.json experiment-b/fixtures/validated-header-receipt.json
var bRecipeRuntime embed.FS

//go:embed experiment-b/ui/index.html experiment-b/ui/app.js experiment-b/ui/styles.css
var bEditorAssets embed.FS

const bRecipeMaxRequest = 8_500_000 // One hex-encoded mainnet block plus the recipe and JSON framing.

type bWorkerFrame struct {
	Progress json.RawMessage `json:"progress,omitempty"`
	Keys     []string        `json:"keys,omitempty"`
	Ready    bool            `json:"ready"`
	Source   string          `json:"source"`
	Height   int64           `json:"height"`
	Status   int             `json:"status"`
	Body     json.RawMessage `json:"body"`
	Filename string          `json:"filename"`
}

type bRecipeWorker struct {
	app          *app
	dir, profile string
	lifetime     context.Context
	gate         chan struct{}
	cmd          *exec.Cmd
	input        io.WriteCloser
	encoder      *json.Encoder
	decoder      *json.Decoder
	closed       bool
}

func (w *bRecipeWorker) stop() {
	if w.cmd != nil {
		w.input.Close()
		w.cmd.Process.Kill()
		w.cmd.Wait()
		w.cmd = nil
	}
	if w.dir != "" {
		os.RemoveAll(w.dir)
		w.dir = ""
	}
}

func (w *bRecipeWorker) start() (err error) {
	python := os.Getenv("GATEWAY_B_PYTHON")
	if python == "" {
		python = "python3"
		if runtime.GOOS == "windows" {
			python = "python"
		}
	}
	python, err = exec.LookPath(python)
	if err != nil {
		return fmt.Errorf("Recipe Workbench requires Python 3.10 or newer. Set GATEWAY_B_PYTHON to its executable: %w", err)
	}
	w.dir, err = os.MkdirTemp("", "gateway-recipe-runtime-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			w.stop()
		}
	}()
	root, err := fs.Sub(bRecipeRuntime, "experiment-b")
	if err != nil {
		return err
	}
	err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(w.dir, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		data, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0600)
	})
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(w.lifetime, python, "-I", "-B", "-u", filepath.Join(w.dir, "node_worker.py"), w.profile)
	hideUpdateHelper(cmd)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	w.cmd, w.input, w.encoder, w.decoder = cmd, in, json.NewEncoder(in), json.NewDecoder(out)
	var hello bWorkerFrame
	if err = w.decoder.Decode(&hello); err != nil || !hello.Ready {
		return fmt.Errorf("could not initialize recipe interpreter with %s (Python 3.10+ required): %v", python, err)
	}
	return nil
}

func (w *bRecipeWorker) call(ctx context.Context, method, path string, body json.RawMessage) (bWorkerFrame, error) {
	return w.callWithTree(ctx, method, path, body, nil)
}

func (w *bRecipeWorker) callWithTree(ctx context.Context, method, path string, body json.RawMessage, tree *ordinalTree) (bWorkerFrame, error) {
	return w.exchange(ctx, method, path, body, tree, nil)
}

func (w *bRecipeWorker) exchange(ctx context.Context, method, path string, body json.RawMessage, tree *ordinalTree, progress func(json.RawMessage)) (bWorkerFrame, error) {
	var frame bWorkerFrame
	ctx, cancel := context.WithCancel(ctx)
	unlink := context.AfterFunc(w.lifetime, cancel)
	defer func() { unlink(); cancel() }()
	select {
	case w.gate <- struct{}{}:
		defer func() { <-w.gate }()
	case <-ctx.Done():
		return frame, ctx.Err()
	}
	if w.closed {
		return frame, errors.New("Gateway recipe engine is shutting down")
	}
	if w.cmd == nil {
		if err := w.start(); err != nil {
			return frame, err
		}
	}
	err := w.encoder.Encode(map[string]any{"method": method, "path": path, "body": body, "stream": progress != nil})
	for err == nil {
		frame = bWorkerFrame{}
		if err = w.decoder.Decode(&frame); err != nil {
			break
		}
		if progress != nil && len(frame.Progress) > 0 {
			progress(frame.Progress)
			continue
		}
		if frame.Source == "" {
			if frame.Status < 200 || frame.Status >= 600 || len(frame.Body) == 0 {
				err = errors.New("invalid recipe worker reply")
				break
			}
			return frame, nil
		}
		var value any
		var sourceErr error
		if path == "/internal/track/saved" || (path == "/internal/track/collection" && frame.Source != "track_keys") {
			sourceErr = errors.New("saved field tests cannot request additional sources")
		} else if frame.Source == "track_keys" {
			value, sourceErr = readTrackKeys(tree, frame.Keys)
		} else {
			value, sourceErr = w.app.bSourceRequest(ctx, frame.Source, frame.Height)
		}
		if sourceErr != nil {
			err = w.encoder.Encode(map[string]string{"error": sourceErr.Error()})
		} else {
			err = w.encoder.Encode(map[string]any{"value": value})
		}
	}
	w.stop()
	return frame, fmt.Errorf("recipe worker communication failed: %w", err)
}

func bRecipeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (w *bRecipeWorker) serve(rw http.ResponseWriter, r *http.Request, method string) {
	if r.Method != method {
		rw.Header().Set("Allow", method)
		bRecipeError(rw, 405, errors.New("unsupported method"))
		return
	}
	var body json.RawMessage
	if method == "POST" {
		typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if typ != "application/json" {
			bRecipeError(rw, 415, errors.New("use JSON"))
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, bRecipeMaxRequest))
		if err != nil {
			bRecipeError(rw, 413, err)
			return
		}
		body = bytes.TrimSpace(data)
		if len(body) == 0 || body[0] != '{' || !json.Valid(body) {
			bRecipeError(rw, 400, errors.New("expected a JSON object"))
			return
		}
	}
	// Source recipes consume signed-off collection receipts. Divert them
	// before the ordinary preview worker can request Bitcoin block bodies.
	if r.URL.Path == "/api/run" {
		var run struct {
			Recipe string
			Source struct {
				Mode               string
				Height, Start, End *int64
			}
		}
		if json.Unmarshal(body, &run) == nil {
			if src := bCollectionSourceOf(run.Recipe); src != nil {
				from, to := run.Source.Start, run.Source.End
				if run.Source.Mode == "single" {
					from, to = run.Source.Height, run.Source.Height
				} else if run.Source.Mode != "range" {
					bRecipeError(rw, 400, fmt.Errorf("choose a block or range for the saved collection"))
					return
				}
				raw, _ := json.Marshal(map[string]any{"id": src.ID, "revision": src.Revision, "ingredient": src.Ingredient, "recipe": run.Recipe, "from": from, "to": to})
				clone := r.Clone(r.Context())
				clone.Body = io.NopCloser(bytes.NewReader(raw))
				clone.ContentLength = int64(len(raw))
				w.app.handleBSavedFieldRun(rw, clone)
				return
			}
		}
	}
	if r.URL.Path == "/api/run" && r.Header.Get("Accept") == "application/x-ndjson" {
		rw.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(rw)
		controller := http.NewResponseController(rw)
		// Drain the worker even if the browser closes so the next call begins on a frame boundary.
		frame, err := w.exchange(r.Context(), method, r.URL.RequestURI(), body, nil, func(p json.RawMessage) {
			if r.Context().Err() == nil {
				enc.Encode(map[string]json.RawMessage{"progress": p})
				controller.Flush()
			}
		})
		switch {
		case err != nil:
			enc.Encode(map[string]string{"error": err.Error()})
		case frame.Status >= 400:
			enc.Encode(frame.Body)
		default:
			enc.Encode(map[string]json.RawMessage{"result": frame.Body})
		}
		return
	}
	frame, err := w.call(r.Context(), method, r.URL.RequestURI(), body)
	if err != nil {
		bRecipeError(rw, 503, err)
		return
	}
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	if frame.Filename != "" {
		rw.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": frame.Filename}))
	}
	rw.WriteHeader(frame.Status)
	rw.Write(frame.Body) // exact exported bytes preserve the immutable producer ID
}

func (a *app) registerBRecipeRoutes(mux *http.ServeMux) func() {
	lifetime, cancel := context.WithCancel(context.Background())
	worker := &bRecipeWorker{
		app: a, profile: filepath.Join(a.dataDir, "recipe-workbench", "results"),
		lifetime: lifetime, gate: make(chan struct{}, 1),
	}
	a.bTrackEngine = worker
	a.migrateBaseRecipe(lifetime)
	for _, path := range []string{"/api/catalog", "/api/tutorials", "/api/result/", "/api/cell/", "/api/export/"} {
		mux.Handle(path, bLocalInterface(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { worker.serve(w, r, http.MethodGet) })))
	}
	for _, path := range []string{"/api/run", "/api/validate", "/api/save"} {
		mux.Handle(path, bLocalInterface(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { worker.serve(w, r, http.MethodPost) })))
	}
	mux.Handle("/api/run-saved-field", bLocalInterface(http.HandlerFunc(a.handleBSavedFieldRun)))
	mux.Handle("/recipe-workbench/", bLocalInterface(http.HandlerFunc(serveBEditor)))
	return func() {
		cancel()
		worker.gate <- struct{}{}
		worker.closed = true
		worker.stop()
		<-worker.gate
	}
}

func serveBEditor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "GET or HEAD required", http.StatusMethodNotAllowed)
		return
	}
	file := strings.TrimPrefix(r.URL.Path, "/recipe-workbench/")
	var typ string
	switch file {
	case "", "index.html":
		http.Redirect(w, r, "/?resolve=alchemy.gateway", http.StatusTemporaryRedirect)
		return
	case "app.js":
		typ = "text/javascript"
	case "styles.css":
		typ = "text/css"
	default:
		http.NotFound(w, r)
		return
	}
	body, err := bEditorAssets.ReadFile("experiment-b/ui/" + file)
	if err != nil {
		http.Error(w, "Editor asset unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", typ+"; charset=utf-8")
	if r.Method == http.MethodGet {
		w.Write(body)
	}
}

func bLocalInterface(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'")
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		ip, _, remoteErr := net.SplitHostPort(r.RemoteAddr)
		if (host != "localhost" && !net.ParseIP(host).IsLoopback()) || remoteErr != nil || !net.ParseIP(ip).IsLoopback() ||
			r.Header.Get("Sec-Fetch-Site") == "cross-site" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
			bRecipeError(w, http.StatusForbidden, errors.New("use the local Gateway origin"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
