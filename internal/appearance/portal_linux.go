// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	portalBus           = "org.freedesktop.portal.Desktop"
	portalPath          = "/org/freedesktop/portal/desktop"
	portalSettings      = "org.freedesktop.portal.Settings"
	appearanceNamespace = "org.freedesktop.appearance"
)

var (
	loadPortal    = sync.OnceValue(bindPortal)
	portalClients sync.Map // integer handles only; GObject never retains a Go pointer
	nextPortalID  atomic.Uintptr
)

// Native watches the Settings portal on both sandboxed and ordinary desktops.
func Native(ctx context.Context, send func(Snapshot)) {
	api := loadPortal()
	if api == nil || ctx.Err() != nil {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	loop := api.contextNew()
	defer api.contextUnref(loop)
	api.pushContext(loop)
	defer api.popContext(loop)
	cancel := api.cancelNew()
	defer api.objectUnref(cancel)
	woken := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { api.cancel(cancel); api.wakeup(loop); close(woken) })
	defer func() {
		if !stop() {
			<-woken
		}
	}()
	// The proxy can launch a missing service during construction, before the first ReadAll.
	const noLoadProperties, noAutoStart = 1, 4
	proxy := api.newProxy(2, noLoadProperties|noAutoStart, 0, portalBus, portalPath, portalSettings, cancel, 0)
	if proxy == 0 {
		return
	}
	defer api.objectUnref(proxy)
	dirty := true
	handle := nextPortalID.Add(1)
	portalClients.Store(handle, &dirty)
	defer portalClients.Delete(handle)
	owner := api.connect(proxy, "notify::g-name-owner", api.ownerCallback, handle, 0, 0)
	defer api.disconnect(proxy, owner)
	signal := api.connect(proxy, "g-signal", api.settingCallback, handle, 0, 0)
	defer api.disconnect(proxy, signal)
	for ctx.Err() == nil {
		if dirty {
			dirty = false
			send(api.read(proxy, cancel))
		}
		if ctx.Err() != nil {
			return
		}
		api.iterate(loop, 1)
		// Collapse signals already queued on this private context into one read.
		for ctx.Err() == nil && api.iterate(loop, 0) != 0 {
		}
	}
}

func (a *portalAPI) read(proxy, cancel uintptr) Snapshot {
	// Read only the appearance namespace. No desktop names or private settings are inspected.
	params := a.parse(0, "(['org.freedesktop.appearance'],)", 0, 0, 0)
	if params == 0 {
		return Snapshot{}
	}
	// NO_AUTO_START: owner loss must fall back, not repeatedly launch a failed service.
	res := a.call(proxy, "ReadAll", params, 1, 1500, cancel, 0)
	if res == 0 {
		return Snapshot{}
	}
	defer a.unref(res)
	return a.decode(res)
}

func (a *portalAPI) decode(res uintptr) Snapshot {
	if a.typeOf(res) != "(a{sa{sv}})" {
		return Snapshot{}
	}
	all := a.child(res, 0)
	defer a.unref(all)
	group := a.lookup(all, appearanceNamespace, 0)
	if group == 0 {
		return Snapshot{}
	}
	defer a.unref(group)
	preference := func(key string) Preference {
		v := a.lookup(group, key, 0)
		if v == 0 {
			return Unknown
		}
		defer a.unref(v)
		if a.typeOf(v) != "u" {
			return Unknown
		}
		switch a.uint32Value(v) {
		case 1:
			return On
		case 2:
			if key == "color-scheme" {
				return Off
			}
		}
		return NoPreference
	}
	s := Snapshot{Dark: preference("color-scheme"), HighContrast: preference("contrast"), ReduceMotion: preference("reduced-motion")}
	v := a.lookup(group, "accent-color", 0)
	if v != 0 {
		defer a.unref(v)
		if a.typeOf(v) == "(ddd)" {
			var rgb [3]float64
			for i := range rgb {
				c := a.child(v, uintptr(i))
				rgb[i] = a.double(c)
				a.unref(c)
			}
			s.Accent = portalAccent(rgb)
		}
	}
	return s
}

func portalAccent(rgb [3]float64) core.Color {
	var color uint32
	for _, v := range rgb {
		if math.IsNaN(v) || v < 0 || v > 1 {
			return 0
		}
		color = color<<8 | uint32(math.Round(v*255))
	}
	return core.RGB(color)
}

// All callbacks run on the proxy's private thread-default main context.
func markPortalDirty(handle uintptr) {
	if v, ok := portalClients.Load(handle); ok {
		*v.(*bool) = true
	}
}

// portalAPI binds the GIO/GLib already shipped with the Linux frontend.
type portalAPI struct {
	contextNew, cancelNew                                                     func() uintptr
	pushContext, popContext, contextUnref, wakeup, cancel, objectUnref, unref func(uintptr)
	iterate                                                                   func(uintptr, int32) int32
	newProxy                                                                  func(int32, uint32, uintptr, string, string, string, uintptr, uintptr) uintptr
	connect                                                                   func(uintptr, string, uintptr, uintptr, uintptr, uint32) uintptr
	disconnect                                                                func(uintptr, uintptr)
	parse                                                                     func(uintptr, string, uintptr, uintptr, uintptr) uintptr
	call                                                                      func(uintptr, string, uintptr, uint32, int32, uintptr, uintptr) uintptr
	typeOf                                                                    func(uintptr) string
	child                                                                     func(uintptr, uintptr) uintptr
	lookup                                                                    func(uintptr, string, uintptr) uintptr
	uint32Value                                                               func(uintptr) uint32
	stringValue                                                               func(uintptr, uintptr) string
	equalString                                                               func(uintptr, string) int32
	double                                                                    func(uintptr) float64
	ownerCallback, settingCallback                                            uintptr
}

func bindPortal() *portalAPI {
	lib, err := purego.Dlopen("libgio-2.0.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	a := &portalAPI{}
	for _, b := range []struct {
		ptr  any
		name string
	}{
		{&a.contextNew, "g_main_context_new"}, {&a.pushContext, "g_main_context_push_thread_default"}, {&a.popContext, "g_main_context_pop_thread_default"}, {&a.contextUnref, "g_main_context_unref"}, {&a.wakeup, "g_main_context_wakeup"}, {&a.iterate, "g_main_context_iteration"},
		{&a.cancelNew, "g_cancellable_new"}, {&a.cancel, "g_cancellable_cancel"}, {&a.objectUnref, "g_object_unref"}, {&a.newProxy, "g_dbus_proxy_new_for_bus_sync"}, {&a.connect, "g_signal_connect_data"}, {&a.disconnect, "g_signal_handler_disconnect"},
		{&a.parse, "g_variant_parse"}, {&a.call, "g_dbus_proxy_call_sync"}, {&a.typeOf, "g_variant_get_type_string"}, {&a.child, "g_variant_get_child_value"}, {&a.lookup, "g_variant_lookup_value"}, {&a.uint32Value, "g_variant_get_uint32"}, {&a.equalString, "g_str_equal"}, {&a.stringValue, "g_variant_get_string"}, {&a.double, "g_variant_get_double"}, {&a.unref, "g_variant_unref"},
	} {
		addr, err := purego.Dlsym(lib, b.name)
		if err != nil {
			_ = purego.Dlclose(lib)
			return nil
		}
		purego.RegisterFunc(b.ptr, addr)
	}
	a.ownerCallback = purego.NewCallback(func(_, _, handle uintptr) uintptr { markPortalDirty(handle); return 0 })
	a.settingCallback = purego.NewCallback(func(_, _, name, params, handle uintptr) uintptr {
		if a.equalString(name, "SettingChanged") == 0 || a.typeOf(params) != "(ssv)" {
			return 0
		}
		group := a.child(params, 0)
		defer a.unref(group)
		if a.stringValue(group, 0) == appearanceNamespace {
			markPortalDirty(handle)
		}
		return 0
	})
	return a
}
