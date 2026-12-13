// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/appearance"
	"pingwink/internal/config"
	"pingwink/internal/ui/design/gtk"
	paint "pingwink/internal/ui/foundation/color"
)

func TestWindowDesign(t *testing.T) {
	var subscriptions, stops atomic.Int32
	sends := make(chan func(appearance.Snapshot), 2)
	closed := make(chan struct{})
	var push func(appearance.Snapshot)
	desktop := Desktop{
		Native: func(ctx context.Context, send func(appearance.Snapshot)) {
			subscriptions.Add(1)
			sends <- send
			<-ctx.Done()
			send(appearance.Snapshot{Dark: appearance.On})
			close(closed)
		},
		Toolkit: func(post func(func()), send func(appearance.Snapshot)) func() {
			subscriptions.Add(1)
			push = func(s appearance.Snapshot) { post(func() { send(s) }) }
			return func() { stops.Add(1) }
		},
	}
	prefs := config.NewPrefsStore(t.TempDir(), config.DefaultPreferences())
	var current paint.Surfaces
	var reduced, dark bool
	var theme *core.Theme
	var detach func()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mounted := core.NewSignal(cx, true)
		detach = func() { mounted.Set(false) }
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if !mounted.Get() {
				return core.Text{Content: "closed"}
			}
			d := BindDesign(cx, desktop, prefs)
			d.Attach(cx)
			cx.Effect(func() {
				current = gtk.Colors(cx)
				reduced = gtk.ReducedMotion(cx)
				dark = cx.Dark()
				theme = cx.Theme()
			})
			return core.Dynamic(func(cx *core.Scope) core.Node {
				d.Attach(cx)
				return core.Input{TestID: "field", StyleFunc: func() core.Style { return gtk.Entry(cx) }}
			})
		})
	}, nsgotest.Locale("en"))
	var native func(appearance.Snapshot)
	select {
	case native = <-sends:
	case <-time.After(time.Second):
		t.Fatal("no source")
	}
	push(appearance.Snapshot{Dark: appearance.On, Accent: core.RGB(0x9453ac), ReduceTransparency: appearance.On})
	app.Settle()
	if subscriptions.Load() != 2 || !dark || !current.ReduceTransparency {
		t.Fatalf("observers %d, dark %v, surfaces %+v", subscriptions.Load(), dark, current)
	}
	initial := theme
	app.Focus("id:field")
	app.Type("id:field", "ab🌱")
	app.Select("id:field", 4, 1)
	app.Compose("id:field", "猫")
	before := app.Find("id:field").ID
	native(appearance.Snapshot{Dark: appearance.Off, Accent: core.RGB(0), ReduceMotion: appearance.On, ReduceTransparency: appearance.Off})
	app.Settle()
	if dark || !reduced || current.ReduceTransparency || current != paint.System(paint.SystemFacts{Accent: core.RGB(0)}).Light || theme == initial || current.Window != theme.Light.Background {
		t.Fatalf("portal did not override toolkit: %v %v %+v", dark, reduced, current)
	}
	portalTheme := theme
	prefs.Update(func(p *config.Preferences) {
		p.Appearance = config.AppearanceDark
		p.Blur = true
	})
	app.Settle()
	if !dark || theme != portalTheme || theme.Dark.Focus != current.Focus {
		t.Fatal("rebuilt pair on polarity or effect change")
	}
	native(appearance.Snapshot{})
	app.Settle()
	if reduced || !current.ReduceTransparency || !dark {
		t.Fatal("stale facts after source loss")
	}
	prefs.Update(func(p *config.Preferences) { p.Appearance = config.AppearanceSystem })
	native(appearance.Snapshot{Dark: appearance.NoPreference, HighContrast: appearance.On})
	app.Settle()
	if !current.HighContrast || !dark || current.Window != core.RGB(0) {
		t.Fatal("recovery or high contrast lost")
	}
	app.SetEnvironment(core.Environment{ReduceMotion: true, IncreaseContrast: true, FontScale: 1.6})
	native(appearance.Snapshot{Dark: appearance.Off, HighContrast: appearance.Off, ReduceMotion: appearance.Off})
	app.Settle()
	if !reduced || !current.HighContrast || dark {
		t.Fatal("host accessibility requests ignored")
	}
	field := app.Find("id:field")
	if field.ID != before || !field.Focused || field.Composing != "猫" || field.Text != "ab🌱" || field.Selection != (core.TextRange{Start: 4, End: 1}) {
		t.Fatalf("editor changed on theme update: %d %v %q %q %+v", field.ID, field.Focused, field.Composing, field.Text, field.Selection)
	}
	prefs.Update(func(p *config.Preferences) { p.ManualColor = true; p.Seed = 0x269275 })
	app.Settle()
	pinned := theme
	prefs.Update(func(p *config.Preferences) {
		p.Language = "zh-Hans"
		p.Blur = false
	})
	native(appearance.Snapshot{Accent: core.RGB(0xffffff), Background: core.RGB(0)})
	app.Settle()
	if theme != pinned || !current.HighContrast {
		t.Fatal("inactive preferences or desktop pigment changed dynamic colors")
	}
	prefs.Update(func(p *config.Preferences) { p.ManualColor = false })
	app.Settle()
	if theme == pinned {
		t.Fatal("source not live")
	}
	pinned = theme
	prefs.Update(func(p *config.Preferences) { p.Seed = 0xc88800 })
	app.Settle()
	if v := app.Find("id:field"); theme != pinned || v.ID != before || !v.Focused || v.Composing != "猫" || v.Selection != field.Selection {
		t.Fatal("palette change lost editor state or used inactive seed")
	}
	app.Post(detach)
	app.Settle()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("source still running")
	}
	push(appearance.Snapshot{})
	app.Settle()
	if stops.Load() != 1 || subscriptions.Load() != 2 || app.Exists("id:field") {
		t.Fatal("design survived disposal")
	}
}

func TestFactPriority(t *testing.T) {
	if !preferred(appearance.NoPreference, appearance.On, false) || preferred(appearance.Off, appearance.On, true) {
		t.Fatal("off confused with no preference")
	}
	if opaque(core.RGBA(0x223344, .4), core.RGB(0), core.RGB(0xffffff)) != core.RGB(0) {
		t.Fatal("invalid accent took precedence")
	}
}
