// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package avatar

import (
	"context"
	"image"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type Request struct {
	URI    id.ContentURIString
	Pixels int
}

// Picture borrows immutable cache data. It never carries an external URL.
type Picture struct {
	Pixels        *image.RGBA
	Still, Vector []byte
}

type Cache interface {
	Peek(Request) *Picture
	Fetch(context.Context, Request) *Picture
}

type Portrait struct {
	Cache   Cache
	Cell    *Cell
	Edge    core.Points
	Initial func() string
	// URI must return empty when permission or the presentation is lost.
	URI func() id.ContentURIString
}

func (p Portrait) Render(cx *core.Scope) core.Node {
	picture := p.observe(cx)
	size := core.Pt(p.Edge)
	return core.View{AccessibilityElementsHidden: func() bool { return true }, PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
		return core.Style{Width: size, Height: size, CornerRadius: p.Edge / 2, Overflow: core.Hidden, Background: gtk.Colors(cx).Portrait,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		pic := picture()
		if pic == nil {
			return core.Text{TestID: "portrait-initial", ContentFunc: p.Initial, MaxLines: 1, StyleFunc: func() core.Style {
				return core.Style{FontSize: typography.Body.Size(), Color: gtk.Colors(cx).PortraitText}
			}}
		}
		return core.Image{TestID: "portrait-image", ElementsHidden: true, Still: true, ResizeMode: core.Cover, Style: core.Style{Width: size, Height: size},
			Source: core.ImageSource{Pixels: pic.Pixels, Frozen: true, Data: pic.Still}}
	})}}
}

func (p Portrait) observe(cx *core.Scope) func() *Picture {
	result := core.NewSignal[*Picture](cx, nil)
	cell := p.Cell
	request := core.NewMemo(cx, func() Request {
		if !cell.candidate() {
			return Request{}
		}
		return p.request(cx)
	})
	cx.Effect(func() {
		req := request.Get()
		result.Set(nil)
		if req.URI == "" || req.Pixels <= 0 {
			return
		}
		// The effect's context ends on reuse, revocation or disposal. Measure
		// after commit, including when the visible index range didn't change.
		ctx := cx.Context()
		current := func() bool { return ctx.Err() == nil && cell.visible() && p.request(cx) == req }
		cell.Ref.Measure(func(_, _ core.Bounds, ok bool) {
			if !ok || !current() {
				return
			}
			hit := p.Cache.Peek(req)
			if hit != nil && len(hit.Vector) == 0 {
				result.Set(hit)
				return
			}
			go func() {
				pic := hit
				if pic == nil && ctx.Err() == nil {
					pic = p.Cache.Fetch(ctx, req)
				}
				if pic == nil || ctx.Err() != nil {
					return
				}
				if len(pic.Vector) > 0 {
					svg, err := core.ParseSVG(pic.Vector)
					if err != nil {
						return
					}
					pixels, err := core.RasterizeSVG(svg, req.Pixels, req.Pixels, 0)
					if err != nil {
						return
					}
					pic = &Picture{Pixels: pixels}
				}
				cx.Post(func() {
					if current() {
						result.Set(pic)
					}
				})
			}()
		})
	})
	return result.Get
}

func (p Portrait) request(cx *core.Scope) Request {
	uri := p.URI()
	if uri == "" {
		return Request{}
	}
	return Request{URI: uri, Pixels: int(math.Ceil(float64(p.Edge * core.Points(cx.Env().PixelRatio()))))}
}
