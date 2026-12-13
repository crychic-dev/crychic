// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
)

// Zero selects the desktop seed. Manual black has an opaque alpha.
type Source struct{ Seed core.Color }

func Active(p config.Preferences) Source {
	if p.ManualColor {
		return Source{Seed: core.RGB(p.Seed)}
	}
	return Source{}
}

type tones struct {
	window, reading, container, list, card, popup, field, text core.Color
	action, link, unread, danger                               core.Color
}

func (s Source) Resolve(f SystemFacts) Pair {
	seed := s.Seed
	if seed == 0 {
		seed = f.Accent
	}
	if byte(seed) != 255 {
		seed = core.RGB(config.DefaultSeed)
	}
	h := hue(seed)
	return Pair{Light: resolveSide(neutralTones(h, false), f, false), Dark: resolveSide(neutralTones(h, true), f, true)}
}

// BackdropTint is the shared glass overlay, before the sampled image is
// composited. Use this exact alpha when resolving foreground contrast.
func BackdropTint(surface core.Color) core.Color {
	return surface&0xffffff00 | 226
}

func resolveSide(a tones, f SystemFacts, dark bool) Surfaces {
	ink, paper := core.RGB(0), core.RGB(0xffffff)
	if dark {
		ink, paper = paper, ink
	}
	p := Surfaces{Window: a.window, Reading: a.reading, Container: a.container, Sidebar: a.list, Card: a.card, Popup: a.popup, Entry: a.field,
		Text: a.text, Accent: a.action, Unread: a.unread,
		HighContrast: f.HighContrast, ReduceTransparency: f.ReduceTransparency}
	if f.HighContrast {
		p.Text = ink
		p.Window = paper
	}
	p.Hover = mix(p.Card, p.Text, 18)
	p.Active = mix(p.Card, p.Text, 34)
	p.Portrait = mix(p.Sidebar, p.Text, 32)
	p.Secondary = mix(p.Text, p.Window, 50)
	if f.HighContrast {
		p.Secondary = ink
	}
	surfaces := []core.Color{p.Window, p.Container, p.Sidebar, p.Card, p.Popup, p.Entry, p.Reading, p.Hover, p.Active}
	// The worst backdrop is white in dark mode and black in light mode.
	// Include it along with the opaque colors so toggling blur needs no new palette.
	messages := []core.Color{p.Reading, p.Card, p.Hover}
	if !f.HighContrast && !f.ReduceTransparency {
		for _, bg := range messages {
			messages = append(messages, BackdropTint(bg).Over(ink))
		}
		surfaces = append(surfaces, messages[3:]...)
		surfaces = append(surfaces, BackdropTint(p.Popup).Over(ink))
	}
	p.Focus = legible(a.action, ink, 3, surfaces...)
	p.OnAccent = onFill(p.Accent)
	p.UnreadText = onFill(p.Unread)
	p.Secondary = legible(p.Secondary, ink, 4.5, surfaces...)
	p.Selection = selected(a.action, ink, p.Entry)
	p.Range = selected(a.action, ink, messages...)
	p.Text = legible(p.Text, ink, 4.5, append(surfaces, p.Selection, p.Range)...)
	p.Caret = legible(p.Focus.Over(p.Entry), ink, 3, p.Entry, p.Selection)
	p.Feedback, p.FeedbackText = p.Text, p.Window
	p.PortraitText = legible(p.Text, ink, 4.5, p.Portrait)
	p.Link = legible(a.link, ink, 4.5, append(messages, p.Range)...)
	p.Danger = legible(a.danger, ink, 4.5, surfaces...)
	return p
}

// A single opaque range has to remain distinct on every surface it spans.
// Limit it to backgrounds where the unchanged endpoint ink remains readable.
func selected(action, ink core.Color, surfaces ...core.Color) core.Color {
	base := surfaces[0]
	sample := mix(base, action, 72)
	if Contrast(sample, ink) < 4.5 {
		sample = legible(sample, base, 4.5, ink)
	}
	return legible(sample, ink, 1.2, surfaces...)
}
