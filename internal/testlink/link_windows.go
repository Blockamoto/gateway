package testlink

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func platformLink(t testing.TB, target, link string, err error) {
	t.Helper()
	if !errors.Is(err, syscall.ERROR_PRIVILEGE_NOT_HELD) {
		t.Fatal(err)
	}
	st, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if st.IsDir() {
		t.Log("Windows symlink privilege unavailable. Exercising a directory junction.")
		junction(t, target, link)
		through, err := os.Stat(link)
		if err != nil || !os.SameFile(st, through) {
			t.Fatal("junction does not resolve to the intended directory", err)
		}
	} else {
		t.Log("Windows symlink privilege unavailable. Exercising a file reparse point.")
		if !st.Mode().IsRegular() {
			t.Fatal("expected a plain file fixture")
		}
		filePoint(t, target, link)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		t.Fatal("missing Windows reparse attribute", err)
	}
}

func setPoint(t testing.TB, handle syscall.Handle, data []byte) {
	t.Helper()
	const fsctlSetReparsePoint = 0x000900a4
	var written uint32
	if err := syscall.DeviceIoControl(handle, fsctlSetReparsePoint, &data[0], uint32(len(data)), nil, 0, &written, nil); err != nil {
		t.Fatal(err)
	}
}

// A junction redirects an entire directory, so the file reached through
// the linked parent has the original identity and contents.
func junction(t testing.TB, target, link string) {
	t.Helper()
	if !filepath.IsAbs(target) || len(filepath.VolumeName(target)) != 2 {
		t.Fatal("junction fixture needs an absolute local path")
	}
	substitute, err := syscall.UTF16FromString(`\??\` + target)
	if err != nil {
		t.Fatal(err)
	}
	// Mount-point REPARSE_DATA_BUFFER. The print name is empty.
	buf := make([]byte, 16)
	for _, ch := range substitute {
		buf = binary.LittleEndian.AppendUint16(buf, ch)
	}
	buf = binary.LittleEndian.AppendUint16(buf, 0)
	if len(buf) > syscall.MAXIMUM_REPARSE_DATA_BUFFER_SIZE {
		t.Fatal("junction path too long")
	}
	binary.LittleEndian.PutUint32(buf, 0xa0000003)
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(buf)-8))
	binary.LittleEndian.PutUint16(buf[10:], uint16(2*(len(substitute)-1)))
	binary.LittleEndian.PutUint16(buf[12:], uint16(2*len(substitute)))
	if err := os.Mkdir(link, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := syscall.UTF16PtrFromString(link)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	setPoint(t, h, buf)
}

// File junctions do not exist. Put a private GUID reparse point on a copy
// of the valid metadata. This exercises rejection at the leaf itself. The
// redirected-parent case separately exercises traversal to an external file.
func filePoint(t testing.TB, target, link string) {
	t.Helper()
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(link, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
	// REPARSE_GUID_DATA_BUFFER with a non-Microsoft tag and one data byte.
	var buf [25]byte
	binary.LittleEndian.PutUint32(buf[:], 0x4242)
	binary.LittleEndian.PutUint16(buf[4:], 1)
	rand.Read(buf[8:24])
	setPoint(t, syscall.Handle(f.Fd()), buf[:])
}
