package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"./internal/updateapply"
)

// Localhost tools with no browser headers are supported. Browsers and the
// loopback name bridge must agree on the request origin. An intermediate
// localhost proxy must not make a remote request look local.
func localTableRequest(r *http.Request) bool {
	if !safeLocalRequest(r) {
		return false
	}
	for _, key := range []string{"Origin", "Sec-Fetch-Site", "X-Gateway-On-Demand-Host", "Content-Type"} {
		if len(r.Header.Values(key)) > 1 {
			return false
		}
	}
	if len(r.Header.Values("Forwarded")) != 0 {
		return false
	}
	for _, key := range []string{"X-Forwarded-For", "X-Real-IP"} {
		for _, value := range r.Header.Values(key) {
			for _, ip := range strings.Split(value, ",") {
				if !net.ParseIP(strings.TrimSpace(ip)).IsLoopback() {
					return false
				}
			}
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin":
	case "none":
		return r.Method == http.MethodGet
	default:
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		host := r.Host
		if bridge := r.Header.Get("X-Gateway-On-Demand-Host"); bridge != "" {
			if !validGatewayHost(bridge) {
				return false
			}
			host = bridge
		}
		scheme := "http://"
		if r.TLS != nil {
			scheme = "https://"
		}
		if origin != scheme+host {
			return false
		}
	}
	return true
}

// Capture the selected directory's identity as well as its path. A removable
// drive can be reconnected under the old name while the inputs are being read.
type tableStorePin struct {
	legacyTransactions bool
	book               *transactionsBook
	txWrite            *txRangeWrite
	resultEdit         *resultEdit
	txFields           bool
	expiring           bool // small range parts for selections with a rolling lifetime
	programs           indexBindings
	roles              indexBindings // public Timeline consumers, independent of private recipe runs
	namespace          string
	app                *app
	path               string
	info               os.FileInfo
	live               bool
	space              func(string) (uint64, error)
	// An append may bridge a directory guard across its own atomic writes.
	// This observer never authorizes a write or changes its destination.
	observeTemp func(path, name string)
}

const tableStoreHeadroom = 1 << 20

var errTableStoreFull = errors.New("insufficient space")

func (p tableStorePin) checkSpace(dir string, size int64) error {
	space := p.space
	if space == nil {
		space = tableAvailableSpace
	}
	free, err := space(dir)
	if err != nil {
		return fmt.Errorf("cannot check the index folder's free space: %w", err)
	}
	// Leave room for directory and filesystem bookkeeping. The write and
	// sync must still succeed if another process consumes the free space.
	if size < 0 || uint64(size)+tableStoreHeadroom > free {
		return fmt.Errorf("%w for a %d-byte replacement in the index folder (%d bytes available)", errTableStoreFull, size, free)
	}
	return nil
}

func tableStorageFull(err error) bool {
	return errors.Is(err, errTableStoreFull) || tableSpaceError(err)
}

func (a *app) pinTableStoreLocked() (tableStorePin, error) {
	var pin tableStorePin
	root, err := a.tableIndexRoot()
	if err != nil {
		return pin, err
	}
	folder, err := os.Open(root)
	if err != nil {
		return pin, err
	}
	defer folder.Close()
	info, err := folder.Stat()
	if err != nil {
		return pin, err
	}
	namespace, err := tableNamespace(root)
	if err != nil {
		return pin, err
	}
	pin = tableStorePin{app: a, path: root, info: info, namespace: namespace}
	pin.legacyTransactions = pin.oldTransactionPages()
	if pin.legacyTransactions && pin.namespace == timelineNamespace {
		if _, e := os.Lstat(pin.transactionsRoot()); !errors.Is(e, os.ErrNotExist) {
			return tableStorePin{}, fmt.Errorf("both the earlier stores and the Transactions index are present. Restore one consistent index directory before opening it")
		}
	}
	return pin, nil
}

func (p tableStorePin) check() error {
	current, err := p.app.pinTableStoreLocked()
	if err != nil {
		return err
	}
	if p.legacyTransactions != current.legacyTransactions || p.namespace != current.namespace || p.path != current.path || !os.SameFile(p.info, current.info) {
		return fmt.Errorf("the selected index folder changed. Reopen it before saving")
	}
	return nil
}

func (p tableStorePin) writable() error {
	if p.namespace != timelineNamespace {
		return fmt.Errorf("older Table files are read-only. Use a fresh Gateway profile to save new fields")
	}
	return p.check()
}

func (p tableStorePin) save(ctx context.Context, path string, data []byte) error {
	return p.publish(ctx, path, int64(len(data)), func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// The caller holds gatewayIndexFolderMu until replacement. Create only the
// relative index directories under the pinned root. Never recreate a missing
// mount or change the old file before a complete replacement has been synced.
func (p tableStorePin) publish(ctx context.Context, path string, size int64, write func(io.Writer) error) error {
	return p.publishMeasured(ctx, path, size, func() int64 { return size }, write)
}

// Page compression can change a file's size during a single streaming merge.
// Reserve its upper bound, verify the writer's count against the file, and
// charge only the actual bytes once the rename is visible.
func (p tableStorePin) publishMeasured(ctx context.Context, path string, size int64, measured func() int64, write func(io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.writable(); err != nil {
		return err
	}
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	relative, err := filepath.Rel(p.path, path)
	if err != nil || !filepath.IsLocal(relative) || !strings.HasPrefix(relative, filepath.Join(timelineNamespace, tableFieldDirectory)+string(filepath.Separator)) {
		return fmt.Errorf("invalid saved Table destination")
	}
	root, err := os.OpenRoot(p.path)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Stat("."); err != nil || !os.SameFile(p.info, info) {
		return fmt.Errorf("the index folder was replaced")
	}
	subdir := filepath.Dir(relative)
	if err = root.MkdirAll(subdir, 0700); err != nil {
		return err
	}
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	for parent := filepath.Dir(dir); ; parent = filepath.Dir(parent) {
		if err = syncDirectory(parent); err != nil {
			return err
		}
		if parent == p.path || parent == filepath.Dir(parent) {
			break
		}
	}
	if err = p.checkSpace(dir, size); err != nil {
		return err
	}
	ticket, err := p.app.reserveIndex(ctx, p.path, size, 0)
	if err != nil {
		return err
	}
	var delta int64
	defer func() { ticket.finish(delta) }()
	before := existingSize(path)
	destination, err := root.OpenRoot(subdir)
	if err != nil {
		return err
	}
	defer destination.Close()
	name := ".gateway-" + rand.Text() + ".tmp"
	if p.observeTemp != nil {
		p.observeTemp(path, name)
	}
	file, err := destination.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer destination.Remove(name)
	var written int64
	if err = write(file); err == nil {
		written = measured()
		var info os.FileInfo
		if info, err = file.Stat(); err == nil && (written < 0 || written > size || info.Size() != written) {
			err = io.ErrShortWrite
		}
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = p.check(); err != nil {
		return err
	}
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	current, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if opened, err := destination.Stat("."); err != nil || !os.SameFile(opened, current) {
		return fmt.Errorf("the index subfolder changed while saving")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = destination.Rename(name, filepath.Base(path)); err != nil {
		return err
	}
	delta = written - before
	return syncDirectory(dir)
}
