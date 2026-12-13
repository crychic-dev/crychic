// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"pingwink/internal/locales"
	"pingwink/internal/ui/foundation/icons"
	"pingwink/internal/ui/foundation/motion"
	"pingwink/internal/ui/foundation/typography"
)

func Symbol(cx *core.Scope, svg *core.SVG) core.Icon {
	return icons.Glyph(cx, svg, 18, func() core.Color { return Colors(cx).Text })
}

// Hint follows base.Tooltip's pointer and keyboard policy. Its content
// stays mounted even while hidden, so drive the scale from visibility.
func Hint(cx *core.Scope, label func() string) base.Tooltip {
	open := core.NewSignal(cx, false)
	amount := motion.Progress(cx, func() bool { return ReducedMotion(cx) }, motion.Overlay, open.Get)
	text := Line(cx, label, typography.Body)
	text.MaxLines = 0
	return base.Tooltip{Open: open.Get, OnOpenChange: func(next bool, _ base.Reason) { open.Set(next) },
		PopupStyleFunc: func() core.Style {
			return Backdrop(cx, core.Style{Background: Colors(cx).Popup, Padding: core.Symmetric(6, 12), CornerRadius: 9, Transform: core.Transform{Scale: float32(.97 + .03*amount())}})
		},
		Children: []core.Node{text}}
}

func IconAction(cx *core.Scope, key string, label func() string, svg *core.SVG, run func()) base.Button {
	b := Action(cx, key, label, run)
	b.Tooltip = Hint(cx, label)
	b.StyleFunc = func() core.Style { s := Flat(cx); s.Padding = core.All(6); return s }
	b.Children = []core.Node{Symbol(cx, svg)}
	return b
}

// Apply keeps the same hit area, tab stop and allocation for every phase.
func Apply(cx *core.Scope, key string, label func() string, run func(), pending, disabled func() bool) base.Button {
	b := IconAction(cx, key, label, lucide.Check(), run)
	b.Busy = pending
	b.Disabled = func() bool { return pending() || disabled() }
	b.StyleFunc = func() core.Style {
		s := Flat(cx)
		edge := max(core.Points(36), 12+18*core.Points(cx.Env().FontScale()))
		s.Width = core.Pt(edge)
		s.Height = core.Pt(edge)
		s.Padding = core.All(6)
		return s
	}
	b.Children = []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		if pending() {
			if ReducedMotion(cx) {
				return Symbol(cx, lucide.Ellipsis())
			}
			return ui.ProgressRing{Size: 18, Indeterminate: func() bool { return true }, LabelFunc: func() string { return locales.ModalLoading(cx) }, Tint: func() core.Color { return Colors(cx).Focus }}
		}
		return icons.Glyph(cx, lucide.Check(), 18, func() core.Color {
			if disabled() {
				return Colors(cx).Secondary
			}
			return Colors(cx).Text
		})
	})}
	return b
}
