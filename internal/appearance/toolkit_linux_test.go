// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"os"
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
)

func TestToolkitAccentLifecycle(t *testing.T) {
	var observed []Snapshot
	var queued []func()
	var callback uintptr
	rgba := [4]float32{0, 0, 0, 1}
	released, disconnected := 0, false
	g := &gtkAccentAPI{
		settings:     func() uintptr { return 77 },
		settingsType: func() uintptr { return 1 },
		classPeek: func(kind uintptr) uintptr {
			if kind != 1 {
				t.Fatal("bad type")
			}
			return 2
		},
		findProperty: func(class uintptr, property string) uintptr {
			if class != 2 || property != "gtk-accent-color" {
				t.Fatal("bad property lookup")
			}
			return 3
		},
		property: func(obj uintptr, name string, _ *[3]uint64) {
			if obj != 77 || name != "gtk-accent-color" {
				t.Fatal("unexpected property")
			}
		},
		boxed: func(*[3]uint64) *[4]float32 { return &rgba },
		unset: func(*[3]uint64) { released++ },
		connect: func(obj uintptr, signal string, fn, id, _ uintptr, _ uint32) uintptr {
			if obj != 77 || signal != "notify::gtk-accent-color" {
				t.Fatal("unexpected subscription")
			}
			callback = id
			return 23
		},
		disconnect: func(obj, handler uintptr) { disconnected = obj == 77 && handler == 23 },
	}
	send := func(s Snapshot) { observed = append(observed, s) }
	post := func(f func()) { queued = append(queued, f) }
	(*gtkAccentAPI)(nil).watch(post, send)()
	missing := *g
	missing.findProperty = func(uintptr, string) uintptr { return 0 }
	missing.watch(post, send)()
	missing.classPeek = func(uintptr) uintptr { return 0 }
	missing.watch(post, send)()
	if callback != 0 || released != 0 {
		t.Fatal("subscribed without a valid property")
	}
	if len(observed) != 0 {
		t.Fatal("unavailable property supplied a value")
	}
	stop := g.watch(post, send)
	if len(observed) != 1 || observed[0].Accent != 0xff {
		t.Fatal("valid black was lost")
	}
	notify, ok := gtkObservers.Load(callback)
	if !ok {
		t.Fatal("not connected")
	}
	for range 8 {
		notify.(func())()
	}
	if len(queued) != 1 || released != 1 {
		t.Fatal("notification storm was not posted once")
	}
	rgba[3] = 0
	queued[0]()
	if len(observed) != 2 || observed[1] != (Snapshot{}) || released != 2 {
		t.Fatal("unavailable accent did not clear")
	}
	notify.(func())()
	stop()
	queued[1]()
	if _, ok := gtkObservers.Load(callback); ok || !disconnected || released != 2 || len(observed) != 2 {
		t.Fatal("late read or leaked subscription")
	}
}

func TestLiveGTKAppearance(t *testing.T) {
	if os.Getenv("PINGWINK_TEST_DESKTOP_PORTAL") != "1" {
		t.Skip("opt in on a desktop session")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var initCheck func() int32
	purego.RegisterLibFunc(&initCheck, lib, "gtk_init_check")
	if initCheck() == 0 {
		t.Fatal("GTK could not open the display")
	}
	if loadGTKAccent() == nil {
		t.Skip("GTK does not expose gtk-accent-color")
	}
	var read bool
	stop := WatchToolkit(func(f func()) { f() }, func(s Snapshot) {
		read = true
		t.Logf("toolkit: accent=%08x background=%08x foreground=%08x contrast=%d", uint32(s.Accent), uint32(s.Background), uint32(s.Foreground), s.HighContrast)
	})
	var iterate func(uintptr, int32) int32
	purego.RegisterLibFunc(&iterate, lib, "g_main_context_iteration")
	for range 64 {
		if read || iterate(0, 0) == 0 {
			break
		}
	}
	stop()
	drained := false
	PostGTK(func() { drained = true })
	for range 64 {
		if drained || iterate(0, 0) == 0 {
			break
		}
	}
	if !drained {
		t.Fatal("GTK cleanup queue did not drain")
	}
	if !read {
		t.Fatal("no toolkit snapshot")
	}
}
