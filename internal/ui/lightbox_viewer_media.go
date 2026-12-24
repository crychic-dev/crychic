// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"crychic/internal/matrix/media"

	"github.com/nsgo-dev/nsgo/core"
)

type lightboxNeighborPixels struct {
	target *lightboxTarget
	pixels lightboxPixels
}

// decodedPixels returns a Data item's decoded pixels while the current page
// loads its own copy, so the image does not flash on a target swap.
func (p *lightboxViewer) decodedPixels(target *lightboxTarget) lightboxPixels {
	if p == nil || target == nil {
		return lightboxPixels{}
	}
	return p.decoded[target]
}

func (p *lightboxViewer) clearDecodedPixels() {
	clear(p.decoded)
}

// neighborPage draws one neighbor page's thumbnail, or its poster frame for a
// video. No original is fetched and no video player is made.
func (p *lightboxViewer) neighborPage(cx *core.Scope, target func() *lightboxTarget, pad func() core.Points) core.Node {
	neighborRef := func() media.Ref {
		t := target()
		if t == nil {
			return media.Ref{}
		}
		if t.Thumb.MXC != "" {
			return t.Thumb
		}
		if t.MXC != "" && !t.IsVideo {
			return media.Ref{
				MXC:  t.MXC,
				File: t.EncFile,
				MIME: t.MIME,
				Use:  media.Inline,
				Size: inlineImageMaxEdge,
			}
		}
		return media.Ref{}
	}
	picture := p.a.trackMedia(cx, neighborRef, nil)
	dataRes := core.NewResource(cx, func() (*lightboxTarget, bool) {
		t := target()
		if t == nil || len(t.Data) == 0 || t.MXC != "" {
			return nil, false
		}
		return t, true
	}, func(_ context.Context, t *lightboxTarget, _ core.ResourceInfo) (lightboxNeighborPixels, error) {
		mi, err := media.DecodeMediaBytes(t.Data, 0)
		if err != nil {
			return lightboxNeighborPixels{}, err
		}
		return lightboxNeighborPixels{target: t, pixels: p.a.lightboxPicture(t.DataKey, mi)}, nil
	})
	cx.Effect(func() {
		got, ok := dataRes.Get()
		if ok && got.target != nil {
			p.decoded[got.target] = got.pixels
		}
	})
	dataPixels := func() lightboxPixels {
		t := target()
		if t == nil || len(t.Data) == 0 || t.MXC != "" {
			return lightboxPixels{}
		}
		got, ok := dataRes.Get()
		if !ok || got.target != t {
			return lightboxPixels{}
		}
		return got.pixels
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:          core.Pct(100),
				Height:         core.Pct(100),
				Padding:        core.All(pad()),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Overflow:       core.Hidden,
			}
		},
		Children: []core.Node{
			picture.View(mediaViewSpec{Fit: core.Contain, Style: fillBox}),
			core.Show{
				When: func() bool { return dataPixels().img != nil },
				Then: func(*core.Scope) core.Node {
					return core.Image{
						SourceFunc: func() core.ImageSource {
							px := dataPixels()
							if px.img == nil {
								return core.ImageSource{}
							}
							return core.ImageSource{Pixels: px.img, Version: 4}
						},
						ResizeMode:   core.Contain,
						FadeDuration: imageFadeDuration(),
						Style:        fillBox,
					}
				},
			},
			core.Show{
				When: func() bool { return dataPixels().vector != nil },
				Then: func(*core.Scope) core.Node {
					return p.a.vectorView(func() *core.SVG { return dataPixels().vector }, mediaViewSpec{
						Fit:   core.Contain,
						Style: fillBox,
					})
				},
			},
		},
	}
}
