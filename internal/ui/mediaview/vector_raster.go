// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mediaview

import (
	"container/list"
	"context"
	"image"
	"math"
	"sync"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/ui/kit"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// vectorRasterStep rounds raster sizes up so nearby box sizes, and
	// every view of a picture at one size, share one bitmap.
	vectorRasterStep = 64
	// VectorRasterMaxSide bounds a raster's longest side in pixels.
	VectorRasterMaxSide = 2048
	// maxVectorRasterPixels bounds the pixels the raster cache keeps.
	maxVectorRasterPixels = 32 << 20
)

// VectorRasterKey names one bitmap of an SVG picture: the picture, the
// target size in pixels (the box's longest side, rounded up), how it fits
// the box, and the color currentColor paints.
type VectorRasterKey struct {
	Media  *mxmedia.Image
	Target int
	Cover  bool
	ink    core.Color
}

// VectorRasters keeps SVG pictures drawn to pixels, so the timeline shows
// them as plain images: drawn once off the UI thread per picture and size,
// then shared by every view and remount, instead of replaying the
// document's paths on every draw.
type VectorRasters struct {
	mu      sync.Mutex
	order   list.List
	entries map[VectorRasterKey]*list.Element
	pixels  int
}

type vectorRasterEntry struct {
	key VectorRasterKey
	img *image.RGBA
}

func (v *VectorRasters) clear() {
	v.mu.Lock()
	v.order.Init()
	clear(v.entries)
	v.pixels = 0
	v.mu.Unlock()
}

func (v *VectorRasters) peek(k VectorRasterKey) *image.RGBA {
	v.mu.Lock()
	defer v.mu.Unlock()
	el, ok := v.entries[k]
	if !ok {
		return nil
	}
	v.order.MoveToFront(el)
	e, ok := el.Value.(*vectorRasterEntry)
	if !ok {
		return nil
	}
	return e.img
}

func (v *VectorRasters) put(k VectorRasterKey, img *image.RGBA) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.entries == nil {
		v.entries = make(map[VectorRasterKey]*list.Element)
	}
	if _, ok := v.entries[k]; ok {
		return
	}
	v.entries[k] = v.order.PushFront(&vectorRasterEntry{key: k, img: img})
	v.pixels += img.Rect.Dx() * img.Rect.Dy()
	for v.pixels > maxVectorRasterPixels && v.order.Len() > 1 {
		old, ok := v.order.Remove(v.order.Back()).(*vectorRasterEntry)
		if !ok {
			break
		}
		delete(v.entries, old.key)
		v.pixels -= old.img.Rect.Dx() * old.img.Rect.Dy()
	}
}

// VectorRasterTarget is the pixel size a box of w × h points asks for at
// ratio pixels a point, rounded up to vectorRasterStep.
func VectorRasterTarget(w, h core.Points, ratio float32) int {
	px := math.Ceil(float64(max(w, h)) * float64(max(ratio, 1)))
	if !(px > 0) {
		return 0
	}
	step := float64(vectorRasterStep)
	return int(min(math.Ceil(px/step)*step, VectorRasterMaxSide))
}

// VectorRasterSize is the bitmap size of doc for k: its aspect ratio kept,
// with its shorter side the target when it covers the box and its longer
// side the target when it fits inside it.
func VectorRasterSize(doc *core.SVG, k VectorRasterKey) (int, int) {
	sw, sh := doc.Size()
	if sw <= 0 || sh <= 0 {
		return k.Target, k.Target
	}
	w, h := float64(sw), float64(sh)
	scale := float64(k.Target) / max(w, h)
	if k.Cover {
		scale = float64(k.Target) / min(w, h)
	}
	scale = min(scale, VectorRasterMaxSide/max(w, h))
	return max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
}

// rasterize draws doc for k, or returns the bitmap drawn before.
func (v *VectorRasters) Rasterize(doc *core.SVG, k VectorRasterKey) (*image.RGBA, error) {
	if img := v.peek(k); img != nil {
		return img, nil
	}
	w, h := VectorRasterSize(doc, k)
	img, err := core.RasterizeSVG(doc, w, h, k.ink)
	if err != nil {
		return nil, err
	}
	v.put(k, img)
	return img, nil
}

// vectorPixelsView shows an SVG picture as pixels drawn for its box: the
// box measures itself, the bitmap is drawn off the UI thread at that size,
// and an image shows it as spec.Fit says. Until the first bitmap is ready
// the box shows empty; when the box grows the last bitmap stays until the
// sharper one replaces it, so nothing flickers or moves.
func (src Source) vectorPixelsView(_ *core.Scope, current func() *mxmedia.Image, doc func() *core.SVG, spec Spec) core.Node {
	backdrop := func() bool { return spec.Backdrop != nil && spec.Backdrop() }
	return core.LayoutBuilder{
		StyleFunc: func() core.Style {
			st := spec.Style
			if backdrop() {
				st.Background = VectorBoard
			}
			return st
		},
		Build: func(cx *core.Scope, box core.LayoutBox) core.Node {
			key := func() (VectorRasterKey, bool) {
				mi := current()
				if mi == nil || doc() == nil {
					return VectorRasterKey{}, false
				}
				target := VectorRasterTarget(box.Width(), box.Height(), cx.Env().PixelRatio())
				if target <= 0 {
					return VectorRasterKey{}, false
				}
				ink := kit.Roles(cx).Text
				if backdrop() {
					ink = VectorInk
				}
				return VectorRasterKey{Media: mi, Target: target, Cover: spec.Fit == core.Cover, ink: ink}, true
			}
			pixels := core.NewResource(cx, key, func(_ context.Context, k VectorRasterKey, _ core.ResourceInfo) (*image.RGBA, error) {
				d, _ := src.State.Vectors.Peek(k.Media)
				if d == nil {
					return nil, nil
				}
				return src.State.rasters.Rasterize(d, k)
			})
			source := func() core.ImageSource {
				// A bitmap drawn before shows at once, with no frame of empty box.
				if k, ok := key(); ok {
					if img := src.State.rasters.peek(k); img != nil {
						return core.ImageSource{Pixels: img, Version: 1, Frozen: true}
					}
				}
				if img, ok := pixels.Get(); ok && img != nil {
					return core.ImageSource{Pixels: img, Version: 1, Frozen: true}
				}
				return core.ImageSource{}
			}
			return core.Image{
				SourceFunc: source,
				ResizeMode: spec.Fit,
				Style:      kit.FillBox,
			}
		},
	}
}
