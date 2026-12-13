// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/sys/windows"
)

// The ABI, slot order and color layout are defined by windows.ui.viewmanagement.h.
var (
	combase    = windows.NewLazySystemDLL("combase.dll")
	roInit     = combase.NewProc("RoInitialize")
	roEnd      = combase.NewProc("RoUninitialize")
	roActivate = combase.NewProc("RoActivateInstance")
	newString  = combase.NewProc("WindowsCreateString")
	freeString = combase.NewProc("WindowsDeleteString")
	settings3  = winGUID("{03021BE4-5254-4781-8194-5168F7D06D7B}")
	settings4  = winGUID("{52BB3002-919B-4D6B-9B78-8DD66FF4B93B}")
)

func winGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

type settingsInterface struct{ vtable *[9]uintptr }

func (p *settingsInterface) query(iid *windows.GUID) *settingsInterface {
	var out *settingsInterface
	hr, _, _ := syscall.SyscallN(p.vtable[0], uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil
	}
	return out
}
func (p *settingsInterface) release() { syscall.SyscallN(p.vtable[2], uintptr(unsafe.Pointer(p))) }

func activateSettings() *settingsInterface {
	class, _ := windows.UTF16FromString("Windows.UI.ViewManagement.UISettings")
	var str uintptr
	hr, _, _ := newString.Call(uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)-1), uintptr(unsafe.Pointer(&str)))
	if int32(hr) < 0 {
		return nil
	}
	defer freeString.Call(str)
	var out *settingsInterface
	hr, _, _ = roActivate.Call(str, uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil
	}
	return out
}

func (p *settingsInterface) color(which uintptr) core.Color {
	var argb [4]byte
	hr, _, _ := syscall.SyscallN(p.vtable[6], uintptr(unsafe.Pointer(p)), which, uintptr(unsafe.Pointer(&argb)))
	if int32(hr) < 0 || argb[0] != 255 {
		return 0
	}
	return core.RGB(uint32(argb[1])<<16 | uint32(argb[2])<<8 | uint32(argb[3]))
}

func (p *settingsInterface) reduceTransparency() Preference {
	if p == nil {
		return Unknown
	}
	var enabled byte
	hr, _, _ := syscall.SyscallN(p.vtable[6], uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&enabled)))
	if int32(hr) < 0 {
		return Unknown
	}
	if enabled == 0 {
		return On
	}
	return Off
}

// watch installs the matching UISettings3 or UISettings4 event in its owning apartment.
func (p *settingsInterface) watch(sink uintptr) (func(), bool) {
	var token int64
	hr, _, _ := syscall.SyscallN(p.vtable[7], uintptr(unsafe.Pointer(p)), sink, uintptr(unsafe.Pointer(&token)))
	if int32(hr) < 0 {
		return func() {}, false
	}
	return func() {
		if unsafe.Sizeof(uintptr(0)) == 4 {
			syscall.SyscallN(p.vtable[8], uintptr(unsafe.Pointer(p)), uintptr(token), uintptr(uint64(token)>>32))
		} else {
			syscall.SyscallN(p.vtable[8], uintptr(unsafe.Pointer(p)), uintptr(token))
		}
	}, true
}

// Native observes WinRT UISettings; the window's nsgo environment supplies system high contrast.
func Native(ctx context.Context, send func(Snapshot)) {
	for _, proc := range []*windows.LazyProc{roInit, roEnd, roActivate, newString, freeString} {
		if proc.Find() != nil {
			return
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInit.Call(1)
	if int32(hr) < 0 {
		return
	}
	defer roEnd.Call()
	settings := activateSettings()
	if settings == nil {
		return
	}
	defer settings.release()
	colors := settings.query(&settings3)
	if colors == nil {
		return
	}
	defer colors.release()
	events := make(chan struct{}, 1)
	sink := newSettingsHandler(events)
	if sink == 0 {
		return
	}
	defer releaseHandler(sink)
	stop, ok := colors.watch(sink)
	if !ok {
		return
	}
	defer stop()
	effects := settings.query(&settings4)
	if effects != nil {
		defer effects.release()
		if remove, watched := effects.watch(sink); watched {
			defer remove()
		} else {
			effects = nil
		}
	}
	for ctx.Err() == nil {
		s := Snapshot{Background: colors.color(0), Foreground: colors.color(1), Accent: colors.color(5), ReduceTransparency: effects.reduceTransparency()}
		if s.Background != 0 {
			if s.Background.Dark() {
				s.Dark = On
			} else {
				s.Dark = Off
			}
		}
		send(s)
		select {
		case <-ctx.Done():
			return
		case <-events:
		}
	}
}
