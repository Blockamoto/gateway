package main

import (
	"os"
	"syscall"
)

// Even a deduplicated reparse point can appear regular on Windows. Use the
// file attributes on the pinned handle instead of traversing all ancestors.
func windowRegularFile(info os.FileInfo) bool {
	attributes, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && info.Mode().IsRegular() && attributes.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
