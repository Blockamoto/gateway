//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

func import079ReadLock(p string) (*os.File, error) {
	f, e := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}
func import079Link(_ string, st os.FileInfo) bool { return st.Mode()&os.ModeSymlink != 0 }
func import079Unique(p string, st os.FileInfo) error {
	x, ok := st.Sys().(*syscall.Stat_t)
	if !ok || x.Nlink != 1 {
		return fmt.Errorf("linked destination file: %s", p)
	}
	return nil
}
