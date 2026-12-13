// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

func (o Options) colors(cx *core.Scope) core.Node {
	source := func(key string, title label, manual bool) gtk.Choice {
		return o.option(cx, key, title, func(v Values) bool { return v.Manual == manual }, func(p *config.Preferences) { p.ManualColor = manual })
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		gtk.Choices(cx, "color-source", func() string { return locales.AppearanceColorScheme(cx) }, source("source-auto", locales.ColorAutomatic, false), source("source-manual", locales.ColorManual, true)),
		core.Show{When: func() bool { return o.Values().Manual }, Then: o.seedControls},
	}}
}

func (o Options) seedControls(cx *core.Scope) core.Node {
	channel := func(key string, title label, shift uint) core.Node {
		return gtk.Slider(cx, key, func() string { return title(cx) }, 255, func() int { return int(o.Values().Seed >> shift & 255) }, strconv.Itoa, func(n int) {
			if o.Apply != nil {
				o.Apply(func(p *config.Preferences) {
					if p.ManualColor {
						p.Seed = p.Seed&^(255<<shift) | uint32(n)<<shift
					}
				})
			}
		}, func() bool { return o.Apply == nil })
	}
	swatch := core.View{TestID: "seed-color", StyleFunc: func() core.Style {
		return core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 16, Background: core.RGB(o.Values().Seed), OutlineColor: gtk.Colors(cx).Secondary, OutlineWidth: 1}
	}}
	sample := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{swatch, gtk.Line(cx, func() string { return fmt.Sprintf("#%06X", o.Values().Seed) }, typography.Body)}}
	return gtk.Expanded(cx, gtk.Group(cx, sample, channel("seed-red", locales.ColorRed, 16), channel("seed-green", locales.ColorGreen, 8), channel("seed-blue", locales.ColorBlue, 0)))
}
