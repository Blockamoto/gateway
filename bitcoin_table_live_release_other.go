//go:build !windows

package main

import "os"

func windowRegularFile(info os.FileInfo) bool {
	return info.Mode().IsRegular()
}
