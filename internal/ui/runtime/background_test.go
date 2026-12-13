// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/config"
	"pingwink/internal/ui/features/settings/appearance"
)

func TestBackgroundOwnership(t *testing.T) {
	var controls appearance.Background
	var pending []func(string, error)
	var open *core.Signal[bool]
	live := true
	calls := 0
	p := config.DefaultPreferences()
	prepared := make(chan context.Context, 1)
	files := BackgroundFiles{
		Pick: func(_ *core.Scope, done func(string, error)) { pending = append(pending, done) },
		Prepare: func(ctx context.Context, path string) (*image.RGBA, func() error, error) {
			if path != "current" {
				t.Error("decoded stale pick")
			}
			prepared <- ctx
			<-ctx.Done()
			return image.NewRGBA(image.Rect(0, 0, 1, 1)), func() error { calls++; return nil }, nil
		},
	}
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		view := newBackdrop(cx, p, files)
		open = core.NewSignal(cx, true)
		return core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
			controls = view.controls(cx, func() bool { return live }, func(edit func(*config.Preferences)) { edit(&p); view.reflect(p) })
			return core.Text{ContentFunc: func() string {
				if controls.Busy() {
					return "busy"
				}
				return string(view.view.Get().Pattern)
			}}
		}}
	})
	run := func(f func()) { ui.Post(f); ui.Settle() }
	run(func() {
		controls.Import()
		controls.Import()
		pending[0]("obsolete", nil)
		if !controls.Busy() {
			t.Error("old picker released current operation")
		}
		pending[1]("current", nil)
	})
	var held context.Context
	select {
	case held = <-prepared:
	case <-time.After(time.Second):
		t.Fatal("no decode")
	}
	run(func() { controls.Choose(config.ChatPatternGarden) })
	if held.Err() == nil {
		t.Fatal("work survived choice")
	}
	run(func() {
		controls.Import()
		live = false
		pending[2]("lost account", nil)
		live = true
		controls.Import()
		pending[3]("current", nil)
	})
	select {
	case held = <-prepared:
	case <-time.After(time.Second):
		t.Fatal("no second decode")
	}
	run(func() { open.Set(false) })
	if held.Err() == nil || calls != 0 || p.ChatPattern != config.ChatPatternGarden {
		t.Fatal("published after visit closed")
	}
}
