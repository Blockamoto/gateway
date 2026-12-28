//go:build linux || darwin || freebsd

package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func stateSystemResources() (uint64, uint64) {
	limit := uint64(256)
	var r syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &r) == nil && r.Cur > 0 {
		limit = uint64(r.Cur)
	}
	if runtime.GOOS != "linux" {
		return 0, limit
	}
	var available uint64
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for line := range strings.Lines(string(data)) {
			if !strings.HasPrefix(line, "MemAvailable:") {
				continue
			}
			if fields := strings.Fields(line); len(fields) == 3 && fields[2] == "kB" {
				if n, err := strconv.ParseUint(fields[1], 10, 54); err == nil {
					available = n << 10
				}
			}
			break
		}
	}
	// A container can have a much smaller memory allowance than its host.
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil && n > 0 {
			available = min(available, n)
		}
	}
	return available, limit
}
