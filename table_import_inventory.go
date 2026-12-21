package main

import (
	"./internal/updateapply"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func import079CheckTree(ctx context.Context, root string, read func(string, os.FileInfo) error) error {
	if e := updateapply.CheckPath(root); e != nil {
		return e
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		st, e := d.Info()
		if e != nil {
			return e
		}
		if import079Link(p, st) || (!st.IsDir() && !st.Mode().IsRegular()) {
			return fmt.Errorf("link or special file refused: %s", p)
		}
		if st.IsDir() {
			return nil
		}
		if read == nil {
			return import079Unique(p, st)
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		return read(filepath.ToSlash(rel), st)
	})
}

func import079Plan(name string) string {
	switch name {
	case "headers":
		return "Checked headers, Height and Block Hash"
	case "blocks":
		return "Verify and retain exact block bytes once"
	case "sources":
		return "Check retained standalone block bytes against the header chain"
	case "tx-locator":
		return "TX IDs, original positions and reverse lookups"
	case "txo-spender":
		return "Input links, creation positions, values and scripts where saved"
	case "output-facts-v1":
		return "Checked output records referenced by the saved indexes"
	case "utxo-state":
		return "Unspent outputs at the saved checkpoint"
	case "address-state":
		return "Balances at the saved UTXO checkpoint"
	case "address-history":
		return "Receipts and spends at their original positions"
	case "sat-state":
		return "Sat ranges and the saved checkpoint history"
	case "inscriptions":
		return "Witness positions, reveal IDs, saved metadata and available bodies"
	case "inscription-tx-locator":
		return "Reveal-only transaction lookups"
	case "inscription-numbering":
		return "Historical numbering evidence"
	case "bitmap-development-v1":
		return "District and Parcel candidates, decisions and proof provenance"
	case "bitmap-profiles-v2":
		return "Individual saved interpretation profiles"
	case "bitmap-parent-replay-v3":
		return "Detached Parcel proof records and checked supporting blocks. No additional Raw Blocks or inferred District coverage."
	case "bitmap-parent-receipts-v2":
		return "Historical parent receipts referenced by Parcel decisions"
	case "browse":
		return "Partial or single-block evidence"
	case "live.json", "run.json", "browse-policy.json":
		return "Old control settings stay with the source. No jobs are started."
	}
	if strings.HasPrefix(name, "bitmap") && import079Rules[name] != "" {
		return "Historical Bitmap evidence with original rules"
	}
	return ""
}

func (j *import079Job) inspectFiles() (string, []import079Family, error) {
	root := filepath.Join(j.source, "indexes")
	byID := map[string]*import079Family{}
	for _, id := range []string{"blocks", "tx-locator", "txo-spender", "utxo-state", "address-state", "address-history", "sat-state", "inscriptions", "inscription-tx-locator", "bitmap-development-v1"} {
		byID[id] = &import079Family{ID: id, Plan: import079Plan(id), State: "absent"}
	}
	h := sha256.New()
	var seen int64
	err := import079CheckTree(j.ctx, root, func(rel string, st os.FileInfo) error {
		pieces := strings.Split(rel, "/")
		name := pieces[0]
		if len(pieces) > 2 && (name == "bitmap-development-v1" || name == "browse" || name == "bitmap-profiles-v2") {
			name += "/" + pieces[1]
		}
		f := byID[name]
		if f == nil {
			if len(byID) >= 4096 {
				return fmt.Errorf("too many index families")
			}
			f = &import079Family{ID: name, Plan: import079Plan(pieces[0])}
			byID[name] = f
		}
		f.State = "present"
		if f.Plan == "" {
			f.State = "unmapped"
			f.Detail = "Preserved at source only. No supported 0.7.9 record type identified."
		}
		if name == "live.json" || name == "run.json" || name == "browse-policy.json" {
			f.State = "settings"
		}
		if name == "bitmap-development-v1" || strings.HasPrefix(name, "bitmap-development-v1/") {
			byID["bitmap-development-v1"].State = "present"
		}
		seen++
		f.Files++
		f.Bytes += st.Size()
		fmt.Fprintf(h, "%q %d %d\n", rel, st.Size(), st.ModTime().UnixNano())
		// Heads, pending decisions and catalog membership bind the review to
		// exact source records. Bodies and column data are rechecked during import.
		switch st.Name() {
		case "head.json", "pending.json", "registry.json", "pruned.json", "writer.json":
			data, e := import079Read(filepath.Join(root, filepath.FromSlash(rel)), 64<<20)
			if e != nil {
				return e
			}
			h.Write(data)
		}
		if seen%1024 == 0 {
			return j.event("Inventory", name, seen, -1)
		}
		return nil
	})
	if err != nil {
		if _, e := os.Stat(root); !os.IsNotExist(e) {
			return "", nil, err
		}
	}
	// Deferred Satline observations lived outside the ordinary index tree.
	trace := filepath.Join(j.source, "satline")
	if _, err := os.Lstat(trace); err == nil {
		f := &import079Family{ID: "satline-traces", Plan: "Saved traces and movements with historical chain anchors", State: "present"}
		if e := import079CheckTree(j.ctx, trace, func(rel string, st os.FileInfo) error {
			if !import079TraceFile(rel) {
				return nil
			}
			f.Files++
			f.Bytes += st.Size()
			fmt.Fprintf(h, "trace %q %d %d\n", rel, st.Size(), st.ModTime().UnixNano())
			return nil
		}); e != nil {
			return "", nil, e
		}
		if f.Files != 0 {
			byID[f.ID] = f
		}
	} else if !os.IsNotExist(err) {
		return "", nil, err
	}
	families := []import079Family{{ID: "headers", Plan: import079Plan("headers"), Files: 1, Bytes: int64(len(j.head)), State: "present"}}
	for _, f := range byID {
		families = append(families, *f)
	}
	sort.Slice(families[1:], func(i, k int) bool { return families[i+1].ID < families[k+1].ID })
	return hex.EncodeToString(h.Sum(nil)), families, nil
}
func (j *import079Job) inventory() error {
	if e := j.event("Inventory", "Read-only source files", 0, -1); e != nil {
		return e
	}
	p, f, e := j.inspectFiles()
	if e != nil {
		return e
	}
	j.pin = p
	j.report.Families = f
	if e = j.inventoryRaw(); e != nil {
		return e
	}
	// Working estimate excludes unselected ancillary settings. Exact output
	// size depends on compression, preserved columns and available body data.
	v := int64(len(j.head)) + j.report.RawBytes + import079Reserve
	for _, item := range f {
		if item.State != "present" || item.ID == "headers" || item.ID == "blocks" {
			continue
		}
		if item.Bytes > 1<<55 || item.Bytes < 0 || v > 1<<60 {
			return fmt.Errorf("source inventory too large")
		}
		v += item.Bytes * 2
	}
	j.report.Estimate = v
	j.report.Identity = indexDigest(struct {
		Pin       string
		Inventory import079Inventory
	}{p, j.report.import079Inventory})
	return nil
}
func (j *import079Job) unchanged() error {
	cur, e := import079Read(filepath.Join(j.source, "headers", "headers.bin"), import079MaxHeaders)
	if e != nil {
		return e
	}
	if import079Sum(cur) != j.report.HeaderDigest {
		return fmt.Errorf("source headers changed. Inspect again")
	}
	p, _, e := j.inspectFiles()
	if e != nil {
		return e
	}
	if p != j.pin {
		return fmt.Errorf("source index changed during conversion. Inspect again")
	}
	return import079Quiet(j.source)
}
