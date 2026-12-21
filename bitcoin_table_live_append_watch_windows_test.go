package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestTableLiveNamedNotifications(t *testing.T) {
	for _, damage := range []bool{false, true} {
		dir := t.TempDir()
		part := filepath.Join("data", "7")
		if err := os.MkdirAll(filepath.Join(dir, part), 0700); err != nil {
			t.Fatal(err)
		}
		write := func(path string) {
			if err := os.WriteFile(filepath.Join(dir, path), []byte("hello world"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		other := filepath.Join(part, "other.bin")
		write(other)
		watch := openLiveAppendWatch(dir)
		if watch == nil {
			t.Skip("filesystem does not provide change events")
		}
		temp := filepath.Join(part, ".gateway-new.tmp")
		out := filepath.Join(part, "7abc.bin")
		write(temp)
		if err := os.Rename(filepath.Join(dir, temp), filepath.Join(dir, out)); err != nil {
			watch.close()
			t.Fatal(err)
		}
		if damage {
			rewriteSegmentSameTime(t, filepath.Join(dir, other), 3)
		}
		fence := ".gateway-fence.tmp"
		write(fence)
		proved := watch.matches(fence, map[string]bool{temp: true, out: true})
		watch.close()
		if proved == damage {
			t.Fatalf("unrelated modification %t, proved %t", damage, proved)
		}
	}
}

func TestTableLiveAppendGuardAcrossPage(t *testing.T) {
	a := segmentFindFixture(t)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	last := 47
	if source := os.Getenv("GATEWAY_QA_HEADER_FILE"); source != "" {
		f, e := os.Open(source)
		if e != nil {
			t.Fatal(e)
		}
		last = tableSegmentPageSize
		headers = make([]byte, (last+1)*80)
		_, e = io.ReadFull(f, headers)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if err = os.WriteFile(a.headersPath, headers, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := newTableSegments(a)
	h := http.NewServeMux()
	h.HandleFunc(tableLiveRoute, s.handle)
	h.HandleFunc(tableSegmentsRoute, s.handle)
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	pin.live = true
	for _, digit := range "0123456789abcdef" {
		if err = os.MkdirAll(filepath.Join(pin.segmentsDir(), "data", string(digit)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var status tableSegmentStatus
	var first string
	for height := 0; height <= last; height++ {
		if height == 8 {
			s.verifyBudget = 1
		}
		status = liveCall(t, h, liveAppendBody(headers, 0, height, []string{"header"}, status.Revision), 200)
		if height == 0 {
			head, err := pin.readHead(status.ID)
			if err != nil {
				t.Fatal(err)
			}
			first = pin.segmentBlobPath(head.Tail[0].Hash)
			if s.checks[status.ID].seal.headers == nil {
				t.Skip("filesystem lacks persistent notifications")
			}
		}
		if status.State != "ready" || status.Through != int64(height) {
			t.Fatalf("height %d: %+v", height, status)
		}
	}
	t.Logf("saved %d chunks with a one-byte recheck budget after warmup", last+1)
	rewriteSegmentSameTime(t, first, 30)
	scanRequest(t, h, status, "&scope=scan&height=1", 409)
	if got := liveList(t, h); len(got.Sources) != 1 || got.Sources[0].State == "ready" {
		t.Fatal("old source damage ignored", got)
	}
}
