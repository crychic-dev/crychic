// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSystemPairs(t *testing.T) {
	if math.Abs(Contrast(core.RGB(0), core.RGB(0xffffff))-21) > 1e-9 {
		t.Fatal("black/white reference")
	}
	ratios := make(minima)
	worst := [3]float64{21, 21, 21}
	for _, accent := range []core.Color{0, core.RGB(0), core.RGB(0xffffff), core.RGB(0x777777), core.RGB(0x3584e4), core.RGB(0xeeeeee), core.RGBA(0xff0000, 0.3)} {
		for _, high := range []bool{false, true} {
			facts := SystemFacts{HighContrast: high, Accent: accent}
			for _, opaque := range []bool{false, true} {
				facts.ReduceTransparency = opaque
				pair := System(facts)
				for _, p := range []Surfaces{pair.Light, pair.Dark} {
					ratios.observe(t, p)
					check := func(kind int, a, b core.Color) {
						ratio := Contrast(a, b)
						worst[kind] = min(worst[kind], ratio)
						if ratio < [3]float64{4.5, 3, 1.2}[kind] {
							t.Fatalf("class %d: %08x against %08x: %.5f (%+v)", kind, a, b, ratio, facts)
						}
					}
					for _, surface := range []core.Color{p.Window, p.Card, p.Hover, p.Active, p.Container, p.Sidebar} {
						check(0, p.Text, surface)
						check(0, p.Secondary, surface)
						check(1, p.Focus, surface)
					}
					check(0, p.FeedbackText, p.Feedback)
					check(0, p.PortraitText, p.Portrait)
					check(0, p.OnAccent, p.Accent)
					check(1, p.Focus, p.Selection)
					check(0, p.Text, p.Selection)
					check(2, p.Card, p.Selection)
					check(2, p.Window, p.Selection)
				}
			}
		}
	}
	t.Logf("system composite minima: %v", ratios)
	t.Logf("minimum text, shape, selection contrast: %v", worst)
}

func TestBlackIsNotAbsent(t *testing.T) {
	black := core.RGB(0)
	p := System(SystemFacts{Accent: black})
	if p != (Source{Seed: black}).Resolve(SystemFacts{}) || p.Dark.Focus == black {
		t.Fatal("black was dropped or used unreadably")
	}
	if p == System(SystemFacts{}) {
		t.Fatal("absence indistinguishable from black")
	}
}
