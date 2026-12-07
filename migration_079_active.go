package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"

	"./internal/updateapply"
)

type migration079ActiveReport struct {
	State               string
	Checked, ExtraSlots int64
}

type migration079Active struct {
	report migration079ActiveReport
	from   int64
	slots  []byte
}

// Read one bounded image for the whole backwards walk. The live lookup
// cache is deliberately bypassed. A rewind can leave acknowledged slots
// above the visible head. These do not establish additional coverage.
func migration079ReadActive(s *indexStore, tip *indexCheckpoint) (migration079Active, error) {
	var a migration079Active
	path := s.locatorActivePath()
	missing := 0
	for _, name := range []string{path, path + ".receipt.json"} {
		if err := updateapply.CheckPath(name); err != nil {
			return a, fmt.Errorf("unsafe active table path")
		}
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			missing++
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return a, fmt.Errorf("invalid active table or receipt")
		}
	}
	if missing == 2 {
		a.report.State = "unavailable"
		return a, nil
	}
	if missing != 0 {
		return a, fmt.Errorf("incomplete active table and receipt pair")
	}
	size, err := activeLocatorLength(tip)
	if err != nil {
		return a, err
	}
	r, err := readIndexLocatorReceiptWithUnit(path, indexLocatorActiveBytes)
	if err != nil || r.Bytes < size {
		return a, fmt.Errorf("invalid or short active table receipt")
	}
	f, err := os.Open(path)
	if err != nil {
		return a, fmt.Errorf("cannot open active table")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != r.Bytes {
		return a, fmt.Errorf("active table length mismatch")
	}
	data := make([]byte, r.Bytes)
	if _, err = io.ReadFull(f, data); err != nil || recipeStoreHash(data) != r.SHA256 {
		return a, fmt.Errorf("active table digest mismatch")
	}
	for off := 0; off < len(data); off += indexLocatorActiveBytes {
		if crc32.ChecksumIEEE(data[off:off+32]) != binary.LittleEndian.Uint32(data[off+32:off+36]) {
			return a, fmt.Errorf("damaged active table slot at height %d", tip.From+int64(off/indexLocatorActiveBytes))
		}
	}
	a.from = tip.From
	a.slots = data[:size]
	a.report.State = "matched"
	a.report.ExtraSlots = (r.Bytes - size) / indexLocatorActiveBytes
	return a, nil
}

func (a *migration079Active) check(height int64, commit string) error {
	if a.slots == nil {
		return nil
	}
	if height < a.from || height-a.from >= int64(len(a.slots)/indexLocatorActiveBytes) {
		return fmt.Errorf("height outside active table")
	}
	off := (height - a.from) * indexLocatorActiveBytes
	expected, err := encodeHash32(commit)
	if err != nil || [32]byte(a.slots[off:off+32]) != expected {
		return fmt.Errorf("active table commitment mismatch at height %d", height)
	}
	a.report.Checked++
	return nil
}
