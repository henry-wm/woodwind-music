//go:build !woodwind_quiet

package app

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type audioProperty struct{ selector, scope, element uint32 }

var coreAudioRoute = sync.OnceValue(func() func() string {
	audio, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY)
	if err != nil {
		return func() string { return "" }
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY)
	if err != nil {
		purego.Dlclose(audio)
		return func() string { return "" }
	}
	var getProperty func(uint32, *audioProperty, uint32, uintptr, *uint32, unsafe.Pointer) int32
	var getString func(uintptr, *byte, int, uint32) bool
	var release func(uintptr)
	purego.RegisterLibFunc(&getProperty, audio, "AudioObjectGetPropertyData")
	purego.RegisterLibFunc(&getString, cf, "CFStringGetCString")
	purego.RegisterLibFunc(&release, cf, "CFRelease")
	return func() string {
		const global = 0x676c6f62 // glob
		var id uint32
		n := uint32(unsafe.Sizeof(id))
		output := audioProperty{selector: 0x644f7574, scope: global} // dOut
		if getProperty(1, &output, 0, 0, &n, unsafe.Pointer(&id)) != 0 || id == 0 {
			return ""
		}
		var uid uintptr
		n = uint32(unsafe.Sizeof(uid))
		property := audioProperty{selector: 0x75696420, scope: global} // uid
		if getProperty(id, &property, 0, 0, &n, unsafe.Pointer(&uid)) != 0 || uid == 0 {
			return ""
		}
		defer release(uid)
		var utf8 [1024]byte
		if !getString(uid, &utf8[0], len(utf8), 0x08000100) {
			return ""
		}
		end := 0
		for end < len(utf8) && utf8[end] != 0 {
			end++
		}
		return string(utf8[:end])
	}
})

func defaultAudioRoute() string { return coreAudioRoute()() }
