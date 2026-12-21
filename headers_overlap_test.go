package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHeaderOverlapLocatorScope(t *testing.T) {
	a, _, bodies := readyFixture(t, 120)
	get := func(c, h headerOverlapPoint) ([]byte, map[[32]byte]int64, error) {
		return makeChainLocatorWithOverlap(a.headersPath, c, h)
	}
	ordinary, pos, err := makeChainLocator(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	var anchor headerOverlapPoint
	for i := 1; i < 110; i++ {
		hash := hash256(bodies[i][:80])
		if _, found := pos[hash]; !found {
			anchor = headerOverlapPoint{height: int64(i), hash: hash}
			break
		}
	}
	if anchor.height == 0 {
		t.Fatal("need a position outside normal locators")
	}
	wire, after, err := get(headerOverlapPoint{}, anchor)
	if err != nil || after[anchor.hash] != anchor.height || len(after) != len(pos)+1 {
		t.Fatalf("missing anchor %v", err)
	}
	locs, _, err := parseChainLocator(wire)
	if err != nil || len(locs) != len(after) {
		t.Fatal("ambiguous locator", err)
	}
	var last int64 = 121
	for _, id := range locs {
		found := false
		for k, height := range after {
			if reverseHex(k[:]) == id {
				if height >= last {
					t.Fatal("locator order changed", height, last)
				}
				last = height
				found = true
				break
			}
		}
		if !found {
			t.Fatal("missing locator hash")
		}
	}
	if last != 0 {
		t.Fatal("missing genesis")
	}
	for _, h := range []int{0, 120, 119, 118} {
		same, _, e := get(headerOverlapPoint{}, headerOverlapPoint{int64(h), hash256(bodies[h][:80])})
		if e != nil || !bytes.Equal(same, ordinary) {
			t.Fatal("existing locator duplicated", h, e)
		}
	}
	cursor, _, e := get(anchor, headerOverlapPoint{})
	if e != nil || !bytes.Equal(cursor[5:37], anchor.hash[:]) {
		t.Fatal("wrong prefix locator")
	}
	changed := anchor
	changed.hash[0] ^= 1
	if _, _, e = get(changed, headerOverlapPoint{}); e == nil {
		t.Fatal("stale cursor accepted")
	}
	if wire, _, e = get(headerOverlapPoint{}, changed); e != nil || !bytes.Equal(wire, ordinary) {
		t.Fatal("used stale overlap", e)
	}
	// Test real file changes, not only a different hint.
	raw, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	raw[anchor.height*80+20] ^= 1
	if e = os.WriteFile(a.headersPath, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if wire, _, e = get(headerOverlapPoint{}, anchor); e != nil || !bytes.Equal(wire, ordinary) {
		t.Fatal("reused replaced header", e)
	}
	if _, _, e = get(anchor, headerOverlapPoint{}); e == nil {
		t.Fatal("missing change during walk")
	}
}
func TestHeaderOverlapRequiresExactValidatedBytes(t *testing.T) {
	a, _, bs, raw := tablePeerFixture(t)
	page := [][]byte{bs[2][:80], bs[3][:80], bs[4][:80]}
	match := func(ctx context.Context, count, parent int64, b [][]byte) (bool, error) {
		return a.matchSelectedHeaders(ctx, count, parent, b)
	}
	ctx := context.Background()
	if ok, e := match(ctx, 7, 1, page); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if ok, e := match(ctx, 7, 5, page); ok || e != nil {
		t.Fatal("extension shortcut")
	}
	for i := range page {
		alt := slices.Clone(page)
		alt[i] = bytes.Clone(page[i])
		alt[i][36] ^= 1
		if ok, e := match(ctx, 7, 1, alt); ok || e != nil {
			t.Fatal("fork shortcut", i, e)
		}
	}
	if ok, e := match(ctx, 8, 1, page); ok || e == nil {
		t.Fatal("changed file length")
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if ok, e := match(stop, 7, 1, page); ok || !errors.Is(e, context.Canceled) {
		t.Fatal("cancel ignored", e)
	}
	// Even exact bytes cannot make a damaged local chain valid.
	raw[3*80+76] ^= 1
	if e := os.WriteFile(a.headersPath, raw, 0600); e != nil {
		t.Fatal(e)
	}
	page[1] = raw[240:320]
	if ok, e := match(ctx, 7, 1, page); ok || e == nil {
		t.Fatal("damaged matching block accepted", e)
	}
	if e := os.Truncate(a.headersPath, 6*80+79); e != nil {
		t.Fatal(e)
	}
	if _, _, e := makeChainLocator(a.headersPath); e == nil {
		t.Fatal("short file used")
	}
	if ok, e := match(ctx, 7, 1, page); ok || e == nil {
		t.Fatal("short file matched")
	}
}

func runOverlapExchange(t *testing.T, a *app, peer net.Conn, pages [][][]byte) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.syncIndependentHeaders(ctx) }()
	for i, page := range pages {
		msg, err := readMessage(peer)
		if err != nil || msg.command != "getheaders" {
			t.Fatal("expected locator", i, err)
		}
		if i == 1 {
			tail := pages[0][len(pages[0])-1]
			last := hash256(tail)
			if !bytes.Equal(msg.payload[5:37], last[:]) {
				t.Fatal("did not continue at last match")
			}
			if _, e := os.Stat(a.headersPath + ".candidate"); !os.IsNotExist(e) {
				t.Fatal("duplicated common history", e)
			}
		}
		payload := encodeVarInt(uint64(len(page)))
		for _, header := range page {
			payload = append(payload, header...)
			payload = append(payload, 0)
		}
		if e := writeMessage(peer, "headers", payload); e != nil {
			t.Fatal(e)
		}
	}
	select {
	case e := <-done:
		return e
	case <-ctx.Done():
		t.Fatal("sync did not terminate")
	}
	return nil
}
func TestHeaderOverlapLaterDivergence(t *testing.T) {
	for _, mode := range []string{"older", "invalid", "changedParent", "extension", "fullTip"} {
		t.Run(mode, func(t *testing.T) {
			a, peer, bodies := readyFixture(t, 9)
			original, err := os.ReadFile(a.headersPath)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Truncate(a.headersPath, 7*80); err != nil {
				t.Fatal(err)
			}
			a.primeHeaderStatus()
			page := func(start, end int) [][]byte {
				var b [][]byte
				for i := start; i <= end; i++ {
					b = append(b, bodies[i][:80])
				}
				return b
			}
			pages := [][][]byte{page(1, 3)}
			want := 7
			switch mode {
			case "older":
				pages = append(pages, nil)
			case "invalid":
				bad := bytes.Clone(bodies[4][:80])
				bad[76] ^= 1
				pages = append(pages, [][]byte{bad})
			case "changedParent":
				pages = append(pages, page(2, 3))
			case "extension":
				pages = append(pages, page(4, 9), nil)
				want = 10
			case "fullTip":
				pages = append(pages, page(4, 6), page(7, 9), nil)
				want = 10
			}
			err = runOverlapExchange(t, a, peer, pages)
			if mode == "invalid" || mode == "changedParent" {
				if err == nil {
					t.Fatal("accepted invalid branch")
				}
				if mode == "changedParent" && !strings.Contains(err.Error(), "changed branch") {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(a.headersPath)
			if err != nil || !bytes.Equal(saved, original[:want*80]) || a.getStatus().HeaderCount != int64(want) {
				t.Fatal("wrong chain retained", err)
			}
			if _, e := os.Stat(a.headersPath + ".candidate"); !os.IsNotExist(e) {
				t.Fatal("candidate left behind", e)
			}
		})
	}
}
