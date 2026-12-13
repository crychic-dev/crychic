// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import "testing"

func TestObservationStaysOnOwningQueues(t *testing.T) {
	var mainQueue, graphQueue []func()
	dispatch := func(fn func()) { mainQueue = append(mainQueue, fn) }
	post := func(fn func()) { graphQueue = append(graphQueue, fn) }
	run := func(queue *[]func()) {
		t.Helper()
		if len(*queue) == 0 {
			t.Fatal("expected queued work")
		}
		fn := (*queue)[0]
		*queue = (*queue)[1:]
		fn()
	}
	var counts, reads, updates int
	var observer uintptr
	api := func() *gtkAccentAPI {
		return &gtkAccentAPI{
			settings: func() uintptr { return 1 }, settingsType: func() uintptr { return 1 },
			classPeek: func(uintptr) uintptr { return 2 }, findProperty: func(uintptr, string) uintptr { return 3 },
			property:   func(uintptr, string, *[3]uint64) { reads++ },
			boxed:      func(*[3]uint64) *[4]float32 { return &[4]float32{0, 0, 0, 1} },
			unset:      func(*[3]uint64) {},
			connect:    func(_ uintptr, _ string, _, id, _ uintptr, _ uint32) uintptr { counts++; observer = id; return 7 },
			disconnect: func(uintptr, uintptr) { counts-- },
		}
	}
	apply := func(value Snapshot) {
		if value.Accent != 0xff {
			t.Fatal("black lost")
		}
		updates++
	}
	cancel := observeGTK(dispatch, post, apply, api)
	cancel()
	run(&mainQueue)
	run(&mainQueue)
	if counts != 0 || reads != 0 || len(graphQueue) != 0 {
		t.Fatal("mounted a closed observer")
	}
	close := observeGTK(dispatch, post, apply, api)
	if counts != 0 {
		t.Fatal("GTK accessed from graph")
	}
	run(&mainQueue)
	if counts != 1 || updates != 0 {
		t.Fatal("graph accessed from GTK")
	}
	run(&graphQueue)
	if updates != 1 {
		t.Fatal("first update missing")
	}
	callback, ok := gtkObservers.Load(observer)
	if !ok {
		t.Fatal("observer missing")
	}
	callback.(func())()
	run(&mainQueue)
	close()
	close()
	run(&graphQueue)
	run(&mainQueue)
	if _, ok := gtkObservers.Load(observer); ok || counts != 0 || reads != 2 || updates != 1 || len(mainQueue) != 0 {
		t.Fatal("leaked or delivered after close")
	}
}
