package main

// Offline bridge from a stopped 0.7.9 profile to a separate Table profile.
// Old storage is read as data only. Neither the server nor the importer opens
// legacy recipes, starts a peer, inherits endpoints, or invokes a converter.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"./internal/cleanup"
	"./internal/updateapply"
)

const (
	import079Format     = "gateway-table-import-079-v1"
	import079Folder     = "Gateway Data"
	import079Stage      = "Pending Table profile"
	import079MaxHeaders = 160 << 20
	import079Manifest   = "import.json"
	import079Reserve    = 128 << 20
)

type import079Request struct {
	Action      string `json:"action"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Expected    string `json:"expected,omitempty"`
}
type import079Progress struct {
	Step   string `json:"step"`
	Detail string `json:"detail,omitempty"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
}
type import079Family struct {
	ID     string `json:"id"`
	Plan   string `json:"plan"`
	State  string `json:"state"`
	Bytes  int64  `json:"bytes"`
	Files  int64  `json:"files"`
	Detail string `json:"detail,omitempty"`
}
type import079Inventory struct {
	Format       string            `json:"format"`
	Identity     string            `json:"identity"`
	Headers      int64             `json:"headers"`
	Tip          string            `json:"tip"`
	HeaderDigest string            `json:"header_sha256"`
	Raw          int64             `json:"raw"`
	RawBytes     int64             `json:"raw_bytes"`
	Ranges       []import079Range  `json:"raw_ranges"`
	Families     []import079Family `json:"families"`
	Estimate     int64             `json:"estimate"`
}
type import079Range struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}
type import079Report struct {
	import079Inventory
	Status  string                 `json:"status"`
	Profile string                 `json:"profile,omitempty"`
	Free    uint64                 `json:"free,omitempty"`
	Saved   *import079ManifestData `json:"saved,omitempty"`
}
type import079ManifestData struct {
	HeaderDigest string             `json:"header_sha256"`
	Format       string             `json:"format"`
	Identity     string             `json:"identity"`
	Tip          string             `json:"tip"`
	Height       int64              `json:"height"`
	Raw          int64              `json:"raw"`
	RawBytes     int64              `json:"raw_bytes"`
	Tables       []import079Table   `json:"tables"`
	Segments     []import079Segment `json:"segments,omitempty"`
	Notes        []string           `json:"notes,omitempty"`
}
type import079Job struct {
	ctx                context.Context
	req                import079Request
	report             import079Report
	manifest           import079ManifestData
	notify             func(import079Progress)
	lastEvent          time.Time
	head               []byte
	flags              []uint16
	bodies             []import079Body
	legacy             map[int64]string
	source, dest, root string
	compare            bool
	pin                string
	checkedReplays     map[string]bool
	revealLocators     map[int64]string
	numbered           map[string]bool
	app                *app
	// One previously verified block, local to the sequential projection pass.
	lastBlock *blockView
	writers   map[string]*import079Writer
}

func runTableImport(args []string, out io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if len(args) == 0 || args[0] == "wizard" {
		return import079Wizard(ctx, args)
	}
	opt := flag.NewFlagSet("table-import", flag.ContinueOnError)
	opt.SetOutput(out)
	r := import079Request{Action: args[0]}
	opt.Usage = func() {
		fmt.Fprintln(out, "Gateway 0.7.9 → Table\n  table-import wizard\n  table-import inspect -source OLD_PROFILE [-destination NEW_FOLDER]\n  table-import stage|resume|verify -source OLD_PROFILE -destination NEW_FOLDER [-expected REVIEW_ID]\nUse a stopped profile with headers/headers.bin. Stage creates a new folder. It never switches your running installation.")
		opt.PrintDefaults()
	}
	opt.StringVar(&r.Source, "source", "", "Stopped 0.7.9 data directory")
	opt.StringVar(&r.Destination, "destination", "", "New, separate output container")
	opt.StringVar(&r.Expected, "expected", "", "Require this source inventory from inspect")
	events := opt.Bool("progress", false, "Show progress on standard error")
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		opt.Usage()
		return nil
	}
	if e := opt.Parse(args[1:]); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return e
	}
	if opt.NArg() != 0 {
		return fmt.Errorf("unexpected arguments. Quote paths containing spaces")
	}
	report, err := import079Run(ctx, r, func(p import079Progress) {
		if *events {
			fmt.Fprintf(os.Stderr, "%s %d/%d  %s\n", p.Step, p.Done, p.Total, p.Detail)
		}
	})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
func (j *import079Job) event(step, detail string, done, total int64) error {
	if e := j.ctx.Err(); e != nil {
		return e
	}
	if j.notify != nil && (done == 0 || done == total || time.Since(j.lastEvent) > 300*time.Millisecond) {
		j.notify(import079Progress{step, detail, done, total})
		j.lastEvent = time.Now()
	}
	return nil
}
func import079Sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func import079Path(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("choose a local data folder")
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") || filepath.Dir(p) == p || strings.Contains(p[len(filepath.VolumeName(p)):], ":") {
		return "", errors.New("use an absolute local folder below the drive root")
	}
	for _, part := range strings.Split(filepath.ToSlash(p[len(filepath.VolumeName(p)):]), "/") {
		if len(part) > 0 && (strings.TrimRight(part, " .") != part || !filepath.IsLocal(part)) {
			return "", errors.New("use a local folder without reserved names or trailing spaces and periods")
		}
	}
	if e := updateapply.CheckPath(p); e != nil {
		return "", e
	}
	return p, nil
}
func import079Under(parent, child string) bool {
	rel, e := filepath.Rel(parent, child)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func import079Read(path string, max int64) ([]byte, error) {
	if e := updateapply.CheckPath(path); e != nil {
		return nil, e
	}
	info, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > max {
		return nil, fmt.Errorf("unreadable or oversized %s", filepath.Base(path))
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !os.SameFile(info, st) || st.Size() != info.Size() {
		return nil, fmt.Errorf("file changed during read")
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e == nil && int64(len(b)) != info.Size() {
		e = errors.New("file length changed during read")
	}
	return b, e
}
func import079JSON(path string, max int64, obj any) error {
	b, e := import079Read(path, max)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, obj)
}
func import079Absent(path string) error {
	if _, e := os.Lstat(path); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	return fmt.Errorf("%s already exists", filepath.Base(path))
}
func import079Put(path string, b []byte, compare bool) error {
	prev, e := import079Read(path, int64(len(b)))
	if e == nil {
		if !bytes.Equal(prev, b) {
			return fmt.Errorf("existing %s differs. Keep the folder for inspection and use a new destination", filepath.Base(path))
		}
		return nil
	}
	if !os.IsNotExist(e) || compare {
		return e
	}
	if e = updateapply.CheckPath(path); e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	if e = atomicWriteBytes(path, b); e != nil {
		return e
	}
	return import079Put(path, b, true)
}
func import079Quiet(root string) error {
	for _, path := range []string{"runtime.json", filepath.Join("headers", "headers.bin.append-pending")} {
		if err := import079Absent(filepath.Join(root, path)); err != nil {
			return fmt.Errorf("use a cleanly stopped Gateway profile (%w)", err)
		}
	}
	return nil
}
func (j *import079Job) header(height int64) ([]byte, error) {
	if height < 0 || height >= int64(len(j.head)/80) {
		return nil, fmt.Errorf("height %d is outside the verified header chain", height)
	}
	return j.head[height*80 : (height+1)*80], nil
}
func (j *import079Job) target(n int64) (blockTarget, error) {
	h, e := j.header(n)
	if e != nil {
		return blockTarget{}, e
	}
	v := hash256(h)
	return blockTarget{Height: n, ExpectedHeader: h, HashDisplay: reverseHex(v[:]), HashRaw: v}, nil
}
func (j *import079Job) anchor(n int64, hash string) error {
	t, e := j.target(n)
	if e != nil {
		return e
	}
	if hash != t.HashDisplay {
		return fmt.Errorf("source chain mismatch at height %d", n)
	}
	return nil
}
func (j *import079Job) readHeaders() error {
	path := filepath.Join(j.source, "headers", "headers.bin")
	b, e := import079Read(path, import079MaxHeaders)
	if e != nil {
		return fmt.Errorf("open the 0.7.9 profile containing headers/headers.bin: %w", e)
	}
	if len(b) == 0 || len(b)%80 != 0 {
		return errors.New("source header file is empty or truncated")
	}
	j.head = b
	j.flags = make([]uint16, len(b)/80)
	if e = j.anchor(0, genesisHashDisplay); e != nil {
		return errors.New("source must begin with Bitcoin mainnet genesis")
	}
	count := int64(len(b) / 80)
	for n := int64(0); n < count; n++ {
		if n%1024 == 0 {
			if e = j.event("Check headers", "Work, difficulty, time and parent", n, count); e != nil {
				return e
			}
		}
		if e = verifyConnectedHeaderWithReader(j.header, n, b[n*80:n*80+80]); e != nil {
			return fmt.Errorf("header %d: %w", n, e)
		}
	}
	t, _ := j.target(count - 1)
	j.report.import079Inventory = import079Inventory{Format: import079Format, Headers: count, HeaderDigest: import079Sum(b), Tip: t.HashDisplay}
	return nil
}
func (j *import079Job) guard() error {
	if e := j.ctx.Err(); e != nil {
		return e
	}
	if e := import079Quiet(j.source); e != nil {
		return e
	}
	if e := updateapply.CheckPath(j.root); e != nil {
		return e
	}
	return nil
}
func (j *import079Job) space() error {
	n, e := tableAvailableSpace(j.dest)
	if e != nil {
		return e
	}
	if n < import079Reserve {
		return fmt.Errorf("less than 128 MiB available. Free space and resume with the same paths")
	}
	return j.guard()
}
func (j *import079Job) note(s string) {
	for _, v := range j.manifest.Notes {
		if v == s {
			return
		}
	}
	if len(j.manifest.Notes) < 256 {
		j.manifest.Notes = append(j.manifest.Notes, s)
	}
}
func import079Run(ctx context.Context, r import079Request, event func(import079Progress)) (import079Report, error) {
	j := &import079Job{ctx: ctx, req: r, notify: event, writers: map[string]*import079Writer{}}
	e := j.run()
	if e != nil {
		j.report.Status = "incomplete"
	}
	return j.report, e
}
func (j *import079Job) run() error {
	var err error
	switch j.req.Action {
	case "inspect", "stage", "resume", "verify":
	default:
		return errors.New("choose inspect, stage, resume, verify or wizard")
	}
	j.source, err = import079Path(j.req.Source)
	if err != nil {
		return err
	}
	if j.req.Destination != "" || j.req.Action != "inspect" {
		j.dest, err = import079Path(j.req.Destination)
		if err != nil {
			return err
		}
		if import079Under(j.source, j.dest) || import079Under(j.dest, j.source) {
			return fmt.Errorf("the source and destination must be separate, non-nested directories")
		}
		j.report.Free, err = tableAvailableSpace(filepath.Dir(j.dest))
		if err != nil {
			return fmt.Errorf("choose an existing parent directory: %w", err)
		}
	}
	if err = import079Quiet(j.source); err != nil {
		return err
	}
	if err = updateapply.CheckPath(filepath.Join(j.source, cleanup.LockName)); err != nil {
		return err
	}
	sourceLock, err := import079ReadLock(filepath.Join(j.source, cleanup.LockName))
	if err != nil {
		return fmt.Errorf("close the source Gateway before importing: %w", err)
	}
	if sourceLock != nil {
		defer sourceLock.Close()
	}
	if err = j.readHeaders(); err != nil {
		return err
	}
	if err = j.inventory(); err != nil {
		return err
	}
	if j.req.Expected != "" && j.req.Expected != j.report.Identity {
		return fmt.Errorf("source changed since review. Inspect again")
	}
	j.report.Status = "inspected"
	if j.req.Action == "inspect" {
		return nil
	}
	j.compare = j.req.Action == "verify"
	stateFile := filepath.Join(j.dest, "Table import.json")
	state := struct{ Format, Source, Inventory string }{import079Format, import079Sum([]byte(j.source)), j.report.Identity}
	rawState, _ := json.Marshal(state)
	if j.req.Action == "stage" {
		if j.report.Free < uint64(j.report.RawBytes)+uint64(len(j.head))+import079Reserve {
			return errors.New("insufficient free space for the retained blocks, headers and safety reserve")
		}
		if err = os.Mkdir(j.dest, 0700); err != nil {
			return fmt.Errorf("stage requires a new destination. Use Resume only for an interrupted import: %w", err)
		}
		if err = import079Put(stateFile, rawState, false); err != nil {
			return err
		}
	} else if err = import079Put(stateFile, rawState, true); err != nil {
		return fmt.Errorf("this folder does not match the stopped source and review: %w", err)
	}
	final := filepath.Join(j.dest, import079Folder)
	j.root = filepath.Join(j.dest, import079Stage)
	if j.compare {
		j.root = final
	} else {
		if err = import079Absent(final); err != nil {
			return errors.New("this import is already published. Choose Verify or a new destination")
		}
		if err = os.Mkdir(j.root, 0700); err != nil && (!os.IsExist(err) || j.req.Action != "resume") {
			return err
		}
	}
	if err = updateapply.CheckPath(j.root); err != nil {
		return err
	}
	if err = import079Quiet(j.root); err != nil {
		return fmt.Errorf("close the destination Gateway first: %w", err)
	}
	if st, err := os.Lstat(j.root); err != nil || !st.IsDir() || import079Link(j.root, st) {
		return errors.New("the staged or finished profile must be an existing ordinary folder")
	}
	if err = import079CheckTree(j.ctx, j.root, nil); err != nil {
		return fmt.Errorf("unsafe destination: %w", err)
	}
	lock, err := cleanup.Acquire(j.root)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = j.guard(); err != nil {
		return err
	}
	if !j.compare {
		if err = j.space(); err != nil {
			return err
		}
	}
	j.manifest = import079ManifestData{Format: import079Format, HeaderDigest: j.report.HeaderDigest, Identity: j.report.Identity, Height: j.report.Headers - 1, Tip: j.report.Tip, Raw: j.report.Raw, RawBytes: j.report.RawBytes}
	if err = j.convert(); err != nil {
		return err
	}
	if err = j.guard(); err != nil {
		return err
	}
	sort.Slice(j.manifest.Tables, func(i, k int) bool { return j.manifest.Tables[i].ID < j.manifest.Tables[k].ID })
	doc, err := json.Marshal(j.manifest)
	if err != nil {
		return err
	}
	if len(doc) > import079MaxDoc {
		return fmt.Errorf("import directory exceeds the native receipt limit")
	}
	if err = import079Put(filepath.Join(import079Dir(j.root), import079Manifest), doc, j.compare); err != nil {
		return err
	}
	if err = import079Put(filepath.Join(import079Dir(j.root), "receipt.sha256"), []byte(import079Sum(doc)), j.compare); err != nil {
		return err
	}
	if err = j.indexImportedKeys(); err != nil {
		return err
	}
	if err = j.guard(); err != nil {
		return err
	}
	// Secondary lookups can take time. Pin the stopped source again just
	// before publishing, including changes made while they were built.
	if err = j.unchanged(); err != nil {
		return err
	}
	if err = j.guard(); err != nil {
		return err
	}
	if err = lock.Close(); err != nil {
		return err
	}
	if !j.compare {
		if err = import079Absent(final); err != nil {
			return err
		}
		if err = os.Rename(j.root, final); err != nil {
			return fmt.Errorf("could not publish the Table profile. Close any files open in the pending folder, check folder permissions, then choose Resume with the same folders: %w", err)
		}
		j.report.Status = "staged"
	} else {
		j.report.Status = "compared"
	}
	j.report.Saved = &j.manifest
	j.report.Profile = final
	return nil
}
func (j *import079Job) convert() error {
	a := &app{dataDir: j.root, headersPath: filepath.Join(j.root, "headers", "headers.bin"), settings: appSettings{NetworkDisabled: true, HeadersPaused: true, CoreDisabled: true, CoreMountDisabled: true, PrivacyMode: true, Onboarded: true}}
	j.app = a
	if e := import079Put(a.headersPath, j.head, j.compare); e != nil {
		return e
	}
	if !j.compare {
		settings, _ := json.MarshalIndent(a.settings, "", "  ")
		setup, _ := json.Marshal(setupProgress{Schema: 2, Stage: 6, FlowStage: 2, Completed: true, IntegrationReviewed: true, Browser: "chrome", Profile: "Default"})
		if e := import079Put(a.settingsPath(), settings, false); e != nil {
			return e
		}
		if e := import079Put(a.setupPath(), setup, false); e != nil {
			return e
		}
	}
	if e := j.convertRaw(); e != nil {
		return fmt.Errorf("Raw Blocks: %w", e)
	}
	if e := j.convertIndexes(); e != nil {
		return e
	}
	j.lastBlock = nil
	if e := j.convertFields(); e != nil {
		return fmt.Errorf("Table: %w", e)
	}
	for _, w := range j.writers {
		if e := w.close(); e != nil {
			return e
		}
	}
	return j.event("Compare", "Recheck source and publish", 0, 1)
}
