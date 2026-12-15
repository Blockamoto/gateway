//go:build darwin || linux || freebsd

package main

import (
	"errors"
	"syscall"
)

func tableSpaceError(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

func tableAvailableSpace(path string) (uint64, error) {
	var info syscall.Statfs_t
	if err := syscall.Statfs(path, &info); err != nil {
		return 0, err
	}
	if info.Bavail <= 0 || info.Bsize <= 0 {
		return 0, nil
	}
	return uint64(info.Bavail) * uint64(info.Bsize), nil
}
