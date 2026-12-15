//go:build !windows && !darwin && !linux && !freebsd

package main

func tableSpaceError(error) bool { return false }

// Other systems still rely on the checked temp-file write and Sync.
// No target is replaced if either reports insufficient space.
func tableAvailableSpace(path string) (uint64, error) {
	return ^uint64(0), nil
}
