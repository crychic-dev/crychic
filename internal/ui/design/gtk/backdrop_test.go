// Copyright (C) 2026 Pingwink Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/ui/foundation/color"
)

func TestBackdropContrast(t *testing.T) {
	minimum := 21.0
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var p color.Surfaces
		current.Provide(cx, Design{Blur: func() bool { return true }, colors: func() color.Surfaces { return p }})
		for i := range 256 {
			seed := core.RGB(uint32(i) * 7919 * 0x010101 & 0xffffff)
			for _, facts := range []color.SystemFacts{{}, {HighContrast: true}, {ReduceTransparency: true}} {
				pair := (color.Source{Seed: seed}).Resolve(facts)
				for _, p = range []color.Surfaces{pair.Light, pair.Dark} {
					for _, c := range []core.Color{p.Popup, p.Card, p.Hover, p.Reading, p.Feedback} {
						style := Backdrop(cx, core.Style{Background: c})
						if facts.HighContrast || facts.ReduceTransparency {
							if style.Background != c || len(style.BackdropFilters) != 0 {
								t.Fatal("unnecessary sampling")
							}
							continue
						}
						if len(style.BackdropFilters) != 1 || len(style.Filters) != 0 || byte(style.Background) == 255 {
							t.Fatal("missing bounded backdrop")
						}
						for _, under := range []core.Color{core.RGB(0), core.RGB(0xffffff)} {
							bg := style.Background.Over(under)
							inks := []core.Color{p.Text, p.Secondary}
							if c == p.Feedback {
								inks = []core.Color{p.FeedbackText}
							} else {
								if color.Contrast(p.Focus, bg) < 3 {
									t.Fatalf("seed %08x: focus %08x over %08x", seed, p.Focus, bg)
								}
								if c == p.Hover || c == p.Card || c == p.Reading {
									if color.Contrast(p.Range, bg) < 1.2 {
										t.Fatalf("seed %08x: selection %08x over %08x", seed, p.Range, bg)
									}
									inks = append(inks, p.Link)
								}
							}
							for _, ink := range inks {
								ratio := color.Contrast(ink.Over(bg), bg)
								minimum = math.Min(minimum, ratio)
								if ratio < 4.5 {
									t.Fatalf("seed %08x: %08x over %08x (surface %08x) %.3f", seed, ink, bg, c, ratio)
								}
							}
						}
					}
				}
			}
		}
		return core.View{}
	})
	t.Logf("minimum filtered text contrast %.3f", minimum)
}
