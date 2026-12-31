// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/matrix/media"
)

// lightboxPreviewCache remembers the picture a neighboring page decoded so
// the current page can show it while its own copy loads, without flashing
// between the thumbnail and the original.
type lightboxPreviewCache struct {
	images map[*lightboxTarget]*media.Image
}

func newLightboxPreviewCache() *lightboxPreviewCache {
	return &lightboxPreviewCache{images: map[*lightboxTarget]*media.Image{}}
}

func (c *lightboxPreviewCache) set(target *lightboxTarget, mi *media.Image) {
	if c == nil || target == nil || mi == nil {
		return
	}
	c.images[target] = mi
}

func (c *lightboxPreviewCache) get(target *lightboxTarget) *media.Image {
	if c == nil || target == nil {
		return nil
	}
	return c.images[target]
}

func (c *lightboxPreviewCache) clear() {
	if c != nil {
		clear(c.images)
	}
}

type lightboxNeighborPixels struct {
	target *lightboxTarget
	media  *media.Image
}

// lightboxNeighborPage draws one neighbor page's thumbnail, or its poster
// frame for a video. No original is fetched and no video player is made.
func (a *App) lightboxNeighborPage(
	cx *core.Scope,
	target func() *lightboxTarget,
	pad func() core.Points,
	previews *lightboxPreviewCache,
) core.Node {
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
	picture := a.trackMedia(cx, neighborRef, nil)
	cx.Effect(func() {
		t := target()
		if t == nil {
			return
		}
		if mi := picture.Current(); mi != nil {
			previews.set(t, mi)
		}
	})
	dataRes := core.NewResource(cx, func() (*lightboxTarget, bool) {
		t := target()
		if t == nil || len(t.Data) == 0 || t.MXC != "" {
			return nil, false
		}
		return t, true
	}, func(_ context.Context, t *lightboxTarget, _ core.ResourceInfo) (lightboxNeighborPixels, error) {
		mi, err := media.DecodeMediaBytes(t.Data, 0)
		if err != nil || mi == nil {
			return lightboxNeighborPixels{}, err
		}
		if mi.SVG != nil {
			a.vectors.parse(mi)
		}
		return lightboxNeighborPixels{target: t, media: mi}, nil
	})
	cx.Effect(func() {
		got, ok := dataRes.Get()
		if ok && got.target != nil {
			previews.set(got.target, got.media)
		}
	})
	dataMedia := func() *media.Image {
		t := target()
		if t == nil || len(t.Data) == 0 || t.MXC != "" {
			return nil
		}
		got, ok := dataRes.Get()
		if !ok || got.target != t {
			return nil
		}
		return got.media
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
			a.pictureView(dataMedia, mediaViewSpec{Fit: core.Contain, Style: fillBox}, nil),
		},
	}
}
