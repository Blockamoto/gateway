//go:build !windows

package cleanup

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

type Lock struct {
	root   string
	f      *os.File
	closed bool
}

func AcquireForMove(root string) (*Lock, error) { return Acquire(root) }

func Acquire(root string) (*Lock, error) {
	if runtime.GOOS == "android" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		return acquireAppProfile(home, root)
	}
	root, e := safeRoot(root)
	if e != nil {
		return nil, e
	}
	path := filepath.Join(root, LockName)
	if e = checkAncestors(path); e != nil {
		return nil, e
	}
	return lockFile(root, path, os.O_CREATE|os.O_RDWR)
}

// The Android activity starts this process in getFilesDir(). Its parent
// directories can be inaccessible to apps. Anchor the lock to the actual
// working directory and accept only its fixed, non-linked profile child.
func acquireAppProfile(home, root string) (*Lock, error) {
	if !filepath.IsAbs(home) || home == "/" || root != filepath.Join(home, "blocks-on-demand-data") {
		return nil, fmt.Errorf("invalid app profile")
	}
	dir, err := os.Lstat(home)
	if err != nil {
		return nil, err
	}
	cwd, err := os.Stat(".")
	if err != nil {
		return nil, err
	}
	if !dir.IsDir() || !os.SameFile(dir, cwd) {
		return nil, fmt.Errorf("invalid app directory")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("invalid app profile directory")
	}
	return lockFile(root, filepath.Join(root, LockName), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW)
}

func lockFile(root, path string, flags int) (*Lock, error) {
	f, e := os.OpenFile(path, flags, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("profile is in use: %w", e)
	}
	return &Lock{root: root, f: f}, nil
}
func (l *Lock) Close() error {
	if l == nil || l.closed {
		return nil
	}
	l.closed = true
	return l.f.Close()
}
func isReparse(string) bool     { return false }
func processAlive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }
