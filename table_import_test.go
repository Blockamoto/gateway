package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"./internal/cleanup"
)

func import079TestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func import079TestWrite(t *testing.T, p string, raw []byte) {
	t.Helper()
	import079TestMust(t, os.MkdirAll(filepath.Dir(p), 0700))
	import079TestMust(t, os.WriteFile(p, raw, 0600))
}
func import079TestRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	import079TestMust(t, err)
	return b
}
func import079TestFlip(t *testing.T, file string) func() {
	t.Helper()
	b := import079TestRead(t, file)
	if len(b) == 0 {
		t.Fatal("empty test sample")
	}
	old := bytes.Clone(b)
	b[len(b)-1] ^= 0x10
	import079TestWrite(t, file, b)
	return func() { import079TestWrite(t, file, old) }
}
func import079TestRequest(t *testing.T, heights ...int) import079Request {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "0.7.9")
	sample := import079TestRead(t, "testdata/table-0-170.bin")
	var chain []byte
	for i := 0; i <= 170; i++ {
		n := int(binary.LittleEndian.Uint32(sample[4:8]))
		raw := sample[8 : 8+n]
		sample = sample[8+n:]
		chain = append(chain, raw[:80]...)
		if slices.Contains(heights, i) {
			installTableBody(t, &app{dataDir: src}, raw)
		}
	}
	import079TestWrite(t, filepath.Join(src, "headers", "headers.bin"), chain)
	return import079Request{Action: "inspect", Source: src, Destination: filepath.Join(root, "copy")}
}
func import079TestRun(t *testing.T, req import079Request, action string) import079Report {
	t.Helper()
	req.Action = action
	r, e := import079Run(context.Background(), req, nil)
	if e != nil {
		t.Fatalf("%s: %v", action, e)
	}
	return r
}
func import079TestReject(t *testing.T, req import079Request, action string) {
	t.Helper()
	req.Action = action
	r, e := import079Run(context.Background(), req, nil)
	if e == nil || r.Status != "incomplete" {
		t.Fatalf("%s unexpectedly succeeded: %s, %v", action, r.Status, e)
	}
}
func import079TestSeal(t *testing.T, dir string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		st, e := d.Info()
		if e != nil {
			return e
		}
		result[p] = fmt.Sprintf("%d.%s", st.ModTime().UnixNano(), import079Sum(import079TestRead(t, p)))
		return nil
	})
	import079TestMust(t, err)
	return result
}
func TestTableImportReadOnlyAndResume(t *testing.T) {
	req := import079TestRequest(t, 0, 1, 3, 9, 170)
	// Fake prior settings, including an unrelated data path, must never carry over.
	import079TestWrite(t, filepath.Join(req.Source, "settings.json"), []byte(`{"serve_data":true,"network_disabled":false,"bitcoin_dir":"old-private-path"}`))
	import079TestWrite(t, filepath.Join(req.Source, "indexes", "unrelated", "code.js"), []byte("throw 'must never run'"))
	original := import079TestSeal(t, req.Source)
	r := import079TestRun(t, req, "inspect")
	if r.Headers != 171 || r.Raw != 5 || !slices.Equal(r.Ranges, []import079Range{{0, 1}, {3, 3}, {9, 9}, {170, 170}}) || r.Estimate <= r.RawBytes {
		t.Fatal("header extent is not body coverage", r.Ranges)
	}
	if _, e := os.Lstat(req.Destination); !os.IsNotExist(e) {
		t.Fatal("inspection created a destination")
	}
	req.Expected = r.Identity
	req.Action = "stage"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, e := import079Run(ctx, req, func(p import079Progress) {
		if p.Step == "Verify and save Raw Blocks" && p.Done > 0 {
			cancel()
		}
	})
	if !errors.Is(e, context.Canceled) {
		t.Fatalf("cancel: %v", e)
	}
	if _, err := os.Stat(filepath.Join(req.Destination, import079Folder)); !os.IsNotExist(err) {
		t.Fatal("interrupted destination was published")
	}
	pending := filepath.Join(req.Destination, import079Stage)
	segment := "blk00000000.dat"
	before := import079TestRead(t, filepath.Join(rawSegmentDir(pending), segment))
	import079TestReject(t, req, "stage")
	staged := import079TestRun(t, req, "resume")
	if !bytes.Equal(before, import079TestRead(t, filepath.Join(rawSegmentDir(staged.Profile), segment))) {
		t.Fatal("duplicate Raw Blocks on resume")
	}
	if r.Identity != staged.Identity || staged.Saved.Raw != 5 || len(staged.Saved.Segments) != 0 || len(staged.Saved.Notes) == 0 {
		t.Fatal("wrong scope or missing qualification")
	}
	var settings appSettings
	import079TestMust(t, import079JSON(filepath.Join(staged.Profile, "settings.json"), 1<<20, &settings))
	if !settings.CoreDisabled || !settings.NetworkDisabled || !settings.HeadersPaused || !settings.CoreMountDisabled || settings.ServeData || settings.ServeGatewayData {
		t.Fatal("new profile is not isolated")
	}
	if bytes.Contains(import079TestRead(t, filepath.Join(staged.Profile, "settings.json")), []byte("old-private-path")) {
		t.Fatal("inherited path")
	}
	if _, err := os.Lstat(filepath.Join(staged.Profile, "indexes", "unrelated", "code.js")); !os.IsNotExist(err) {
		t.Fatal("inherited program")
	}
	import079TestReject(t, req, "resume")
	verified := import079TestRun(t, req, "verify")
	if !reflect.DeepEqual(staged.Saved, verified.Saved) {
		t.Fatal("second verification changed the result")
	}
	restore := import079TestFlip(t, filepath.Join(rawSegmentDir(staged.Profile), segment))
	import079TestReject(t, req, "verify")
	restore()
	restore = import079TestFlip(t, filepath.Join(staged.Profile, "headers", "headers.bin"))
	import079TestReject(t, req, "verify")
	restore()
	import079TestRun(t, req, "verify")
	if !reflect.DeepEqual(original, import079TestSeal(t, req.Source)) {
		t.Fatal("source files changed")
	}
}

func TestTableImportGuards(t *testing.T) {
	req := import079TestRequest(t)
	r := import079TestRun(t, req, "inspect")
	if r.Raw != 0 || len(r.Ranges) > 0 {
		t.Fatal("invented bodies")
	}
	for _, d := range []string{req.Source, filepath.Dir(req.Source), filepath.Join(req.Source, "below"), ".", req.Destination + ".", ""} {
		q := req
		q.Destination = d
		import079TestReject(t, q, "stage")
	}
	lock, err := cleanup.Acquire(req.Source)
	import079TestMust(t, err)
	import079TestReject(t, req, "inspect")
	import079TestMust(t, lock.Close())
	for _, name := range []string{"runtime.json", "headers/headers.bin.append-pending"} {
		p := filepath.Join(req.Source, name)
		import079TestWrite(t, p, nil)
		import079TestReject(t, req, "inspect")
		import079TestMust(t, os.Remove(p))
	}
	path := filepath.Join(req.Source, "headers", "headers.bin")
	raw := import079TestRead(t, path)
	for _, n := range []int{0, 17, 80*10 + 32, len(raw) - 1} {
		b := bytes.Clone(raw)
		b[n] ^= 1
		import079TestWrite(t, path, b)
		import079TestReject(t, req, "inspect")
	}
	import079TestWrite(t, path, raw[:len(raw)-1])
	import079TestReject(t, req, "inspect")
	import079TestWrite(t, path, raw[:len(raw)-80])
	req.Expected = r.Identity
	import079TestReject(t, req, "stage")
	if _, err := os.Lstat(req.Destination); !os.IsNotExist(err) {
		t.Fatal("stale inspection created a destination")
	}
	req.Expected = ""
	done := import079TestRun(t, req, "stage")
	if done.Headers != 170 || done.Raw != 0 || len(done.Saved.Segments) != 0 {
		t.Fatal("header-only import changed scope")
	}
	l, err := cleanup.Acquire(done.Profile)
	import079TestMust(t, err)
	import079TestReject(t, req, "verify")
	import079TestMust(t, l.Close())
	import079TestRun(t, req, "verify")
}

func TestTableImportDamagedBodyAndDestinationAlias(t *testing.T) {
	req := import079TestRequest(t, 0)
	file := filepath.Join(req.Source, "indexes", "sources", genesisHashDisplay+".block")
	restore := import079TestFlip(t, file)
	import079TestReject(t, req, "stage")
	if _, err := os.Stat(filepath.Join(req.Destination, import079Folder)); !os.IsNotExist(err) {
		t.Fatal("published a bad source")
	}
	restore()
	import079TestReject(t, req, "resume")
	req.Destination += "2"
	done := import079TestRun(t, req, "stage")
	alias := filepath.Join(done.Profile, "hardlink")
	if e := os.Link(file, alias); e == nil {
		import079TestReject(t, req, "verify")
		import079TestMust(t, os.Remove(alias))
	}
	alias = filepath.Join(done.Profile, "alias")
	if e := os.Symlink(req.Source, alias); e == nil {
		import079TestReject(t, req, "verify")
		import079TestMust(t, os.Remove(alias))
	}
	import079TestRun(t, req, "verify")
}

func TestTableImportTypedPages(t *testing.T) {
	req := import079TestRequest(t)
	j := &import079Job{ctx: context.Background(), root: req.Destination, dest: req.Destination, source: req.Source, writers: map[string]*import079Writer{}}
	import079TestMust(t, os.Mkdir(j.root, 0700))
	j.report.Headers = 171
	j.report.Identity = import079Sum([]byte("fixture"))
	w := j.writer("samples", "Samples", "Partial", "coordinate sequence missing encoded enabled", "coordinate")
	for i := 0; i < import079PageRows+1; i++ {
		import079TestMust(t, w.row(fmt.Sprint(i), uint64(1<<63)+uint64(i), nil, "", false))
	}
	import079TestMust(t, w.close())
	tab := j.manifest.Tables[0]
	if tab.Pages != 2 {
		t.Fatal("expected two pages")
	}
	q := import079Query{ID: tab.ID, Revision: tab.Revision, Start: import079PageRows - 1, Limit: 2}
	pin := tableStorePin{path: j.root}
	out, err := tab.results(j.ctx, pin, q)
	import079TestMust(t, err)
	if len(out.Rows) != 2 || out.Rows[1][1] != "9223372036854784000" || out.Rows[1][2] != nil || out.Rows[1][3] != "" || out.Rows[1][4] != false || out.More {
		t.Fatalf("loss of numeric or missing value semantics %v", out)
	}
	q.Revision = strings.Repeat("0", 64)
	if _, err = tab.results(j.ctx, pin, q); err == nil {
		t.Fatal("stale revision read")
	}
	q.Revision = tab.Revision
	q.Limit = 101
	if _, err = tab.results(j.ctx, pin, q); err == nil {
		t.Fatal("unbounded page")
	}
	q.Limit = 2
	ref, err := tab.pageRef(j.root, q.Start+1)
	import079TestMust(t, err)
	restore := import079TestFlip(t, import079PagePath(j.root, ref.Digest))
	if _, err = tab.results(j.ctx, pin, q); err == nil {
		t.Fatal("damaged page read")
	}
	restore()
	if _, err := json.Marshal(out); err != nil {
		t.Fatal(err)
	}
}
