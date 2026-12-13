// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// The nsgo graph has its own goroutine. Only the GTK main loop may access GTK objects.
var gtkDispatch = sync.OnceValue(func() func(func()) {
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return func(func()) {}
	}
	var initialized func() int32
	var addIdle func(int32, uintptr, uintptr, uintptr) uint32
	purego.RegisterLibFunc(&initialized, lib, "gtk_is_initialized")
	purego.RegisterLibFunc(&addIdle, lib, "g_idle_add_full")
	var mu sync.Mutex
	var pending []func()
	run := purego.NewCallback(func(uintptr) uintptr {
		mu.Lock()
		batch := pending
		pending = nil
		mu.Unlock()
		for _, fn := range batch {
			fn()
		}
		return 0
	})
	return func(fn func()) {
		if initialized() == 0 {
			return
		}
		mu.Lock()
		pending = append(pending, fn)
		first := len(pending) == 1
		mu.Unlock()
		if first {
			addIdle(100, run, 0, 0)
		}
	}
})

// PostGTK queues GTK work in order, doing nothing when there is no initialized GTK application.
func PostGTK(fn func()) { gtkDispatch()(fn) }

func observeGTK(dispatch, post func(func()), send func(Snapshot), api func() *gtkAccentAPI) func() {
	var closed atomic.Bool
	var stop func() // main context only
	dispatch(func() {
		if closed.Load() {
			return
		}
		stop = api().watch(dispatch, func(value Snapshot) {
			post(func() {
				if !closed.Load() {
					send(value)
				}
			})
		})
	})
	return func() {
		if closed.Swap(true) {
			return
		}
		dispatch(func() {
			if stop != nil {
				stop()
			}
		})
	}
}
