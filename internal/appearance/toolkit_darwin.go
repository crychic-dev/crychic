// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var workspaceObservers sync.Map
var displayChanged = objc.RegisterName("pingwinkDisplayPreferencesChanged:")
var workspaceObserver = sync.OnceValue(func() objc.Class {
	c, _ := objc.RegisterClass("PingwinkAppearanceObserver", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{Cmd: displayChanged, Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
		if fn, ok := workspaceObservers.Load(self); ok {
			fn.(func())()
		}
	}}})
	return c
})

// WatchToolkit supplements nsgo's NSColor/effectiveAppearance observations with Reduce Transparency.
func WatchToolkit(post func(func()), send func(Snapshot)) func() {
	sel := objc.RegisterName
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(sel("sharedWorkspace"))
	property := sel("accessibilityDisplayShouldReduceTransparency")
	if ws == 0 || !objc.Send[bool](ws, sel("respondsToSelector:"), property) {
		return func() {}
	}
	read := func() {
		s := Snapshot{ReduceTransparency: Off}
		if objc.Send[bool](ws, property) {
			s.ReduceTransparency = On
		}
		send(s)
	}
	read()
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification")
	if err != nil || addr == 0 {
		return func() {}
	}
	name := **(**objc.ID)(unsafe.Pointer(&addr))
	center := ws.Send(sel("notificationCenter"))
	token := objc.ID(workspaceObserver()).Send(sel("new"))
	if token == 0 {
		return func() {}
	}
	closed := false
	workspaceObservers.Store(token, func() {
		post(func() {
			if !closed {
				read()
			}
		})
	})
	center.Send(sel("addObserver:selector:name:object:"), token, displayChanged, name, objc.ID(0))
	return func() {
		closed = true
		center.Send(sel("removeObserver:"), token)
		workspaceObservers.Delete(token)
		token.Send(sel("release"))
	}
}
