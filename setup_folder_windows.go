//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// IFileDialog inherits IModalWindow and IUnknown. Name only the slots used
// here, matching the Windows SDK layout in ShObjIdl_core.h.
type setupFileDialog struct {
	vtbl *struct {
		_                      [2]uintptr
		release, show          uintptr
		_                      [5]uintptr
		setOptions, getOptions uintptr
		_                      [6]uintptr
		setTitle               uintptr
		_                      [2]uintptr
		getResult              uintptr
	}
}

type setupShellItem struct {
	vtbl *struct {
		_              [2]uintptr
		release        uintptr
		_              [2]uintptr
		getDisplayName uintptr
	}
}

func pickSetupFolder(title string) (string, error) {
	// File dialogs and the objects returned by them live in the same STA.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := nativeCoInitialize.Call(0, 2|4)
	if int32(hr) < 0 {
		return "", fmt.Errorf("initialize folder picker: %#x", uint32(hr))
	}
	defer nativeCoUninitialize.Call()

	clsid := syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iid := syscall.GUID{Data1: 0x42f85136, Data2: 0xdb7e, Data3: 0x439c, Data4: [8]byte{0x85, 0xf1, 0xe4, 0x07, 0x5d, 0x13, 0x5f, 0xc8}}
	var dialog *setupFileDialog
	hr, _, _ = nativeOle32.NewProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dialog)))
	if int32(hr) < 0 || dialog == nil {
		return "", fmt.Errorf("create folder dialog: %#x", uint32(hr))
	}
	defer syscall.SyscallN(dialog.vtbl.release, uintptr(unsafe.Pointer(dialog)))
	var options uint32
	hr, _, _ = syscall.SyscallN(dialog.vtbl.getOptions, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&options)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("read dialog options: %#x", uint32(hr))
	}
	const pickFolders = 0x20
	const forceFileSystem = 0x40
	const pathMustExist = 0x800
	const noChangeDir = 0x8
	const dontAddToRecent = 0x02000000
	options |= pickFolders | forceFileSystem | pathMustExist | noChangeDir | dontAddToRecent
	hr, _, _ = syscall.SyscallN(dialog.vtbl.setOptions, uintptr(unsafe.Pointer(dialog)), uintptr(options))
	if int32(hr) < 0 {
		return "", fmt.Errorf("set dialog options: %#x", uint32(hr))
	}
	caption, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	hr, _, _ = syscall.SyscallN(dialog.vtbl.setTitle, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(caption)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("set folder dialog title: %#x", uint32(hr))
	}
	hr, _, _ = syscall.SyscallN(dialog.vtbl.show, uintptr(unsafe.Pointer(dialog)), 0)
	if uint32(hr) == 0x800704c7 { // HRESULT_FROM_WIN32(ERROR_CANCELLED)
		return "", nil
	}
	if int32(hr) < 0 {
		return "", fmt.Errorf("show folder dialog: %#x", uint32(hr))
	}

	var item *setupShellItem
	hr, _, _ = syscall.SyscallN(dialog.vtbl.getResult, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 || item == nil {
		return "", fmt.Errorf("read selected folder: %#x", uint32(hr))
	}
	defer syscall.SyscallN(item.vtbl.release, uintptr(unsafe.Pointer(item)))
	const fileSystemPath = 0x80058000 // SIGDN_FILESYSPATH
	var path *uint16
	hr, _, _ = syscall.SyscallN(item.vtbl.getDisplayName, uintptr(unsafe.Pointer(item)), fileSystemPath, uintptr(unsafe.Pointer(&path)))
	if int32(hr) < 0 || path == nil {
		return "", fmt.Errorf("read folder path: %#x", uint32(hr))
	}
	defer nativeOle32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(path)))
	n, _, _ := nativeKernel32.NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(path)))
	return syscall.UTF16ToString(unsafe.Slice(path, n)), nil
}
