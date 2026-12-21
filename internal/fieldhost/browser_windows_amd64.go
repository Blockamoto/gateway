//go:build windows && amd64

// Package fieldhost hosts the shipped Table worker in a private Windows
// WebView2 instance. No navigation, user profile or extension from the user's
// browser participates. All calculation code still runs in QuickJS/WASM.
package fieldhost

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const Supported = true

// Unmodified, Microsoft-signed x64 loader from Microsoft.Web.WebView2
// 1.0.4402.50. Distribution terms in THIRD-PARTY-NOTICES.txt.
//
//go:embed WebView2Loader.dll
var loader []byte

// Base COM interfaces from WebView2.h. Only these documented vtable slots
// are used. No registry probing or direct runtime DLL loading.
type comObject struct{ slots *[32]uintptr }

func (o *comObject) call(method int, args ...uintptr) int32 {
	v, _, _ := syscall.SyscallN(o.slots[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(v)
}
func (o *comObject) drop() { o.call(2) }
func (o *comObject) get(method int) (*comObject, error) {
	var obj *comObject
	var pin runtime.Pinner
	pin.Pin(&obj)
	defer pin.Unpin()
	if hr := o.call(method, uintptr(unsafe.Pointer(&obj))); hr < 0 || obj == nil {
		return nil, hrError("interface", hr)
	}
	return obj, nil
}
func hrError(at string, hr int32) error {
	return fmt.Errorf("Table runtime %s failed (0x%08x)", at, uint32(hr))
}

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var unknownID = guid{D: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var envID = guid{0x4e8a3389, 0xc9d8, 0x4bd2, [8]byte{0xb6, 0xb5, 0x12, 0x4f, 0xee, 0x6c, 0xc1, 0x4d}}
var ctrlID = guid{0x6c4819f3, 0xc9b7, 0x4260, [8]byte{0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c}}

type handler struct {
	slots *[4]uintptr
	refs  atomic.Int32
	iid   guid
}
type callback func(int32, *comObject)

var handlers sync.Map
var callbackSlots = [4]uintptr{
	syscall.NewCallback(func(h *handler, id *guid, out **handler) uintptr {
		if out == nil {
			return 0x80004003
		}
		*out = nil
		if id == nil || *id != h.iid && *id != unknownID {
			return 0x80004002
		}
		h.refs.Add(1)
		*out = h
		return 0
	}),
	syscall.NewCallback(func(h *handler) uintptr { return uintptr(h.refs.Add(1)) }),
	syscall.NewCallback(func(h *handler) uintptr { return h.release() }),
	syscall.NewCallback(func(h *handler, result uintptr, obj *comObject) uintptr {
		if fn, ok := handlers.Load(h); ok {
			fn.(callback)(int32(result), obj)
		}
		return 0
	}),
}

func (h *handler) release() uintptr {
	n := h.refs.Add(-1)
	if n == 0 {
		handlers.Delete(h)
	}
	return uintptr(n)
}
func listen(id guid, fn callback) *handler {
	h := &handler{slots: &callbackSlots, iid: id}
	h.refs.Store(1)
	handlers.Store(h, fn)
	return h
}

var ole = syscall.NewLazyDLL("ole32.dll")
var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

type msg struct {
	wnd     uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

func run(ctx context.Context, url, dir string) error {
	if fmt.Sprintf("%x", sha256.Sum256(loader)) != "aab9cedc175f7c4173a864e4d8b5708ccde7a2bd5fd07ea7365e85944e6aaff3" {
		return fmt.Errorf("Table runtime loader integrity check failed")
	}
	path := filepath.Join(dir, "WebView2Loader.dll")
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(loader)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	file, _ := syscall.UTF16PtrFromString(path)
	lock, e := syscall.CreateFile(file, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(lock)
	bytes, e := os.ReadFile(path)
	if e != nil || sha256.Sum256(bytes) != sha256.Sum256(loader) {
		return fmt.Errorf("the Table runtime loader changed")
	}
	// Restrict dependency search to system32. The path is absolute, private
	// and pinned read-only until the host process shuts down.
	lib, _, e := kernel.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(file)), 0, 0x800)
	if lib == 0 {
		return e
	}
	defer syscall.FreeLibrary(syscall.Handle(lib))
	create, e := syscall.GetProcAddress(syscall.Handle(lib), "CreateCoreWebView2EnvironmentWithOptions")
	if e != nil {
		return e
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) < 0 {
		return hrError("startup", int32(hr))
	}
	defer ole.NewProc("CoUninitialize").Call()
	cl, _ := syscall.UTF16PtrFromString("STATIC")
	wnd, _, e := user.NewProc("CreateWindowExW").Call(0x08000080, uintptr(unsafe.Pointer(cl)), 0, 0x80000000, 0, 0, 1, 1, 0, 0, 0, 0)
	if wnd == 0 {
		return e
	}
	defer user.NewProc("DestroyWindow").Call(wnd)
	// Pump the STA even while the user has no foreground window. A timer lets
	// us exit promptly when the owning job closes.
	timer, _, e := user.NewProc("SetTimer").Call(wnd, 1, 200, 0)
	if timer == 0 {
		return e
	}
	defer user.NewProc("KillTimer").Call(wnd, timer)
	var controller *comObject
	var failure error
	defer func() {
		if controller != nil {
			controller.call(24)
			controller.drop()
		}
	}()
	ready := listen(ctrlID, func(hr int32, c *comObject) {
		if hr < 0 || c == nil {
			failure = hrError("controller", hr)
			return
		}
		c.call(1)
		controller = c
		if hr = c.call(4, 0); hr < 0 {
			failure = hrError("background mode", hr)
			return
		}
		view, err := c.get(25)
		if err != nil {
			failure = err
			return
		}
		defer view.drop()
		settings, err := view.get(3)
		if err != nil {
			failure = err
			return
		}
		defer settings.drop()
		for _, slot := range []int{6, 8, 12, 14, 16} {
			if hr = settings.call(slot, 0); hr < 0 {
				failure = hrError("isolation", hr)
				return
			}
		}
		src, _ := syscall.UTF16PtrFromString(url)
		if hr = view.call(5, uintptr(unsafe.Pointer(src))); hr < 0 {
			failure = hrError("navigation", hr)
		}
		runtime.KeepAlive(src)
	})
	defer ready.release()
	environment := listen(envID, func(hr int32, env *comObject) {
		if hr < 0 || env == nil {
			failure = hrError("environment", hr)
			return
		}
		if hr = env.call(3, wnd, uintptr(unsafe.Pointer(ready))); hr < 0 {
			failure = hrError("window setup", hr)
		}
	})
	defer environment.release()
	profile, _ := syscall.UTF16PtrFromString(filepath.Join(dir, "private"))
	hr, _, _ = syscall.SyscallN(create, 0, uintptr(unsafe.Pointer(profile)), 0, uintptr(unsafe.Pointer(environment)))
	runtime.KeepAlive(profile)
	if int32(hr) < 0 {
		return hrError("is unavailable. Check Microsoft Edge WebView2 Runtime", int32(hr))
	}
	var m msg
	var pin runtime.Pinner
	pin.Pin(&m)
	defer pin.Unpin()
	get, translate, dispatch := user.NewProc("GetMessageW"), user.NewProc("TranslateMessage"), user.NewProc("DispatchMessageW")
	deadline := time.Now().Add(30 * time.Second)
	for ctx.Err() == nil && failure == nil {
		if controller == nil && time.Now().After(deadline) {
			return fmt.Errorf("private Table runtime startup timed out")
		}
		p := uintptr(unsafe.Pointer(&m))
		got, _, err := get.Call(p, 0, 0, 0)
		if int32(got) < 0 {
			return err
		}
		if got == 0 {
			break
		}
		translate.Call(p)
		dispatch.Call(p)
	}
	return failure
}

func Run(ctx context.Context, url string) error {
	// Do not borrow another application's profile, debugger or runtime.
	for _, item := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(item), "WEBVIEW2_") {
			return fmt.Errorf("custom WebView2 settings prevent an isolated Table session")
		}
	}
	root, e := filepath.Abs(os.TempDir())
	if e != nil {
		return e
	}
	dir, e := os.MkdirTemp(root, "GatewayTable-")
	if e != nil {
		return e
	}
	defer func() {
		if filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), "GatewayTable-") {
			return
		}
		for i := 0; i < 16; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(125 * time.Millisecond)
		}
	}()
	return run(ctx, url, dir)
}
