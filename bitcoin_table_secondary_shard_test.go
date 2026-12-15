package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func secondaryTestBinding(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

func secondaryTestWrite(t testing.TB, dir, binding string, entries []secondaryEntry) secondaryShard {
	t.Helper()
	shard, err := writeSecondaryShard(t.Context(), dir, binding, entries)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(secondaryShardPath(dir, shard.Digest))
	if err != nil || info.Size() != shard.Bytes || int(shard.Count) != len(entries) {
		t.Fatalf("unexpected published shard %+v, stat %v", shard, err)
	}
	return shard
}

func TestBitcoinTableSecondaryShardOrderAndCursors(t *testing.T) {
	dir, binding := filepath.Join(t.TempDir(), "shards"), secondaryTestBinding("chunk/amount")
	ordered := []secondaryEntry{
		{"\x00\xff", 30}, {"a", 0}, {"a", 2}, {"a", 7}, {"a", math.MaxUint32},
		{"a\x00", 4}, {"b", 3}, {"b", 5}, {"c", 11}, {"\xff\x00", 9},
	}
	input := slices.Clone(ordered)
	slices.Reverse(input)
	before := slices.Clone(input)
	shard := secondaryTestWrite(t, dir, binding, input)
	if !slices.Equal(input, before) {
		t.Fatal("building a shard changed primary row order")
	}
	if again := secondaryTestWrite(t, dir, binding, ordered); again != shard {
		t.Fatal("the same contents in a different input order changed the shard identity")
	}

	// A reopened shard needs only the catalogue descriptor and the binding.
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	var reopened secondaryShard
	if err = json.Unmarshal(data, &reopened); err != nil || reopened != shard {
		t.Fatalf("catalogue roundtrip: %s, %v", data, err)
	}
	check := func(q secondarySeek, limit int, want []secondaryEntry) {
		t.Helper()
		got, err := readSecondaryShard(t.Context(), dir, binding, reopened, q, limit)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("seek %+v after %+v limit %d: got %v, %v, want %v", q, q.After, limit, got, err, want)
		}
	}
	reverse := func(entries []secondaryEntry) []secondaryEntry {
		out := slices.Clone(entries)
		slices.Reverse(out)
		return out
	}
	check(secondarySeek{}, 0, nil)
	check(secondarySeek{}, 100, ordered)
	check(secondarySeek{Reverse: true}, 4, reverse(ordered[6:]))
	check(secondarySeek{Lower: "a", Upper: "a"}, 100, ordered[1:5])
	check(secondarySeek{Lower: "a", LowerOpen: true, Upper: "b"}, 100, ordered[5:8])
	check(secondarySeek{Lower: "a", Upper: "b", UpperOpen: true, Reverse: true}, 100, reverse(ordered[1:6]))
	check(secondarySeek{Lower: "a", Upper: "a", UpperOpen: true}, 100, nil)
	check(secondarySeek{Lower: "c", Upper: "b", Reverse: true}, 100, nil)
	check(secondarySeek{LowerOpen: true, UpperOpen: true}, 2, ordered[:2])
	check(secondarySeek{After: &secondaryEntry{"a", 3}, Upper: "a"}, 100, ordered[3:5])
	check(secondarySeek{After: &secondaryEntry{"a", 3}, Reverse: true}, 100, reverse(ordered[:3]))
	check(secondarySeek{After: &secondaryEntry{"a", math.MaxUint32}}, 2, ordered[5:7])
	check(secondarySeek{After: &secondaryEntry{"a", 0}, Reverse: true}, 2, ordered[:1])
	check(secondarySeek{After: &ordered[0], Lower: "b"}, 1, ordered[6:7])
	check(secondarySeek{After: &ordered[9], Upper: "a", Reverse: true}, 1, ordered[4:5])
	for _, q := range []secondarySeek{{Lower: "a", Upper: "b"}, {Lower: "a", Upper: "b", Reverse: true}} {
		want := ordered[1:8]
		if q.Reverse {
			want = reverse(want)
		}
		for len(want) > 0 {
			n := min(2, len(want))
			check(q, 2, want[:n])
			q.After = &want[n-1]
			want = want[n:]
		}
		check(q, 2, nil)
	}
}

func TestBitcoinTableSecondaryShardEmptyAndChanged(t *testing.T) {
	dir, binding := t.TempDir(), secondaryTestBinding("source-a")
	empty := secondaryTestWrite(t, dir, binding, nil)
	rows, err := readSecondaryShard(t.Context(), dir, binding, empty, secondarySeek{Lower: "a", Reverse: true}, 5)
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty result: %v %v", rows, err)
	}
	old := []secondaryEntry{{"x", 3}}
	original := secondaryTestWrite(t, dir, binding, old)
	for _, changed := range []secondaryShard{
		empty,
		secondaryTestWrite(t, dir, binding, []secondaryEntry{{"x", 4}}),
		secondaryTestWrite(t, dir, binding, []secondaryEntry{{"y", 3}}),
		secondaryTestWrite(t, dir, secondaryTestBinding("source-b"), old),
	} {
		if original.Digest == changed.Digest {
			t.Fatal("different keys, rows or bindings shared a shard")
		}
	}
	rows, err = readSecondaryShard(t.Context(), dir, binding, original, secondarySeek{}, 1)
	if err != nil || !slices.Equal(rows, old) {
		t.Fatalf("prior immutable shard: %v %v", rows, err)
	}
}

func TestBitcoinTableSecondaryShardPageAuthenticationAndRepair(t *testing.T) {
	dir, binding := t.TempDir(), secondaryTestBinding("source/text")
	// A full-size binary key crosses many pages, including pages shared
	// with its duplicate. Both ordinals must be returned in reverse order.
	key := strings.Repeat("m\x00\xffn", secondaryMaxKeyBytes/4)
	entries := []secondaryEntry{{"a", 0}, {key, 8}, {key, 9}, {"z", 5}}
	shard := secondaryTestWrite(t, dir, binding, entries)
	path := secondaryShardPath(dir, shard.Digest)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		got, err := readSecondaryShard(t.Context(), dir, binding, shard, secondarySeek{Lower: key, Upper: key, Reverse: true}, 10)
		if err != nil || !slices.Equal(got, []secondaryEntry{entries[2], entries[1]}) {
			t.Fatalf("multi-page binary keys: %v", err)
		}
	}
	reject := func(b string, s secondaryShard, q secondarySeek, limit int) {
		t.Helper()
		got, err := readSecondaryShard(t.Context(), dir, b, s, q, limit)
		if err == nil || len(got) != 0 {
			t.Fatalf("unverified shard returned %d entries, error %v", len(got), err)
		}
	}
	check()
	reject(secondaryTestBinding("different source"), shard, secondarySeek{}, 10)
	bad := shard
	bad.Count++
	reject(binding, bad, secondarySeek{}, 1)
	bad = shard
	bad.Bytes++
	reject(binding, bad, secondarySeek{}, 1)
	bad = shard
	bad.Digest = "../" + shard.Digest
	reject(binding, bad, secondarySeek{}, 1)
	if secondaryShardPath(dir, bad.Digest) != "" {
		t.Fatal("invalid digest accepted as a path")
	}
	overwrite := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := secondaryDirectorySize(8*len(entries) + 2*len(key) + 2)
	for _, pos := range []int{0, len(secondaryShardMagic), secondaryShardHeader - 1, meta - 1, meta, meta + secondaryPageBytes*10 + 7, len(original) - 1} {
		changed := bytes.Clone(original)
		changed[pos] ^= 0x80
		overwrite(changed)
		reject(binding, shard, secondarySeek{}, len(entries))
		if pos < meta {
			// Even a digest for an unused page belongs to the authenticated directory.
			reject(binding, shard, secondarySeek{}, 1)
		}
	}
	// Only the last page is damaged. A one-row lookup at the other end
	// does not visit it. Reverse must detect it before returning anything.
	got, err := readSecondaryShard(t.Context(), dir, binding, shard, secondarySeek{}, 1)
	if err != nil || !slices.Equal(got, entries[:1]) {
		t.Fatalf("unexpected full-file verification: %v", err)
	}
	reject(binding, shard, secondarySeek{Reverse: true}, 1)
	if again := secondaryTestWrite(t, dir, binding, entries); again != shard {
		t.Fatal("same-content rebuild did not repair the shard in place")
	}
	check()
	overwrite(original[:len(original)-1])
	reject(binding, shard, secondarySeek{}, 1)
	overwrite(append(original, 0))
	reject(binding, shard, secondarySeek{}, 1)
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject(binding, shard, secondarySeek{}, 1)
}

type secondaryShardReadProbe struct {
	io.ReaderAt
	bytes  int
	cancel context.CancelFunc
}

func (p *secondaryShardReadProbe) ReadAt(data []byte, offset int64) (int, error) {
	n, err := p.ReaderAt.ReadAt(data, offset)
	p.bytes += n
	if p.cancel != nil {
		p.cancel()
	}
	return n, err
}

func TestBitcoinTableSecondaryShardBoundedIO(t *testing.T) {
	dir, binding := t.TempDir(), secondaryTestBinding("many keys")
	entries := make([]secondaryEntry, 32768)
	for i := range entries {
		entries[i] = secondaryEntry{fmt.Sprintf("%0256d", i/5), uint32(i)}
	}
	shard := secondaryTestWrite(t, dir, binding, entries)
	f, err := os.Open(secondaryShardPath(dir, shard.Digest))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, reverse := range []bool{false, true} {
		probe := &secondaryShardReadProbe{ReaderAt: f}
		reader, err := openSecondaryShard(probe, binding, shard)
		if err != nil {
			t.Fatal(err)
		}
		// Cross an ordinal page boundary within a run of equal keys.
		at := 6 * secondaryPageBytes / 8
		q := secondarySeek{After: &entries[at-1], Reverse: reverse}
		want := entries[at : at+3]
		if reverse {
			q.After = &entries[at+1]
			want = []secondaryEntry{entries[at], entries[at-1], entries[at-2]}
		}
		got, err := reader.seek(t.Context(), q, 3)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("page boundary, reverse=%t: %v", reverse, err)
		}
		if int64(probe.bytes) > shard.Bytes/4 {
			t.Fatalf("3-row seek read %d of %d bytes", probe.bytes, shard.Bytes)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probe := &secondaryShardReadProbe{ReaderAt: f}
	reader, err := openSecondaryShard(probe, binding, shard)
	if err != nil {
		t.Fatal(err)
	}
	probe.cancel = cancel
	got, err := reader.seek(ctx, secondarySeek{}, 10)
	if !errors.Is(err, context.Canceled) || len(got) != 0 {
		t.Fatalf("cancelled read returned %d entries, %v", len(got), err)
	}
}

type cancelSecondaryPublication struct {
	context.Context
	dir    string
	cancel context.CancelFunc
}

func (c cancelSecondaryPublication) Err() error {
	// Cancel after the temporary file exists, without a timing race.
	files, _ := os.ReadDir(c.dir)
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".tmp") {
			c.cancel()
		}
	}
	return c.Context.Err()
}

func TestBitcoinTableSecondaryShardValidationAndCancellation(t *testing.T) {
	dir, binding := t.TempDir(), secondaryTestBinding("validation")
	key := strings.Repeat("x", secondaryMaxKeyBytes)
	tooMany := make([]secondaryEntry, secondaryMaxKeysBytes/secondaryMaxKeyBytes+1)
	for i := range tooMany {
		tooMany[i] = secondaryEntry{key, uint32(i)}
	}
	for _, entries := range [][]secondaryEntry{
		{{"", 0}}, {{key + "x", 0}}, {{"x", 1}, {"x", 1}}, {{"x", 1}, {"y", 1}}, tooMany,
	} {
		if _, err := writeSecondaryShard(t.Context(), dir, binding, entries); err == nil {
			t.Fatal("invalid entry accepted")
		}
	}
	for _, bad := range []string{"", strings.ToUpper(binding), strings.Repeat("z", 64)} {
		if _, err := writeSecondaryShard(t.Context(), dir, bad, nil); err == nil {
			t.Fatal("invalid binding accepted")
		}
	}
	entries := []secondaryEntry{{key, 42}}
	original := secondaryTestWrite(t, dir, binding, entries)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := writeSecondaryShard(ctx, dir, binding, entries); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := readSecondaryShard(ctx, dir, binding, original, secondarySeek{}, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	writing := cancelSecondaryPublication{ctx, dir, cancel}
	if _, err := writeSecondaryShard(writing, dir, binding, []secondaryEntry{{key, 17}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(secondaryShardPath(dir, original.Digest)) {
		t.Fatalf("partial or temporary file after cancellation: %v, %v", files, err)
	}
	got, err := readSecondaryShard(t.Context(), dir, binding, original, secondarySeek{}, 1)
	if err != nil || !slices.Equal(got, entries) {
		t.Fatalf("cancellation changed original shard: %v", err)
	}
}
