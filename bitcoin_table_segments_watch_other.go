//go:build !linux && !windows

package main

// A missing change detector never authorizes reuse of a digest.
type segmentSignal int

func watchSegmentDirectory(string, bool) (segmentSignal, bool) { return 0, false }
func (n segmentSignal) clean() bool                            { return false }
func (n segmentSignal) close()                                 {}
