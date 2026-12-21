package main

// Opt-in network-normalized comparison. Reads only committed public block
// payloads and a checked QA header prefix. Gateway stores everything it
// receives in the ordinary TempDir test app. No sockets or external traffic.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

type perfLinkGate struct {
	mu       sync.Mutex
	next     time.Time
	rate     int64
	variable bool
	volume   int64
}

// Repeat one rate profile every 128 MiB of traffic, independent of wall
// time, so both executables get identical link budgets for the same bytes.
// Extra traffic from a failed attempt still consumes the shared link.
func perfWireTime(at, n, rate int64, variable bool) time.Duration {
	if rate <= 0 {
		return 0
	}
	if !variable {
		return time.Duration(n * int64(time.Second) / rate)
	}
	const step = 32 << 20
	speeds := [4]int64{11_000_000, 6_000_000, 9_000_000, 11_000_000}
	var total time.Duration
	for n > 0 {
		part := min(n, step-at%step)
		total += time.Duration(part * int64(time.Second) / speeds[(at/step)%4])
		at += part
		n -= part
	}
	return total
}
func (g *perfLinkGate) take(n int) {
	if g.rate <= 0 {
		return
	}
	g.mu.Lock()
	dt := perfWireTime(g.volume, int64(n), g.rate, g.variable)
	g.volume += int64(n)
	now := time.Now()
	// Never save unused capacity between bursts. Absorb only timer jitter.
	if g.next.Before(now.Add(-min(dt/4, 500*time.Microsecond))) {
		g.next = now
	}
	g.next = g.next.Add(dt)
	next := g.next
	g.mu.Unlock()
	time.Sleep(time.Until(next))
}

type perfLinkWriter struct {
	net.Conn
	shared *perfLinkGate
	local  perfLinkGate
}

func (w *perfLinkWriter) Write(p []byte) (int, error) {
	if len(p) <= 24 {
		return w.Conn.Write(p)
	}
	sent := 0
	for len(p) > 0 {
		n := min(len(p), 32<<10)
		w.local.take(n)
		w.shared.take(n)
		count, e := w.Conn.Write(p[:n])
		sent += count
		if e != nil {
			return sent, e
		}
		if count != n {
			return sent, io.ErrShortWrite
		}
		p = p[n:]
	}
	return sent, nil
}
func perfLinkBody(t *testing.T, dir string, h int64, hdr []byte) []byte {
	t.Helper()
	var row [128]byte
	read := func(file string, at int64, b []byte) {
		f, e := os.Open(filepath.Join(dir, file))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if _, e = f.ReadAt(b, at); e != nil {
			t.Fatal(e)
		}
	}
	read(fmt.Sprintf("catalog%08d.dat", h/4096), 128*(h%4096), row[:])
	if string(row[:4]) != "GWC3" || binary.LittleEndian.Uint64(row[4:]) != uint64(h) || crc32.ChecksumIEEE(row[:124]) != binary.LittleEndian.Uint32(row[124:]) {
		t.Fatal("catalog integrity", h)
	}
	file, off, size := binary.LittleEndian.Uint32(row[76:]), binary.LittleEndian.Uint64(row[80:]), binary.LittleEndian.Uint32(row[88:])
	if size < 81 || size > 4_000_000 || off > 128<<20 || off+52+uint64(size) > 128<<20 {
		t.Fatal("block extent", h)
	}
	buf := make([]byte, size+52)
	read(fmt.Sprintf("blk%08d.dat", file), int64(off), buf)
	hash := hash256(hdr)
	raw := buf[52:]
	sha := sha256.Sum256(raw)
	if string(buf[:8]) != "GWRAW3\r\n" || binary.LittleEndian.Uint32(buf[8:]) != size || binary.LittleEndian.Uint64(buf[12:]) != uint64(h) || !bytes.Equal(hash[:], row[12:44]) || !bytes.Equal(hash[:], buf[20:52]) || !bytes.Equal(raw[:80], hdr) || !bytes.Equal(sha[:], row[92:124]) {
		t.Fatal("frame or chain identity", h)
	}
	return raw
}

func TestPerfRawLink(t *testing.T) {
	mode := os.Getenv("GATEWAY_PERF_SHAPE")
	if mode == "" {
		t.Skip("set opt-in raw link fixture and shape")
	}
	first := int64(809952)
	if from := os.Getenv("GATEWAY_PERF_FIRST"); from != "" {
		value, e := strconv.ParseInt(from, 10, 32)
		if e != nil || value < 1 || value > 1_100_000 {
			t.Fatal("start")
		}
		first = value
	}
	count, e := strconv.Atoi(os.Getenv("GATEWAY_PERF_COUNT"))
	if e != nil || count < 4 || count > 192 {
		t.Fatal("fixture length 4..192")
	}
	last := first + int64(count) - 1
	hz := int(8)
	capMB := int64(10)
	var slow bool
	var delay time.Duration
	switch mode {
	case "single":
		hz = 1
		capMB = 5
	case "pool", "variable":
		hz = 10
		capMB = 11
		delay = 750 * time.Millisecond
	case "tail":
		hz = 10
		capMB = 11
		delay = 3500 * time.Millisecond
	case "distant":
		hz = 10
		capMB = 32
	case "limited":
		capMB = 4
	case "steady":
		capMB = 8
	case "fast":
		capMB = 32
	case "local":
		capMB = 0
	case "asymmetric":
		slow = true
	case "delayed":
		capMB = 12
		delay = 1650 * time.Millisecond
	case "bursty":
		capMB = 24
		delay = 1600 * time.Millisecond
	case "low":
		capMB = 5
		delay = 1700 * time.Millisecond
	case "wide":
		capMB = 80
	default:
		t.Fatal("unknown shape")
	}
	dir := os.Getenv("GATEWAY_PERF_SEGMENTS")
	if !filepath.IsAbs(dir) {
		t.Fatal("missing committed fixture")
	}
	headers, e := os.Open(os.Getenv("GATEWAY_QA_HEADER_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	defer headers.Close()
	hdr := make([]byte, (last+1)*80)
	if _, e := io.ReadFull(headers, hdr); e != nil {
		t.Fatal(e)
	}
	a := independentTestApp(t)
	a.settingsMu.Lock()
	a.settings.Onboarded = true
	a.settingsMu.Unlock()
	if err := os.WriteFile(a.headersPath, hdr, 0600); err != nil {
		t.Fatal(err)
	}
	a.primeHeaderStatus()
	// Use the ordinary inventory state, not a fabricated completed range.
	a.rawCoverageState()
	bodies := make([][]byte, count)
	index := map[[32]byte]int{}
	size := 0
	sum := sha256.New()
	for i := range bodies {
		h := first + int64(i)
		b := perfLinkBody(t, dir, h, hdr[h*80:h*80+80])
		bodies[i] = b
		index[hash256(b[:80])] = i
		sum.Write(b)
		size += len(b)
	}
	if len(index) != count {
		t.Fatal("duplicate fixture")
	}
	tip := hash256(bodies[count-1][:80])
	guard := func() error {
		target, e := a.blockHashTarget(last)
		if e != nil || !target.LocalHeader || target.HashRaw != tip {
			return fmt.Errorf("pin mismatch %d", last)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	gate := &perfLinkGate{rate: capMB * 1_000_000, variable: mode == "variable"}
	var wg sync.WaitGroup
	errs := make(chan error, hz*2)
	type job struct {
		index int
		at    time.Time
	}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	for i := 0; i < hz; i++ {
		local, remote := net.Pipe()
		s := sessionRepairManaged(t, a, local, fmt.Sprintf("127.0.0.1:%d", 60120+i))
		a.network.mu.Lock()
		s.peer.services = nodeNetworkService | nodeWitnessService
		a.network.mu.Unlock()
		w := &perfLinkWriter{Conn: remote, shared: gate}
		if slow {
			w.local.rate = []int64{420000, 920000, 1300000, 2100000, 2200000, 2800000, 4000000, 3500000}[i]
		}
		if mode == "pool" || mode == "variable" {
			w.local.rate = []int64{480000, 810000, 1050000, 1480000, 1500000, 1680000, 2400000, 3000000, 3500000, 3200000}[i]
		}
		q := make(chan job, 20)
		wg.Add(2)
		go func() {
			defer wg.Done()
			defer close(q)
			for {
				msg, e := readMessage(remote)
				if e != nil {
					return
				}
				if msg.command != "getdata" || len(msg.payload) != 37 {
					errs <- fmt.Errorf("invalid peer request")
					return
				}
				j, ok := index[[32]byte(msg.payload[5:])]
				if !ok {
					errs <- fmt.Errorf("outside range")
					return
				}
				due := time.Now().Add(time.Duration(40+(j*13)%43) * time.Millisecond)
				if mode == "distant" {
					due = due.Add(210 * time.Millisecond)
				}
				if j%25 == 0 && j < count-10 {
					due = due.Add(delay)
				}
				select {
				case q <- job{j, due}:
				case <-ctx.Done():
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			defer remote.Close()
			for req := range q {
				if dt := time.Until(req.at); dt > 0 {
					select {
					case <-time.After(dt):
					case <-ctx.Done():
						return
					}
				}
				if e := writeMessage(w, "block", bodies[req.index]); e != nil {
					return
				}
			}
		}()
		t.Cleanup(func() { remote.Close() })
	}
	runtime.GC()
	d := a.network.blockDownloader()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	lastAck := started
	longest := time.Duration(0)
	current := first
	err := a.retainRawWindow(ctx, first, last, guard, func(h int64, hash string) error {
		if h != current || h > last {
			return fmt.Errorf("unexpected acknowledgement %d want %d", h, current)
		}
		digest := hash256(bodies[h-first][:80])
		if hash != reverseHex(digest[:]) {
			return fmt.Errorf("hash mismatch")
		}
		now := time.Now()
		longest = max(longest, now.Sub(lastAck))
		lastAck = now
		current++
		return nil
	})
	elapsed := time.Since(started)
	runtime.ReadMemStats(&after)
	if err != nil || current != last+1 {
		t.Fatalf("only through %d: %v", current-1, err)
	}
	select {
	case e := <-errs:
		t.Fatal(e)
	default:
	}
	snap := d.snapshot()
	if snap["responses"].(uint64) != uint64(count) || snap["received_bytes"].(uint64) != uint64(size) {
		t.Fatal("missing, duplicated or excess", snap)
	}
	if snap["in_flight"].(int) != 0 || snap["ready"].(int) != 0 || snap["reserved_bytes"].(int64) != 0 {
		t.Fatal("residual downloads", snap)
	}
	// Outside the timer, check all persisted frame payloads. Reopen endpoints
	// through the full parser to verify the ordinary reader also sees them.
	for i, raw := range bodies {
		h := first + int64(i)
		if !bytes.Equal(perfLinkBody(t, rawSegmentDir(a.dataDir), h, raw[:80]), raw) {
			t.Fatal("body differs", h)
		}
		if i == 0 || i+1 == count {
			rawWindowReceipt(t, a, h, raw)
		}
	}
	for _, s := range a.network.listSessions() {
		s.close("finished isolated test")
	}
	cancel()
	wg.Wait()
	rate := float64(size) / elapsed.Seconds() / 1e6
	var utilization float64
	ideal := perfWireTime(0, int64(size), gate.rate, gate.variable)
	if ideal > 0 {
		utilization = ideal.Seconds() / elapsed.Seconds() * 100
	}
	stats := map[string]any{"shape": mode, "first": first, "blocks": count, "bytes": size, "digest": fmt.Sprintf("%x", sum.Sum(nil)), "max_capacity_MB_s": capMB, "ideal_s": ideal.Seconds(), "pct": utilization, "MB_s": rate, "s": elapsed.Seconds(), "blocks_s": float64(count) / elapsed.Seconds(), "max_gap_s": longest.Seconds(), "download": snap, "alloc_mb": float64(after.TotalAlloc-before.TotalAlloc) / 1e6}
	out, _ := json.Marshal(stats)
	fmt.Println("LINKRESULT", string(out))
}
