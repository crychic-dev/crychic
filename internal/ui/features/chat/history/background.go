// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
	"pingwink/internal/ui/design/gtk"
)

// Background contains only immutable local pixels, never the original path.
type Background struct {
	Pattern config.ChatPattern
	Options config.ChatImageOptions
	Pixels  *image.RGBA
}

func (b Background) visible() bool {
	switch b.Pattern {
	case config.ChatPatternGarden, config.ChatPatternNight:
		return true
	case config.ChatPatternImage:
		return b.Pixels != nil && b.Options.Opacity > 0
	}
	return false
}

func decoration(cx *core.Scope, current func() Background) core.Node {
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	// Only the decoration can remount: resize mode and blur are static image
	// properties. Keep opacity changes on the same image.
	type source struct {
		pattern config.ChatPattern
		pixels  *image.RGBA
		blur    int
		contain bool
	}
	src := core.NewMemo(cx, func() source { b := current(); return source{b.Pattern, b.Pixels, b.Options.Blur, b.Options.Contain} })
	return core.View{PointerEvents: core.PointerEventsNone, AccessibilityElementsHidden: func() bool { return true }, Style: fill, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			s := src.Get()
			if s.pattern == config.ChatPatternImage {
				mode := core.ResizeMode(core.Cover)
				if s.contain {
					mode = core.Contain
				}
				return core.Image{TestID: "chat-image-backdrop", ElementsHidden: true, Source: core.ImageSource{Pixels: s.pixels, Frozen: true}, Still: true, ResizeMode: mode, BlurRadius: core.Points(s.blur), StyleFunc: func() core.Style {
					style := fill
					style.Opacity = core.Alpha(float32(current().Options.Opacity) / 100)
					return style
				}}
			}
			night := s.pattern == config.ChatPatternNight
			id := "chat-garden-backdrop"
			if night {
				id = "chat-night-backdrop"
			}
			return core.Canvas{TestID: id, Style: fill, Draw: func(d *core.Drawing, size core.Size) {
				p := gtk.Colors(cx)
				ink := p.Secondary&0xffffff00 | 0x32
				d.SetStrokeColor(ink).SetFillColor(ink).SetLineWidth(1.6)
				// Stagger each row. Paths are recorded only on resize or ink changes.
				for y, row := float32(26), 0; y < float32(size.Height)+12; y, row = y+72, row+1 {
					for x := float32(24 + row%2*48); x < float32(size.Width)+12; x += 96 {
						if night {
							d.BeginPath().MoveTo(x, y-10).LineTo(x+2, y-2).LineTo(x+9, y).LineTo(x+2, y+2).LineTo(x, y+10).LineTo(x-2, y+2).LineTo(x-9, y).LineTo(x-2, y-2).Fill()
							d.BeginPath().Arc(x+30, y+19, 2, 0, 2*math.Pi, false).Fill()
							d.BeginPath().Arc(x+52, y-8, 1.5, 0, 2*math.Pi, false).Fill()
						} else {
							d.BeginPath().MoveTo(x, y+12).LineTo(x, y+2).Stroke()
							d.BeginPath().Arc(x-5, y+4, 5, math.Pi, 2*math.Pi, false).Arc(x-5, y+4, 5, 0, math.Pi, false).Stroke()
							d.BeginPath().Arc(x+6, y-3, 6, 0, 2*math.Pi, false).Stroke()
						}
					}
				}
			}}
		}),
	}}
}
