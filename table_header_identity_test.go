package main

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

// The child shares both coordinates of its parent. Verify both lookup routes
// after reopening storage, without manufacturing an ordinal for the header.
func TestTableHeaderInheritedIdentity(t *testing.T) {
	a, raw := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	run := createSegment(t, h, 0, 2, []string{"header"})
	run = segmentCall(t, h, segmentLimit(run, 3), 200)
	h = indexInterfaceHandler(a)
	run = segmentCall(t, h, resumeBatch(run, 32), 200)
	for n := 0; n < 3; n++ {
		b := raw[80*n : 80*(n+1)]
		digest := hash256(b)
		hash := reverseHex(digest[:])
		u := binary.LittleEndian.Uint32
		expected := bitcoinRow{"height": float64(n), "block_hash": hash, "version": float64(int32(u(b))), "previous_hash": reverseHex(b[4:36]), "merkle_root": reverseHex(b[36:68]), "timestamp": float64(u(b[68:])), "bits": float64(u(b[72:])), "nonce": float64(u(b[76:]))}
		for _, selector := range []string{fmt.Sprintf("height=%d", n), "hash=" + hash} {
			got := scanRequest(t, h, run, "&scope=scan&"+selector, 200)
			delete(got.Header, "header_hex")
			if got.Height != int64(n) || got.Selected != hash || !reflect.DeepEqual(got.Header, expected) {
				t.Fatalf("%s header %#v vs %#v", selector, got.Header, expected)
			}
		}
	}
}

func TestTableHeaderInheritedView(t *testing.T) {
	a, headers := tableBodyFixture(t, 0)
	h := indexInterfaceHandler(a)
	head := liveCall(t, h, liveAppendBody(headers, 0, 2, []string{"header"}, ""), 200)
	if head.Bytes != int64(headerViewSize) {
		t.Fatalf("expected receipt only: %v", head)
	}
	b := &app{dataDir: a.dataDir, headersPath: a.headersPath}
	h = indexInterfaceHandler(b)
	head = liveCall(t, h, head.step("resume"), 200)
	if head.State != "ready" {
		t.Fatal(head)
	}
	got := scanRequest(t, h, head, "&scope=scan&height=1", 200)
	if got.Header["version"] != float64(1) {
		t.Fatal(got.Header)
	}
	rewriteSegmentSameTime(t, a.headersPath, 90)
	h = indexInterfaceHandler(&app{dataDir: a.dataDir, headersPath: a.headersPath})
	if after := liveCall(t, h, head.step("resume"), 200); after.State == "ready" {
		t.Fatal("stale view accepted")
	}
}
