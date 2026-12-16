package main

import (
	"testing"
	"time"
)

func TestPeerTimelineEstimate(t *testing.T) {
	now := time.Unix(1713571767+130000*600, 0)
	for _, tc := range []struct {
		in   []int64
		want int64
	}{
		{nil, -1}, {[]int64{-1, 0, 5000, 2147483647}, -1}, {[]int64{970000}, 970000},
		{[]int64{999999, 970001, 970000, 5000}, 970001}, {[]int64{970000, 999999}, 970000},
	} {
		if got := peerTimelineEstimate(tc.in, now); got != tc.want {
			t.Fatalf("%v got %d", tc, got)
		}
	}
}
func TestPeerTimelineDisplayOnly(t *testing.T) {
	h := int64(840000) + (time.Now().Unix()-1713571767)/600
	s := &bitcoinSession{peer: &peerConn{services: nodeNetworkService}, view: networkPeerView{State: "connected", TargetHeight: h}}
	a := &app{dataDir: t.TempDir(), network: &bitcoinNetwork{sessions: map[string]*bitcoinSession{"peer": s}}}
	if got := a.displayHeaderStatus(); got.HeaderTargetHeight != h || a.getStatus().HeaderTargetHeight != 0 {
		t.Fatal(got)
	}
	a.status.HeaderHeight = h + 1
	if a.displayHeaderStatus().HeaderTargetHeight != 0 {
		t.Fatal("stale estimate")
	}
	a.status.HeaderHeight = 0
	s.retired = true
	if a.displayHeaderStatus().HeaderTargetHeight != 0 {
		t.Fatal("retired estimate")
	}
}
