//go:build !linux

package main

func openTxChangeWatch(path string) liveAppendWatch { return openLiveAppendWatch(path) }
