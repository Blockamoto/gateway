package main

// Opt in with GATEWAY_ENGINE_READ_ONLY_ARCHIVE. All generated stores are
// private to the test. Both candidates can run this identical driver.
import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIndexCostSample(t *testing.T) {
	root := os.Getenv("GATEWAY_ENGINE_READ_ONLY_ARCHIVE")
	if root == "" {
		t.Skip("requires a read-only block archive")
	}
	for _, sample := range []struct {
		name             string
		first, end, part int64
		coins            bool
	}{
		{"mixed", 0, 132000, 2048, true},
		{"recent", 980000, 980255, 32, false},
	} {
		t.Run(sample.name, func(t *testing.T) {
			ctx := t.Context()
			a, _, _ := readyFixture(t, 1)
			headers, e := os.Open(filepath.Join(root, "headers", "headers.bin"))
			if e != nil {
				t.Fatal(e)
			}
			defer headers.Close()
			hdr := make([]byte, (sample.end+1)*80)
			if _, e = headers.ReadAt(hdr, 0); e != nil {
				t.Fatal(e)
			}
			fieldHeaders(t, a, hdr, int(sample.end))
			p := windowPin(t, a)
			p.live = false
			f := fieldRunner{pin: p, view: fieldRunView{Tracks: []fieldRunProgress{{fieldRunTrack: fieldRunTrack{ID: coinTrack, Amounts: true, Scripts: true}}}}}
			defer f.closeCoins()
			type probe struct {
				hash   string
				height int64
				tx     int
			}
			var probes []probe
			var last uint32
			var body *os.File
			defer func() {
				if body != nil {
					body.Close()
				}
			}()
			var width int
			var cat []byte
			var reads, txs, outputs, inputs int64
			var locators []*locatorBatch
			var state *stateBatch
			var blockFrom int64
			var rootDigest [32]byte
			checks := sha256.New()
			parse, take, save := time.Duration(0), time.Duration(0), time.Duration(0)
			begin := time.Now()
			for h := sample.first; h <= sample.end; h++ {
				at := time.Now()
				if h == sample.first || h%rawSegmentMapRows == 0 {
					path := rawBodyCatalogHeightPath(root, h)
					width = rawMapWidth(path)
					cat, e = os.ReadFile(path)
					if e != nil {
						t.Fatal(e)
					}
				}
				k := int(h%rawSegmentMapRows) * width
				if k+width > len(cat) {
					t.Fatal("incomplete catalog", h)
				}
				r, ok := decodeRawBodyCatalog(cat[k : k+width])
				target := columnTarget(h, hdr[h*80:h*80+80])
				if !ok || r.Height != h || r.Hash != target.HashDisplay {
					t.Fatal("mismatch", h)
				}
				if body == nil || last != r.Location.File {
					if body != nil {
						body.Close()
					}
					last = r.Location.File
					body, e = os.Open(rawSegmentPath(root, last))
					if e != nil {
						t.Fatal(e)
					}
				}
				buf := make([]byte, rawSegmentFrameBytes+int(r.Bytes))
				if _, e = body.ReadAt(buf, r.Location.Offset); e != nil {
					t.Fatal(e)
				}
				if !rawSegmentFrameMatches(buf[:rawSegmentFrameBytes], target, &indexedRawBody{Bytes: int(r.Bytes)}) {
					t.Fatal("frame")
				}
				raw, e := logicalRaw(buf[:rawSegmentFrameBytes], buf[rawSegmentFrameBytes:])
				if e != nil {
					t.Fatal(e)
				}
				hash := sha256.Sum256(raw)
				if hex.EncodeToString(hash[:]) != r.SHA256 {
					t.Fatal("payload", h)
				}
				b, e := parseBlockAtTarget(target, raw, "archive cost sample", false)
				if e != nil {
					t.Fatal(e)
				}
				parse += time.Since(at)
				at = time.Now()
				txs += int64(len(b.Transactions))
				outputs += int64(b.OutputCount)
				inputs += int64(b.InputCount)
				reads += int64(len(raw))
				if (h-sample.first)%max(1, (sample.end-sample.first+1)/128) == 0 {
					i := len(b.Transactions) - 1
					probes = append(probes, probe{b.Transactions[i].TxID, h, i})
				}
				if locators == nil {
					blockFrom = h
					for _, id := range locatorIDs {
						locators = append(locators, &locatorBatch{ID: id, From: h})
					}
				}
				if sample.coins {
					if state == nil {
						state, e = f.beginCoins(ctx)
						if e != nil {
							t.Fatal(e)
						}
					}
					sink, err := state.coins(&b)
					if err != nil {
						t.Fatal(err)
					}
					e = projectCheckedBlock(ctx, &b, locators, sink)
				} else {
					e = projectCheckedBlock(ctx, &b, locators)
				}
				if e != nil {
					t.Fatal(h, e)
				}
				take += time.Since(at)
				at = time.Now()
				if sample.coins && (h%512 == 511 || state.charge > 12<<20 || h == sample.end) {
					if e = f.publishCoins(ctx, state); e != nil {
						t.Fatal(e)
					}
					state = nil
				}
				if h+1-blockFrom == sample.part || h == sample.end {
					for _, batch := range locators {
						for _, data := range batch.Blocks {
							checks.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data))))
							checks.Write(data)
						}
						head, e := readLocatorHead(p, batch.ID)
						if e != nil {
							t.Fatal(e)
						}
						if e = head.append(ctx, p, fieldRunTrack{ID: head.ID, From: blockFrom, To: h}, batch); e != nil {
							t.Fatal(e)
						}
					}
					locators = nil
				}
				save += time.Since(at)
			}
			f.closeCoins()
			run := time.Since(begin)
			copy(rootDigest[:], checks.Sum(nil))
			var disk int64
			if e = filepath.WalkDir(filepath.Join(p.path, p.namespace, tableFieldDirectory), func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				meta, e := d.Info()
				if e == nil {
					disk += meta.Size()
				}
				return e
			}); e != nil {
				t.Fatal(e)
			}
			if disk <= 0 {
				t.Fatal("no store")
			}
			stamp := time.Now()
			fieldRestart(t, a)
			if status, e := a.locatorInventory(ctx); e != nil || len(status) != 4 {
				t.Fatal(e)
			}
			if sample.coins {
				s := a.coinReport(ctx, nil)
				if !s.Current || s.Height != sample.end || s.Rows == 0 || s.Total == nil {
					t.Fatal(s)
				}
				t.Logf("UTXO rows %d with %d satoshis", s.Rows, *s.Total)
			}
			cold := time.Since(stamp)
			stamp = time.Now()
			for _, probe := range probes {
				hits, _, e := a.locatorSearch(ctx, locatorTransactions, probe.hash, nil)
				ok := false
				for _, hit := range hits {
					if hit.Height == probe.height && hit.Tx == probe.tx {
						ok = true
					}
				}
				if e != nil || !ok {
					t.Fatal("saved search", probe, e)
				}
			}
			latency := time.Since(stamp)
			n := sample.end + 1 - sample.first
			t.Logf("sample=%s blocks=%d tx=%d inputs=%d outputs=%d read_bytes=%d secs=%.6f blocks_s=%.1f tx_s=%.0f read_parse_s=%.5f project_s=%.5f save_s=%.5f disk_bytes=%d reopen_ms=%.3f lookup_us=%.1f probes=%d locator_digest=%s",
				sample.name, n, txs, inputs, outputs, reads, run.Seconds(), float64(n)/run.Seconds(), float64(txs)/run.Seconds(), parse.Seconds(), take.Seconds(), save.Seconds(), disk, cold.Seconds()*1e3, latency.Seconds()*1e6/float64(len(probes)), len(probes), fmt.Sprintf("%x", rootDigest))
		})
	}
}
