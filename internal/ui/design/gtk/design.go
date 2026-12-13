// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	paint "pingwink/internal/ui/foundation/color"
	"pingwink/internal/ui/foundation/typography"
)

// Design shares read-only values. Attaching another surface opens no platform
// service and cannot change the window's source or accessibility preferences.
type Design struct {
	Blur          func() bool
	colors        func() paint.Surfaces
	dark, reduced func() bool
	theme         func() *core.Theme
}

func NewDesign(cx *core.Scope, pair func() paint.Pair, dark, reduced func() bool) Design {
	selected := core.NewMemo(cx, func() paint.Surfaces {
		if dark() {
			return pair().Dark
		}
		return pair().Light
	})
	theme := core.NewMemo(cx, func() *core.Theme {
		p := pair()
		t := core.DefaultTheme()
		t.Radius = 16
		apply(&t.Light, p.Light)
		apply(&t.Dark, p.Dark)
		return t
	})
	return Design{colors: selected.Get, theme: theme.Get, dark: dark, reduced: reduced}
}

func apply(t *core.Palette, p paint.Surfaces) {
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = p.Window, p.Card, p.Hover, p.Active
	t.Text, t.TextMuted = p.Text, p.Secondary
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = p.Accent, p.Accent, p.Accent, p.OnAccent
	t.Focus, t.Selection, t.Scrollbar = p.Focus, p.Selection, p.Secondary
}

var current = core.NewKey[Design]("pingwink.gtk", Design{})

func (d Design) Attach(cx *core.Scope) bool {
	if d.colors == nil || d.theme == nil || d.dark == nil || d.reduced == nil {
		return false
	}
	current.Provide(cx, d)
	apply := func() {
		cx.SetTheme(d.theme())
		if d.dark() {
			cx.SetSubtreeAppearance(core.AppearanceDark)
		} else {
			cx.SetSubtreeAppearance(core.AppearanceLight)
		}
	}
	// Establish the scope before any child first looks up its inherited theme.
	cx.Untrack(apply)
	cx.Effect(apply)
	return true
}

func Colors(cx *core.Scope) paint.Surfaces { return current.Use(cx).colors() }
func ReducedMotion(cx *core.Scope) bool    { return current.Use(cx).reduced() }

// Backdrop applies one bounded filter to the panel, never to its content.
// Returning a fresh style removes both the sampling and tint on disable.
func Backdrop(cx *core.Scope, s core.Style) core.Style {
	d := current.Use(cx)
	if d.Blur == nil || !d.Blur() || s.Background == 0 {
		return s
	}
	p := d.colors()
	if p.HighContrast || p.ReduceTransparency {
		return s
	}
	s.BackdropFilters = []core.Filter{core.Blur(10)}
	s.Background = paint.BackdropTint(s.Background)
	return s
}

func Progress(cx *core.Scope, label func() string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if ReducedMotion(cx) {
			return Line(cx, label, typography.Body)
		}
		return ui.ProgressRing{TestID: "progress", Indeterminate: func() bool { return true }, LabelFunc: label, Tint: func() core.Color { return Colors(cx).Accent }}
	})
}
