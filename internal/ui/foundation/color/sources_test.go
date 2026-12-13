// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
)

// Generated independently with @material/material-color-utilities 0.4.0,
// Neutral, standard contrast, phone, SPEC_2025. Columns follow tones.
func TestNeutral2025(t *testing.T) {
	for _, tc := range []struct {
		seed uint32
		dark bool
		rgb  string
	}{
		{0x000000, false, "f9f2f2fff8f8e7e1e1f3ececfffbfffff8f8f9f2f21d1b1b6a5b5e645c5e6f576f9d3e4d"},
		{0x000000, true, "2623231d1b1b151313211f1f2e2b2c3734342a2727e7e1e1d5c2c6cfc4c5dbbdd9ffb2b9"},
		{0xffffff, false, "f5f3f3fbf9f8e4e2e2efededfefcfbfbf9f8f5f3f31b1c1c5760625c5f5f4762719e403d"},
		{0xffffff, true, "2324241b1c1c1313141f20202c2c2c343535272828e4e2e2bfc8cac4c7c7afcadcffb3ae"},
		{0x6750a4, false, "f7f2f3fdf8f9e6e1e2f1edeefffbfffdf8f9f7f2f31c1b1c615d66605d625b5c779d3e4d"},
		{0x6750a4, true, "2423241c1b1c141314201f202d2c2d363435292728e6e1e2cac4cfcac5cac4c4e4ffb2b9"},
		{0xff0000, false, "f9f2f1fff8f6e8e1e0f3ecebfffbfffff8f6f9f2f11d1b1b6c5a58655c5b7854629d3e4d"},
		{0xff0000, true, "2623231d1b1b151312221f1f2e2b2b3734332a2727e8e1e0d8c2bed0c4c2e8bbcaffb2b9"},
		{0x0000ff, false, "f7f3f3fcf8f9e5e1e2f1edeefffbfffcf8f9f7f3f31c1b1c5e5d675f5e62545e779d3e4d"},
		{0x0000ff, true, "2423241c1b1c141314201f202d2c2d353435282829e5e1e2c7c5d0c8c5cabcc6e3ffb2b9"},
		{0x135bc9, false, "f6f3f3fcf8f9e5e2e2f0edeefffbfcfcf8f9f6f3f31c1b1c5a5e6c5d5e645f5b779e403d"},
		{0x135bc9, true, "2423241c1b1c131314201f202c2c2d353435282829e5e2e2c2c6d6c6c6cdc9c2e3ffb3ae"},
		{0x7bc715, false, "f6f3f0fcf9f6e5e2dff0edeafffcf9fcf9f6f6f3f01c1c1a5c60545e5f595064499d422c"},
		{0x7bc715, true, "2424221c1c1a13131220201e2c2c2a353533282826e5e2dfc5c8bac7c7c0b7cdacffb4a3"},
		{0x3a944a, false, "f6f3f1fbf9f6e4e2e0f0edebfefcf9fbf9f6f6f3f11b1c1b5960575d5f5b4965529d422c"},
		{0x3a944a, true, "2324231b1c1b1313121f201e2c2c2b353533282827e4e2e0c2c9bdc6c7c2afceb7ffb4a3"},
		{0xd56199, false, "f9f2f2fef8f8e7e1e1f3ececfffbfffef8f8f9f2f21d1b1b695b5f645c5e6c57719d3e4d"},
		{0xd56199, true, "2523241d1b1b151313211f1f2e2b2c3734342a2728e7e1e1d4c2c7cec4c6d8bedcffb2b9"},
		{0x2190a4, false, "f5f3f3fbf9f8e4e2e2efededfefcfbfbf9f8f5f3f31b1c1c5760625c5f604961729e403d"},
		{0x2190a4, true, "2324241b1c1c1313141f20202c2c2c343535272828e4e2e2bfc8cbc4c7c8b0cadeffb3ae"},
	} {
		v := neutralTones(hue(core.RGB(tc.seed)), tc.dark)
		var got strings.Builder
		for _, sample := range []core.Color{v.window, v.reading, v.container, v.list, v.card, v.popup, v.field, v.text, v.action, v.link, v.unread, v.danger} {
			fmt.Fprintf(&got, "%06x", uint32(sample)>>8)
		}
		if got.String() != tc.rgb {
			t.Errorf("seed %06x dark %t: got %s want %s", tc.seed, tc.dark, got.String(), tc.rgb)
		}
	}
}

func TestSourceIndependence(t *testing.T) {
	p := config.DefaultPreferences()
	p.Seed = 0x45601a
	f := SystemFacts{Accent: core.RGB(p.Seed)}
	original := Active(p).Resolve(f)
	p.ManualColor = true
	if Active(p).Resolve(SystemFacts{Accent: core.RGB(0xff)}) != original {
		t.Fatal("manual source was overridden or disagrees with automatic")
	}
	p.Seed = 0x135bc9
	after := Active(p).Resolve(f)
	if original.Light.Card == after.Light.Card || original.Dark.Window == after.Dark.Window || original.Light.Unread == after.Light.Unread || original.Dark.Text == after.Dark.Text || original.Light.Entry == after.Light.Entry || original.Dark.Popup == after.Dark.Popup || original.Light.Accent == after.Light.Accent {
		t.Fatal("seed did not recolor all surfaces")
	}
}

func TestResolvedSources(t *testing.T) {
	var cases []Source
	for rgb := uint32(0); rgb <= 0xffffff; rgb += 0x010101 {
		cases = append(cases, Source{Seed: core.RGB(rgb * 7919 & 0xffffff)})
	}
	ratios := make(minima)
	worst := [3]float64{21, 21, 21}
	for _, key := range cases {
		for _, high := range []bool{false, true} {
			for _, opaque := range []bool{false, true} {
				pair := key.Resolve(SystemFacts{HighContrast: high, ReduceTransparency: opaque})
				for _, p := range []Surfaces{pair.Light, pair.Dark} {
					ratios.observe(t, p)
					check := func(name string, class int, ink, paper core.Color) {
						r := Contrast(ink.Over(paper), paper)
						if r < [3]float64{4.5, 3, 1.2}[class] {
							t.Fatalf("%+v contrast=%t opaque=%t %s %08x/%08x: %.5f", key, high, opaque, name, ink, paper, r)
						}
						worst[class] = min(worst[class], r)
					}
					for _, bg := range []core.Color{p.Entry, p.Popup, p.Card, p.Window, p.Reading, p.Container, p.Sidebar, p.Hover, p.Active} {
						check("text", 0, p.Text, bg)
						check("caption", 0, p.Secondary, bg)
						check("focus", 1, p.Focus, bg)
					}
					for _, bg := range []core.Color{p.Card, p.Reading, p.Hover} {
						check("range", 2, p.Range, bg)
					}
					check("range ink", 0, p.Text, p.Range)
					check("selected", 0, p.Text, p.Selection)
					check("selection", 2, p.Selection, p.Entry)
					check("caret", 1, p.Caret, p.Entry)
					check("selected caret", 1, p.Caret, p.Selection)
					for _, base := range []core.Color{p.Window, p.Card, p.Popup} {
						check("action", 0, p.OnAccent, p.Accent.Over(base))
					}
					check("unread", 0, p.UnreadText, p.Unread)
					check("initial", 0, p.PortraitText, p.Portrait)
					check("notice", 0, p.FeedbackText, p.Feedback)
					if opaque && (byte(p.Focus) != 255 || byte(p.Accent) != 255) {
						t.Fatal("translucent reduced focus")
					}
				}
			}
		}
	}
	t.Logf("Neutral 2025 composite minima: %v", ratios)
	t.Logf("%d polarities and access combinations, minima %v", len(cases)*8, worst)
}
