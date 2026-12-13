// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// Measure rendered colors, including translucent outlines. The message backing
// is also asserted on mounted cells in TestChatPatternPickerAppliesAndPersists.
type minima map[string]float64

func (m minima) observe(t *testing.T, p Surfaces) {
	t.Helper()
	sample := func(name string, ink, bg core.Color, threshold float64) {
		t.Helper()
		if byte(bg) != 255 {
			t.Fatalf("%s: not a final surface %08x", name, bg)
		}
		got := Contrast(ink.Over(bg), bg)
		if got < threshold {
			t.Fatalf("%s %08x over %08x: %.6f < %.1f (%+v)", name, ink, bg, got, threshold, p)
		}
		if last, ok := m[name]; !ok || got < last {
			m[name] = got
		}
	}
	selected := p.Selection.Over(p.Entry)
	sample("selection", p.Selection, p.Entry, 1.2)
	sample("caret", p.Caret, p.Entry, 3)
	sample("selected-caret", p.Caret, selected, 3)
	sample("editor", p.Text, p.Entry, 4.5)
	sample("selected-text", p.Text, selected, 4.5)
	sample("placeholder", p.Secondary, p.Entry, 4.5)
	sample("feedback", p.FeedbackText, p.Feedback, 4.5)
	for _, bg := range []core.Color{p.Popup, p.Active, p.Hover} {
		sample("overlay", p.Text, bg, 4.5)
		sample("overlay-secondary", p.Secondary, bg, 4.5)
		sample("overlay-focus", p.Focus, bg, 3)
	}
	for _, surface := range []core.Color{p.Reading, p.Card, p.Hover} {
		if byte(surface) != 255 {
			t.Fatalf("exposed decoration behind message: %08x", surface)
		}
		for _, under := range []core.Color{core.RGB(0), core.RGB(0xffffff), core.RGB(0xb40000), p.Reading} {
			bg := surface.Over(under)
			highlight := p.Range.Over(bg)
			sample("backed-message", p.Text, bg, 4.5)
			sample("timestamp", p.Secondary, bg, 4.5)
			sample("range", p.Range, bg, 1.2)
			sample("range-text", p.Text, highlight, 4.5)
			sample("range-link", p.Link, highlight, 4.5)
		}
	}
}
