// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The agile delegate crosses apartments; COM owns only native memory and function addresses.
type settingsHandler struct {
	refs   atomic.Int32
	events chan<- struct{}
}

var (
	settingsHandlers sync.Map
	unknownIID       = winGUID("{00000000-0000-0000-C000-000000000046}")
	agileIID         = winGUID("{94EA2B94-E9CC-49E0-C0FF-EE64CA8F5B90}")
	handlerIID       = winGUID("{2DBDBA9D-20DA-519D-9078-09F835BC5BC7}")
	settingsMethods  = [4]uintptr{syscall.NewCallback(queryHandler), syscall.NewCallback(retainHandler), syscall.NewCallback(releaseHandler), syscall.NewCallback(invokeHandler)}
)

func newSettingsHandler(events chan<- struct{}) uintptr {
	const word = unsafe.Sizeof(uintptr(0))
	p, err := windows.LocalAlloc(windows.LMEM_FIXED, uint32(5*word))
	if err != nil {
		return 0
	}
	words := *(**[5]uintptr)(unsafe.Pointer(&p))
	words[0] = p + word
	copy(words[1:], settingsMethods[:])
	h := &settingsHandler{events: events}
	h.refs.Store(1)
	settingsHandlers.Store(p, h)
	return p
}
func queryHandler(self uintptr, iid *windows.GUID, out *uintptr) uintptr {
	if out == nil {
		return 0x80004003
	}
	*out = 0
	if iid == nil || (*iid != unknownIID && *iid != agileIID && *iid != handlerIID) {
		return 0x80004002
	}
	retainHandler(self)
	*out = self
	return 0
}
func retainHandler(self uintptr) uintptr {
	h, _ := settingsHandlers.Load(self)
	return uintptr(h.(*settingsHandler).refs.Add(1))
}
func releaseHandler(self uintptr) uintptr {
	h, _ := settingsHandlers.Load(self)
	refs := h.(*settingsHandler).refs.Add(-1)
	if refs == 0 {
		settingsHandlers.Delete(self)
		_, _ = windows.LocalFree(windows.Handle(self))
	}
	return uintptr(refs)
}
func invokeHandler(self, _, _ uintptr) uintptr {
	if h, ok := settingsHandlers.Load(self); ok {
		select {
		case h.(*settingsHandler).events <- struct{}{}:
		default:
		}
	}
	return 0
}
