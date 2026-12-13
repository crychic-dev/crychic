// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// GTK 4.24 exposes the desktop accent even without a Settings portal. Older GTKs
// leave it unspecified; there is no portable host surface palette to query.
type gtkAccentAPI struct {
	settings     func() uintptr
	settingsType func() uintptr
	classPeek    func(uintptr) uintptr
	findProperty func(uintptr, string) uintptr
	property     func(uintptr, string, *[3]uint64)
	boxed        func(*[3]uint64) *[4]float32
	unset        func(*[3]uint64)
	connect      func(uintptr, string, uintptr, uintptr, uintptr, uint32) uintptr
	disconnect   func(uintptr, uintptr)
	callback     uintptr
}

var (
	loadGTKAccent = sync.OnceValue(bindGTKAccent)
	gtkObservers  sync.Map
	nextObserver  atomic.Uintptr
)

func bindGTKAccent() *gtkAccentAPI {
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var minor func() uint32
	purego.RegisterLibFunc(&minor, lib, "gtk_get_minor_version")
	if minor() < 24 {
		_ = purego.Dlclose(lib)
		return nil
	}
	g := &gtkAccentAPI{}
	purego.RegisterLibFunc(&g.settings, lib, "gtk_settings_get_default")
	purego.RegisterLibFunc(&g.settingsType, lib, "gtk_settings_get_type")
	purego.RegisterLibFunc(&g.classPeek, lib, "g_type_class_peek")
	purego.RegisterLibFunc(&g.findProperty, lib, "g_object_class_find_property")
	purego.RegisterLibFunc(&g.property, lib, "g_object_get_property")
	purego.RegisterLibFunc(&g.boxed, lib, "g_value_get_boxed")
	purego.RegisterLibFunc(&g.unset, lib, "g_value_unset")
	purego.RegisterLibFunc(&g.connect, lib, "g_signal_connect_data")
	purego.RegisterLibFunc(&g.disconnect, lib, "g_signal_handler_disconnect")
	g.callback = purego.NewCallback(func(_, _, id uintptr) uintptr {
		if f, ok := gtkObservers.Load(id); ok {
			f.(func())()
		}
		return 0
	})
	return g
}

// WatchToolkit observes the initialized GTK thread's public accent setting from the nsgo graph.
func WatchToolkit(post func(func()), send func(Snapshot)) func() {
	return observeGTK(PostGTK, post, send, loadGTKAccent)
}

func (g *gtkAccentAPI) watch(post func(func()), send func(Snapshot)) func() {
	if g == nil {
		return func() {}
	}
	settings := g.settings()
	if settings == 0 {
		return func() {}
	}
	class := g.classPeek(g.settingsType())
	if class == 0 || g.findProperty(class, "gtk-accent-color") == 0 {
		return func() {}
	}
	read := func() {
		var value [3]uint64
		g.property(settings, "gtk-accent-color", &value)
		defer g.unset(&value)
		s := Snapshot{}
		if rgba := g.boxed(&value); rgba != nil && rgba[3] == 1 {
			s.Accent = portalAccent([3]float64{float64(rgba[0]), float64(rgba[1]), float64(rgba[2])})
		}
		send(s)
	}
	id := nextObserver.Add(1)
	var pending, closed bool
	gtkObservers.Store(id, func() {
		if pending || closed {
			return
		}
		pending = true
		post(func() {
			pending = false
			if !closed {
				read()
			}
		})
	})
	handler := g.connect(settings, "notify::gtk-accent-color", g.callback, id, 0, 0)
	read()
	return func() {
		closed = true
		gtkObservers.Delete(id)
		g.disconnect(settings, handler)
	}
}
