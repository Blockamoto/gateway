//go:build !windows && !linux && !darwin && !freebsd

package main

func stateSystemResources() (uint64, uint64) { return 0, 256 }
