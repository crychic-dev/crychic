// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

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
type Layer struct {
	Pixels             *image.RGBA
	text               string
	color              int
	x, y, Scale, angle float64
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

func (l Layer) matrix() f64.Aff3 {
	s, c := math.Sincos(l.angle)
	s, c = s*l.Scale, c*l.Scale
	w, h := float64(l.Pixels.Rect.Dx())/2, float64(l.Pixels.Rect.Dy())/2
	return f64.Aff3{c, -s, l.x - c*w + s*h, s, c, l.y - s*w - c*h}
}

func (e Editor) layerAt(x, y float64) int {
	for i := len(e.Layers) - 1; i >= 0; i-- {
		l := e.Layers[i]
		s, c := math.Sincos(l.angle)
		dx, dy := x-l.x, y-l.y
		if math.Abs(c*dx+s*dy)*2 <= float64(l.Pixels.Rect.Dx())*l.Scale && math.Abs(c*dy-s*dx)*2 <= float64(l.Pixels.Rect.Dy())*l.Scale {
			return i
		}
	}
	return -1
}

func (e *Editor) PutLayer(index int, l Layer) {
	e.beginChange(editorUndo{})
	if index < 0 {
		size := e.Pixels.Rect.Size()
		l.x, l.y = float64(size.X)/2, float64(size.Y)/2
		index = len(e.Layers)
		e.Layers = append(e.Layers, l)
	} else {
		e.retainBitmap(e.Layers[index].Pixels)
		e.Layers[index] = l
	}
	e.selectTool(editorToolLayer)
	e.selected = index
}

func (e *Editor) removeLayer() {
	e.beginChange(editorUndo{})
	e.retainBitmap(e.Layers[e.selected].Pixels)
	e.Layers = slices.Delete(e.Layers, e.selected, e.selected+1)
	e.selected = -1
}

// Charge the step that removes the last live reference. Once it leaves the
// history, all older snapshots that shared this bitmap have also left.
func (e *Editor) retainBitmap(img *image.RGBA) {
	if len(e.history) == 0 {
		return
	}
	e.history[len(e.history)-1].bytes += len(img.Pix)
	e.undoBytes += len(img.Pix)
	for e.undoBytes > e.undoBudget {
		e.dropOldest()
	}
}

func (e Editor) clampLayerScale(l Layer, scale float64) float64 {
	size := e.Pixels.Rect.Size()
	extent := float64(max(l.Pixels.Rect.Dx(), l.Pixels.Rect.Dy()))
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

func (e *Editor) transformLayer(factor, radians float64) {
	l := e.Layers[e.selected]
	l.Scale = e.clampLayerScale(l, l.Scale*factor)
	l.angle += radians
	if l != e.Layers[e.selected] {
		e.beginChange(editorUndo{})
		e.Layers[e.selected] = l
	}
}

func (e *Editor) cropLayers(crop image.Rectangle) {
	e.selected = -1
	e.Layers = slices.DeleteFunc(e.Layers, func(l Layer) bool {
		s, c := math.Sincos(l.angle)
		w, h := float64(l.Pixels.Rect.Dx())*l.Scale/2, float64(l.Pixels.Rect.Dy())*l.Scale/2
		dx, dy := math.Abs(c)*w+math.Abs(s)*h, math.Abs(s)*w+math.Abs(c)*h
		if l.x+dx <= float64(crop.Min.X) || l.x-dx >= float64(crop.Max.X) || l.y+dy <= float64(crop.Min.Y) || l.y-dy >= float64(crop.Max.Y) {
			e.retainBitmap(l.Pixels)
			return true
		}
		return false
	})
	for i := range e.Layers {
		e.Layers[i].x -= float64(crop.Min.X)
		e.Layers[i].y -= float64(crop.Min.Y)
	}
}

func (e *Editor) panLayer(phase core.GesturePhase, at image.Point) {
	e.panLayerAt(phase, handleNone, float64(at.X), float64(at.Y))
}

func (e *Editor) panLayerTransform(phase core.GesturePhase, point core.Point, display imageDisplay, handleScale float32, touch bool) {
	imgX, imgY := display.stageToImage(point)
	handle := handleNone
	if phase == core.GestureBegan && e.selected >= 0 {
		if box, ok := e.activeTransformBox(display); ok {
			handle = box.hitTest(point, handleScale, touch)
		}
	}
	e.panLayerAt(phase, handle, imgX, imgY)
}

func (e *Editor) panLayerAt(phase core.GesturePhase, hitHandle transformHandle, imgX, imgY float64) {
	switch phase {
	case core.GestureBegan:
		e.drag = nil
		if e.selected >= 0 && (hitHandle == handleRotate || hitHandle.isCorner()) {
			l := e.Layers[e.selected]
			e.drag = &editorLayerDrag{
				handle:     hitHandle,
				startX:     imgX,
				startY:     imgY,
				x:          l.x,
				y:          l.y,
				scale:      l.Scale,
				angle:      l.angle,
				startDist:  math.Hypot(imgX-l.x, imgY-l.y),
				startAngle: math.Atan2(imgY-l.y, imgX-l.x),
			}
			return
		}
		e.selected = e.layerAt(imgX, imgY)
		if e.selected >= 0 {
			l := e.Layers[e.selected]
			e.drag = &editorLayerDrag{
				handle: handleMove,
				startX: imgX,
				startY: imgY,
				x:      l.x,
				y:      l.y,
				scale:  l.Scale,
				angle:  l.angle,
			}
		}
	case core.GestureChanged, core.GestureEnded:
		if e.drag == nil || e.selected < 0 || e.selected >= len(e.Layers) {
			return
		}
		l := e.Layers[e.selected]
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
				l.Scale = e.clampLayerScale(l, e.drag.scale*factor)
			}
		}
		if l != e.Layers[e.selected] {
			if !e.drag.moved {
				e.beginChange(editorUndo{})
				e.drag.moved = true
			}
			e.Layers[e.selected] = l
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

func (e Editor) Flatten() *image.RGBA {
	if len(e.Layers) == 0 {
		return e.Pixels
	}
	out := CloneRGBA(e.Pixels)
	for _, l := range e.Layers {
		pixel.DrawOver(out, l.Pixels, l.matrix())
	}
	return out
}

func (v *Viewport) layerOverlay(display *core.Memo[imageDisplay]) core.Node {
	return core.Show{
		When: func() bool { return len(v.Editor.Get().Layers) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					style := display.Get().PictureStyle()
					style.Overflow = core.Hidden
					return style
				},
				Children: []core.Node{core.Canvas{
					TestID: "image-editor-layers", ElementsHidden: true, Style: kit.FillBox,
					Draw: func(d *core.Drawing, size core.Size) {
						e := v.Editor.Get()
						if len(e.Layers) == 0 || size.Width <= 0 {
							return
						}
						fit := float32(size.Width) / float32(e.Pixels.Rect.Dx())
						d.Scale(fit, fit)
						for _, l := range e.Layers {
							m := l.matrix()
							w, h := float32(l.Pixels.Rect.Dx()), float32(l.Pixels.Rect.Dy())
							d.Save().Transform(float32(m[0]), float32(m[3]), float32(m[1]), float32(m[4]), float32(m[2]), float32(m[5]))
							d.DrawImageIn(core.ImageSource{Pixels: l.Pixels, Version: 1, Frozen: true}, 0, 0, w, h)
							d.Restore()
						}
					},
				}},
			}
		},
	}
}
