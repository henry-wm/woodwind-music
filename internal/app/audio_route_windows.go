//go:build !woodwind_quiet

package app

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	routeOLE                = windows.NewLazySystemDLL("ole32.dll")
	routeInitialize         = routeOLE.NewProc("CoInitializeEx")
	routeUninitialize       = routeOLE.NewProc("CoUninitialize")
	routeCreate             = routeOLE.NewProc("CoCreateInstance")
	routeFree               = routeOLE.NewProc("CoTaskMemFree")
	routeEnumeratorClass, _ = windows.GUIDFromString("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	routeEnumeratorIID, _   = windows.GUIDFromString("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
)

type routeCOM struct{ methods *[8]uintptr }

func (c *routeCOM) call(index int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(c.methods[index], append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)...)
	return r
}

func defaultAudioRoute() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := routeInitialize.Call(0, 0)
	if int32(hr) >= 0 {
		defer routeUninitialize.Call()
	} else if uint32(hr) != 0x80010106 { // The current thread already has a COM apartment.
		return ""
	}
	var enumerator *routeCOM
	hr, _, _ = routeCreate.Call(uintptr(unsafe.Pointer(&routeEnumeratorClass)), 0, 1,
		uintptr(unsafe.Pointer(&routeEnumeratorIID)), uintptr(unsafe.Pointer(&enumerator)))
	if int32(hr) < 0 || enumerator == nil {
		return ""
	}
	defer enumerator.call(2)
	var endpoint *routeCOM
	// NSGo's WASAPI output uses eRender/eConsole.
	if int32(enumerator.call(4, 0, 0, uintptr(unsafe.Pointer(&endpoint)))) < 0 || endpoint == nil {
		return ""
	}
	defer endpoint.call(2)
	var id *uint16
	if int32(endpoint.call(5, uintptr(unsafe.Pointer(&id)))) < 0 || id == nil {
		return ""
	}
	defer routeFree.Call(uintptr(unsafe.Pointer(id)))
	return windows.UTF16PtrToString(id)
}
