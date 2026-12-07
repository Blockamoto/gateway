package main

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMigration079ActiveTable(t *testing.T) {
	for _, layout := range []string{"tx-locator", "packed", "txo-spender"} {
		t.Run(layout, func(t *testing.T) {
			var s indexStore
			s.dir = t.TempDir()
			s.definition.ID = layout
			if layout == "packed" {
				s.head.LocatorLayout = indexLocatorPackedLayout
				s.definition.ID = "tx-locator"
			}
			c := indexCheckpoint{From: 42, Height: 44}
			path := s.locatorActivePath()
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			a, err := migration079ReadActive(&s, &c)
			if err != nil || a.report.State != "unavailable" || a.report.Checked != 0 {
				t.Fatal(a.report, err)
			}
			data := make([]byte, 4*indexLocatorActiveBytes)
			for i := 0; i < 4; i++ {
				slot := data[i*indexLocatorActiveBytes:]
				slot[0] = byte(i + 1)
				binary.LittleEndian.PutUint32(slot[32:], crc32.ChecksumIEEE(slot[:32]))
			}
			write := func(b []byte) {
				t.Helper()
				if err := os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			receipt := func(b []byte) {
				t.Helper()
				if err := atomicWriteJSON(path+".receipt.json", indexLocatorReceipt{Schema: 1, Bytes: int64(len(b)), SHA256: recipeStoreHash(b)}); err != nil {
					t.Fatal(err)
				}
			}
			reject := func(want string) {
				t.Helper()
				if _, err := migration079ReadActive(&s, &c); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("want %s: %v", want, err)
				}
			}
			receipt(data)
			reject("incomplete")
			write(data)
			before := migration079Files(t, s.dir)
			a, err = migration079ReadActive(&s, &c)
			if err != nil {
				t.Fatal(err)
			}
			for h := int64(44); h >= 42; h-- {
				if err = a.check(h, []string{"01", "02", "03"}[h-42]+strings.Repeat("00", 31)); err != nil {
					t.Fatal(err)
				}
			}
			if a.report.State != "matched" || a.report.Checked != 3 || a.report.ExtraSlots != 1 {
				t.Fatal(a.report)
			}
			if a.check(45, "04"+strings.Repeat("00", 31)) == nil || a.check(41, "") == nil {
				t.Fatal("outside active range")
			}
			if !reflect.DeepEqual(before, migration079Files(t, s.dir)) {
				t.Fatal("source changed")
			}
			if err := os.Remove(path + ".receipt.json"); err != nil {
				t.Fatal(err)
			}
			reject("incomplete")
			receipt(data[:72])
			reject("short")
			receipt(data[:108])
			reject("length")
			receipt(data)
			data[36] ^= 1
			write(data)
			reject("digest")
			receipt(data)
			reject("damaged")
			binary.LittleEndian.PutUint32(data[68:], crc32.ChecksumIEEE(data[36:68]))
			write(data)
			receipt(data)
			a, err = migration079ReadActive(&s, &c)
			if err != nil {
				t.Fatal(err)
			}
			if err = a.check(43, "02"+strings.Repeat("00", 31)); err == nil || !strings.Contains(err.Error(), "height 43") {
				t.Fatal("accepted rehashed interior slot", err)
			}
		})
	}
}
