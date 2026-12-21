package main

import (
	"fmt"
	"testing"
	"time"
)

func TestRawRangeLegacyTableAlreadySaved(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	h := indexInterfaceHandler(a)
	segment := createSegment(t, h, 0, 1, []string{"header", "block"})
	segment = segmentCall(t, h, segment.step("advance"), 200)
	if segment.State != "ready" {
		t.Fatal(segment)
	}
	b := withoutNativeSources(t, a, 0, 1)
	defer b.closeRawRange()
	q := rawRunRequest(t, b, 0, 1)
	rawRangePost(t, b, "run", q, 200)
	done := rawRangeWait(t, b, "complete")
	if done.Through != 1 {
		t.Fatal(done)
	}
	for i := int64(0); i < 2; i++ {
		rawWindowReceipt(t, b, i, nil)
	}
}

func TestRawLeadSharedRequestsAhead(t *testing.T) {
	a, peer, blocks, _ := tablePeerFixture(t)
	_, h := tablePeerRoutes(a)
	seg := createSegment(t, h, 1, 6, []string{"header", "transactions"})
	finished := make(chan error, 1)
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	go func() {
		// Enforce parallelism by withholding every response until the complete
		// request allowance arrives. A serial worker would deadlock here.
		targets := map[string]bool{}
		for i := 1; i <= 4; i++ {
			targets[string(sessionRepairBlockRequest(blocks[i]))] = true
		}
		for len(targets) > 0 {
			m, err := readMessage(peer)
			if err != nil {
				finished <- err
				return
			}
			if m.command != "getdata" || !targets[string(m.payload)] {
				finished <- fmt.Errorf("unexpected request")
				return
			}
			delete(targets, string(m.payload))
		}
		for i := 4; i > 0; i-- {
			if err := writeMessage(peer, "block", blocks[i]); err != nil {
				finished <- err
				return
			}
		}
		finished <- nil
	}()
	first := segmentCall(t, h, sharedStep(seg.step("advance"), 1, 6), 200)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if first.Through != 4 {
		t.Fatal(first)
	}
	for i := int64(1); i <= 6; i++ {
		tablePeerNoRaw(t, a, i)
	}
}
