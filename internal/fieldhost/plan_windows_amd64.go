package fieldhost

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// Bind each explicit approval to the signed-in Windows user, profile,
// selection, source permissions and original range. A plain exported recipe
// or another profile's job is never a startup instruction.
type dataBlob struct {
	Size uint32
	Data *byte
}

func Protect(value []byte, binding string, open bool) ([]byte, error) {
	if len(value) == 0 || len(value) > 12<<20 || binding == "" {
		return nil, errors.New("invalid approved workbook")
	}
	entropy := []byte("Gateway Table field approval v1/" + binding)
	method := "CryptProtectData"
	if open {
		method = "CryptUnprotectData"
	}
	in := dataBlob{uint32(len(value)), &value[0]}
	extra := dataBlob{uint32(len(entropy)), &entropy[0]}
	var out dataBlob
	crypt := syscall.NewLazyDLL("crypt32.dll").NewProc(method)
	ok, _, _ := crypt.Call(uintptr(unsafe.Pointer(&in)), 0, uintptr(unsafe.Pointer(&extra)), 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(value)
	runtime.KeepAlive(entropy)
	if ok == 0 || out.Data == nil {
		return nil, errors.New("Windows could not verify the selected workbook. Reopen Table and review the selection")
	}
	defer kernel.NewProc("LocalFree").Call(uintptr(unsafe.Pointer(out.Data)))
	if out.Size > 12<<20 {
		return nil, errors.New("approved workbook exceeds the size limit")
	}
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
