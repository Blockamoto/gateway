//go:build !windows

package main

// No trustworthy filename stream on this build. Keep normal chunk verification.
func openLiveAppendWatch(string) liveAppendWatch { return nil }
