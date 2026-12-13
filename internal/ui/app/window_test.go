// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/config"
	"pingwink/internal/ui/runtime"
)

func TestOpeningClockAndLateResults(t *testing.T) {
	var results []func(*Connection)
	var lifetime context.Context
	w := Window{Preferences: config.NewPrefsStore(t.TempDir(), config.DefaultPreferences()),
		Open: func(ctx context.Context, _ func(), done func(*Connection)) {
			lifetime = ctx
			results = append(results, done)
		}}
	clock := core.NewManualClock(time.Unix(100, 0))
	var closeWindow func()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open := core.NewSignal(cx, true)
		closeWindow = func() { open.Set(false) }
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if !open.Get() {
				return core.Text{Content: "closed"}
			}
			return w.mount(cx, runtime.Desktop{})
		})
	}, nsgotest.Clock(clock), nsgotest.Locale("en"))
	if len(results) != 1 {
		t.Fatal("no opening attempt")
	}
	app.Advance(199 * time.Millisecond)
	if app.Exists("id:progress") {
		t.Fatal("early progress")
	}
	app.Advance(time.Millisecond)
	app.Find("id:progress")
	results[0](nil)
	app.Settle()
	app.Press("id:retry-start")
	if len(results) != 2 {
		t.Fatal("expected one retry")
	}
	results[0](&Connection{})
	app.Settle()
	if app.Exists("id:progress") || app.Exists("text:Client unavailable") {
		t.Fatal("late completion or progress flash")
	}
	app.Post(closeWindow)
	app.Settle()
	if lifetime.Err() == nil {
		t.Fatal("opening not cancelled")
	}
	results[1](nil)
	app.Settle()
	app.Find("text:closed")
	if app.Exists("id:retry-start") {
		t.Fatal("disposed window resurrected")
	}
}
