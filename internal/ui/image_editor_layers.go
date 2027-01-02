// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/image/math/f64"

	"crychic/internal/mediacodec/pixel"
	"crychic/internal/ui/kit"
)

// The bitmap is immutable. Only its pose in full-resolution image coordinates
// changes during a gesture, so history and preview can share the same ink.
type editorLayer struct {
	pixels             *image.RGBA
	text               string
	color              int
	x, y, scale, angle float64
}

type editorLayerDrag struct {
	handle         transformHandle
	startX, startY float64
	x, y           float64
	scale, angle   float64
	startDist      float64
	startAngle     float64
	moved          bool
}

func (l editorLayer) matrix() f64.Aff3 {
	s, c := math.Sincos(l.angle)
	s, c = s*l.scale, c*l.scale
	w, h := float64(l.pixels.Rect.Dx())/2, float64(l.pixels.Rect.Dy())/2
	return f64.Aff3{c, -s, l.x - c*w + s*h, s, c, l.y - s*w - c*h}
}

func (e imageEditor) layerAt(x, y float64) int {
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		s, c := math.Sincos(l.angle)
		dx, dy := x-l.x, y-l.y
		if math.Abs(c*dx+s*dy)*2 <= float64(l.pixels.Rect.Dx())*l.scale && math.Abs(c*dy-s*dx)*2 <= float64(l.pixels.Rect.Dy())*l.scale {
			return i
		}
	}
	return -1
}

func (e *imageEditor) putLayer(index int, l editorLayer) {
	e.beginChange(editorUndo{})
	if index < 0 {
		size := e.pixels.Rect.Size()
		l.x, l.y = float64(size.X)/2, float64(size.Y)/2
		index = len(e.layers)
		e.layers = append(e.layers, l)
	} else {
		e.retainBitmap(e.layers[index].pixels)
		e.layers[index] = l
	}
	e.selectTool(editorToolLayer)
	e.selected = index
}

func (e *imageEditor) removeLayer() {
	e.beginChange(editorUndo{})
	e.retainBitmap(e.layers[e.selected].pixels)
	e.layers = slices.Delete(e.layers, e.selected, e.selected+1)
	e.selected = -1
}

// Charge the step that removes the last live reference. Once it leaves the
// history, all older snapshots that shared this bitmap have also left.
func (e *imageEditor) retainBitmap(img *image.RGBA) {
	if len(e.history) == 0 {
		return
	}
	e.history[len(e.history)-1].bytes += len(img.Pix)
	e.undoBytes += len(img.Pix)
	for e.undoBytes > e.undoBudget {
		e.dropOldest()
	}
}

func (e imageEditor) clampLayerScale(l editorLayer, scale float64) float64 {
	size := e.pixels.Rect.Size()
	extent := float64(max(l.pixels.Rect.Dx(), l.pixels.Rect.Dy()))
	if extent <= 0 {
		return scale
	}
	minExtent := min(24.0, float64(min(size.X, size.Y))*0.08)
	minScale := max(1/extent, minExtent/extent)
	if minScale > 1 {
		minScale = 1 / extent
	}
	maxFactor := 2.0
	if l.text == "" {
		// Keep stickers within a reasonable bound relative to the canvas.
		maxFactor = 1.5
	}
	maxScale := max(minScale, maxFactor*float64(max(size.X, size.Y))/extent)
	return min(max(scale, minScale), maxScale)
}

func (e *imageEditor) transformLayer(factor, radians float64) {
	l := e.layers[e.selected]
	l.scale = e.clampLayerScale(l, l.scale*factor)
	l.angle += radians
	if l != e.layers[e.selected] {
		e.beginChange(editorUndo{})
		e.layers[e.selected] = l
	}
}

func (e *imageEditor) cropLayers(crop image.Rectangle) {
	e.selected = -1
	e.layers = slices.DeleteFunc(e.layers, func(l editorLayer) bool {
		s, c := math.Sincos(l.angle)
		w, h := float64(l.pixels.Rect.Dx())*l.scale/2, float64(l.pixels.Rect.Dy())*l.scale/2
		dx, dy := math.Abs(c)*w+math.Abs(s)*h, math.Abs(s)*w+math.Abs(c)*h
		if l.x+dx <= float64(crop.Min.X) || l.x-dx >= float64(crop.Max.X) || l.y+dy <= float64(crop.Min.Y) || l.y-dy >= float64(crop.Max.Y) {
			e.retainBitmap(l.pixels)
			return true
		}
		return false
	})
	for i := range e.layers {
		e.layers[i].x -= float64(crop.Min.X)
		e.layers[i].y -= float64(crop.Min.Y)
	}
}

func (e *imageEditor) panLayer(phase core.GesturePhase, at image.Point) {
	e.panLayerAt(phase, handleNone, float64(at.X), float64(at.Y))
}

func (e *imageEditor) panLayerTransform(phase core.GesturePhase, point core.Point, display imageDisplay, handleScale float32, touch bool) {
	imgX, imgY := display.stageToImage(point)
	handle := handleNone
	if phase == core.GestureBegan && e.selected >= 0 {
		if box, ok := e.activeTransformBox(display); ok {
			handle = box.hitTest(point, handleScale, touch)
		}
	}
	e.panLayerAt(phase, handle, imgX, imgY)
}

func (e *imageEditor) panLayerAt(phase core.GesturePhase, hitHandle transformHandle, imgX, imgY float64) {
	switch phase {
	case core.GestureBegan:
		e.drag = nil
		if e.selected >= 0 && (hitHandle == handleRotate || hitHandle.isCorner()) {
			l := e.layers[e.selected]
			e.drag = &editorLayerDrag{
				handle:     hitHandle,
				startX:     imgX,
				startY:     imgY,
				x:          l.x,
				y:          l.y,
				scale:      l.scale,
				angle:      l.angle,
				startDist:  math.Hypot(imgX-l.x, imgY-l.y),
				startAngle: math.Atan2(imgY-l.y, imgX-l.x),
			}
			return
		}
		e.selected = e.layerAt(imgX, imgY)
		if e.selected >= 0 {
			l := e.layers[e.selected]
			e.drag = &editorLayerDrag{
				handle: handleMove,
				startX: imgX,
				startY: imgY,
				x:      l.x,
				y:      l.y,
				scale:  l.scale,
				angle:  l.angle,
			}
		}
	case core.GestureChanged, core.GestureEnded:
		if e.drag == nil || e.selected < 0 || e.selected >= len(e.layers) {
			return
		}
		l := e.layers[e.selected]
		switch e.drag.handle {
		case handleMove:
			l.x = e.drag.x + (imgX - e.drag.startX)
			l.y = e.drag.y + (imgY - e.drag.startY)
		case handleRotate:
			cur := math.Atan2(imgY-e.drag.y, imgX-e.drag.x)
			l.angle = snapCardinalAngle(e.drag.angle + (cur - e.drag.startAngle))
		default:
			if e.drag.handle.isCorner() {
				curDist := math.Hypot(imgX-e.drag.x, imgY-e.drag.y)
				factor := curDist / max(e.drag.startDist, 1e-3)
				l.scale = e.clampLayerScale(l, e.drag.scale*factor)
			}
		}
		if l != e.layers[e.selected] {
			if !e.drag.moved {
				e.beginChange(editorUndo{})
				e.drag.moved = true
			}
			e.layers[e.selected] = l
		}
		if phase == core.GestureEnded {
			e.drag = nil
		}
	case core.GestureCancelled:
		if e.drag != nil && e.drag.moved {
			e.undo()
		}
		e.drag = nil
	}
}

func (e imageEditor) flatten() *image.RGBA {
	if len(e.layers) == 0 {
		return e.pixels
	}
	out := cloneRGBA(e.pixels)
	for _, l := range e.layers {
		pixel.DrawOver(out, l.pixels, l.matrix())
	}
	return out
}

func (v *lightboxViewport) layerOverlay(display *core.Memo[imageDisplay]) core.Node {
	return core.Show{
		When: func() bool { return len(v.editor.Get().layers) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					style := display.Get().pictureStyle()
					style.Overflow = core.Hidden
					return style
				},
				Children: []core.Node{core.Canvas{
					TestID: "image-editor-layers", ElementsHidden: true, Style: kit.FillBox,
					Draw: func(d *core.Drawing, size core.Size) {
						e := v.editor.Get()
						if len(e.layers) == 0 || size.Width <= 0 {
							return
						}
						fit := float32(size.Width) / float32(e.pixels.Rect.Dx())
						d.Scale(fit, fit)
						for _, l := range e.layers {
							m := l.matrix()
							w, h := float32(l.pixels.Rect.Dx()), float32(l.pixels.Rect.Dy())
							d.Save().Transform(float32(m[0]), float32(m[3]), float32(m[1]), float32(m[4]), float32(m[2]), float32(m[5]))
							d.DrawImageIn(core.ImageSource{Pixels: l.pixels, Version: 1, Frozen: true}, 0, 0, w, h)
							d.Restore()
						}
					},
				}},
			}
		},
	}
}
