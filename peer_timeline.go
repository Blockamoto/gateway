package main

import (
	"sort"
	"time"
)

// Display only. A peer version message never establishes an index target,
// coverage, chain selection or a block request. Bound unsolicited claims using
// a known mainnet era and a generous year of drift around ten-minute spacing.
func peerTimelineEstimate(heights []int64, now time.Time) int64 {
	expected := int64(840000) + (now.Unix()-1713571767)/600
	valid := make([]int64, 0, len(heights))
	for _, h := range heights {
		if h >= 840000 && h >= expected-52560 && h <= expected+52560 {
			valid = append(valid, h)
		}
	}
	if len(valid) == 0 {
		return -1
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i] < valid[j] })
	// Lower median never extrapolates between a lagging node and a high outlier.
	return valid[(len(valid)-1)/2]
}

func (a *app) displayHeaderStatus() appStatus {
	st := a.getStatus()
	n := a.network
	if n == nil {
		return st
	}
	n.mu.Lock()
	heights := make([]int64, 0, len(n.sessions))
	for _, s := range n.sessions {
		if s != nil && s.peer != nil && !s.retired && s.view.State == "connected" && s.transportEligibleLocked(false) {
			heights = append(heights, s.view.TargetHeight)
		}
	}
	n.mu.Unlock()
	st.HeaderTargetHeight, st.HeaderTargetSource = 0, ""
	if h := peerTimelineEstimate(heights, time.Now()); h > st.HeaderHeight {
		st.HeaderTargetHeight, st.HeaderTargetSource = h, "Connected Bitcoin peers (unverified estimate)"
	}
	return st
}
