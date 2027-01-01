// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

type transformHandle uint8

const (
	handleNone transformHandle = iota
	handleMove
	handleNW
	handleN
	handleNE
	handleE
	handleSE
	handleS
	handleSW
	handleW
	handleRotate
)

type transformCaps struct {
	resizeCorners bool
	resizeEdges   bool
	rotate        bool
	dimOutside    bool
}

// transformBox describes the interactive bounding box shared by crop, text,
// and sticker layers in unzoomed stage coordinates.
type transformBox struct {
	center core.Point
	width  core.Points
	height core.Points
	angle  float64 // radians, clockwise
	caps   transformCaps
}

const (
	transformRotateStemPt     core.Points = 22
	transformCornerRadiusPt   core.Points = 5.5
	transformRotateRadiusPt   core.Points = 7
	transformHitRadiusMousePt core.Points = 12
	transformHitRadiusTouchPt core.Points = 18
	transformCropMinPx                    = 4
	transformSnapRadians                  = 3 * math.Pi / 180
)

func transformScaleFactor(zoom float32) core.Points {
	if zoom <= 1 {
		return 1
	}
	return 1 / core.Points(zoom)
}

func transformHitRadius(zoom float32, touch bool) core.Points {
	base := transformHitRadiusMousePt
	if touch {
		base = transformHitRadiusTouchPt
	}
	return uiPt(base) * transformScaleFactor(zoom)
}

func transformRotateStem(zoom float32) core.Points {
	return uiPt(transformRotateStemPt) * transformScaleFactor(zoom)
}

func (e imageEditor) activeTransformBox(display imageDisplay) (transformBox, bool) {
	if display.frame.Size.Width <= 0 || display.frame.Size.Height <= 0 || e.pixels == nil {
		return transformBox{}, false
	}
	if e.cropping() && !e.crop.Empty() {
		frame := display.cropFrame(e.crop)
		if frame.Size.Width <= 0 || frame.Size.Height <= 0 {
			return transformBox{}, false
		}
		return transformBox{
			center: core.Point{
				X: frame.Origin.X + frame.Size.Width/2,
				Y: frame.Origin.Y + frame.Size.Height/2,
			},
			width:  frame.Size.Width,
			height: frame.Size.Height,
			caps: transformCaps{
				resizeCorners: true,
				resizeEdges:   true,
				dimOutside:    true,
			},
		}, true
	}
	if e.selected >= 0 && e.selected < len(e.layers) {
		l := e.layers[e.selected]
		if l.pixels == nil || l.pixels.Rect.Empty() {
			return transformBox{}, false
		}
		fit := display.frame.Size.Width / core.Points(display.size.X)
		return transformBox{
			center: display.imageToStage(l.x, l.y),
			width:  core.Points(float64(l.pixels.Rect.Dx())*l.scale) * fit,
			height: core.Points(float64(l.pixels.Rect.Dy())*l.scale) * fit,
			angle:  l.angle,
			caps: transformCaps{
				resizeCorners: true,
				rotate:        true,
			},
		}, true
	}
	return transformBox{}, false
}

func (b transformBox) toLocal(p core.Point) (lx, ly core.Points) {
	dx, dy := float64(p.X-b.center.X), float64(p.Y-b.center.Y)
	s, c := math.Sincos(b.angle)
	return core.Points(c*dx + s*dy), core.Points(-s*dx + c*dy)
}

func (b transformBox) hitTest(p core.Point, zoom float32, touch bool) transformHandle {
	lx, ly := b.toLocal(p)
	hw, hh := b.width/2, b.height/2
	r := float64(transformHitRadius(zoom, touch))
	inside := math.Abs(float64(lx)) <= float64(hw) && math.Abs(float64(ly)) <= float64(hh)
	distCenter := math.Hypot(float64(lx), float64(ly))

	if b.caps.rotate {
		stem := transformRotateStem(zoom)
		if math.Hypot(float64(lx), float64(ly+hh+stem)) <= r {
			return handleRotate
		}
	}

	if b.caps.resizeCorners {
		corners := [4]struct {
			h    transformHandle
			x, y core.Points
		}{
			{handleNW, -hw, -hh},
			{handleNE, hw, -hh},
			{handleSE, hw, hh},
			{handleSW, -hw, hh},
		}
		best := handleNone
		bestDist := r + 1
		for _, c := range corners {
			d := math.Hypot(float64(lx-c.x), float64(ly-c.y))
			if d <= r && d < bestDist {
				best, bestDist = c.h, d
			}
		}
		if best != handleNone && (!inside || bestDist <= distCenter) {
			return best
		}
	}

	if b.caps.resizeEdges {
		best := handleNone
		bestDist := r + 1
		if math.Abs(float64(lx)) <= float64(hw)+r*0.25 {
			if d := math.Abs(float64(ly + hh)); d <= r && d < bestDist {
				best, bestDist = handleN, d
			}
			if d := math.Abs(float64(ly - hh)); d <= r && d < bestDist {
				best, bestDist = handleS, d
			}
		}
		if math.Abs(float64(ly)) <= float64(hh)+r*0.25 {
			if d := math.Abs(float64(lx + hw)); d <= r && d < bestDist {
				best, bestDist = handleW, d
			}
			if d := math.Abs(float64(lx - hw)); d <= r && d < bestDist {
				best, bestDist = handleE, d
			}
		}
		if best != handleNone && (!inside || bestDist <= distCenter) {
			return best
		}
	}

	if inside {
		return handleMove
	}
	return handleNone
}

func (h transformHandle) isCorner() bool {
	return h == handleNW || h == handleNE || h == handleSE || h == handleSW
}

func (h transformHandle) cursor(boxAngle float64, dragging bool) core.Cursor {
	switch h {
	case handleNone:
		return core.CursorAuto
	case handleMove:
		return core.CursorMove
	case handleRotate:
		if dragging {
			return core.CursorGrabbing
		}
		return core.CursorGrab
	}
	var base float64
	switch h {
	case handleE, handleW:
		base = 0
	case handleSE, handleNW:
		base = math.Pi / 4
	case handleS, handleN:
		base = math.Pi / 2
	case handleSW, handleNE:
		base = 3 * math.Pi / 4
	default:
		return core.CursorAuto
	}
	theta := math.Mod(base+boxAngle, math.Pi)
	if theta < 0 {
		theta += math.Pi
	}
	sector := int(math.Round(theta/(math.Pi/4))) % 4
	switch sector {
	case 0:
		return core.CursorColResize
	case 1:
		return core.CursorNwseResize
	case 2:
		return core.CursorRowResize
	default:
		return core.CursorNeswResize
	}
}

func snapCardinalAngle(rad float64) float64 {
	quarter := math.Round(rad/(math.Pi/2)) * (math.Pi / 2)
	if math.Abs(rad-quarter) <= transformSnapRadians {
		return quarter
	}
	return rad
}

type editorCropDrag struct {
	handle transformHandle
	start  image.Point
	origin image.Rectangle
}

func (e *imageEditor) panCrop(phase core.GesturePhase, point core.Point, display imageDisplay, zoom float32, touch bool) {
	if e.pixels == nil {
		return
	}
	bounds := e.pixels.Bounds()
	at := display.imagePoint(point, true)
	switch phase {
	case core.GestureBegan:
		e.cropDrag = nil
		h := handleNone
		if box, ok := e.activeTransformBox(display); ok {
			h = box.hitTest(point, zoom, touch)
		}
		// Dragging the interior of a full-image crop box draws a new selection
		// since a full-image box cannot move inside the image bounds.
		if h == handleMove && e.crop == bounds {
			h = handleNone
		}
		if h == handleNone {
			e.cropAnchor, e.crop = at, image.Rectangle{}
			e.cropDrag = &editorCropDrag{handle: handleNone, start: at, origin: bounds}
			return
		}
		e.cropDrag = &editorCropDrag{handle: h, start: at, origin: e.crop}
	case core.GestureChanged, core.GestureEnded:
		if e.cropDrag == nil {
			e.crop = image.Rectangle{Min: e.cropAnchor, Max: at}.Canon()
			return
		}
		d := e.cropDrag
		if d.handle == handleNone {
			e.crop = image.Rectangle{Min: e.cropAnchor, Max: at}.Canon()
			if phase == core.GestureEnded && (e.crop.Dx() < transformCropMinPx || e.crop.Dy() < transformCropMinPx) {
				e.crop = bounds
			}
		} else if d.handle == handleMove {
			dx := at.X - d.start.X
			dy := at.Y - d.start.Y
			dx = min(max(dx, bounds.Min.X-d.origin.Min.X), bounds.Max.X-d.origin.Max.X)
			dy = min(max(dy, bounds.Min.Y-d.origin.Min.Y), bounds.Max.Y-d.origin.Max.Y)
			e.crop = d.origin.Add(image.Pt(dx, dy))
		} else {
			r := d.origin
			if d.handle == handleNW || d.handle == handleW || d.handle == handleSW {
				r.Min.X = min(max(at.X, bounds.Min.X), r.Max.X-transformCropMinPx)
			}
			if d.handle == handleNE || d.handle == handleE || d.handle == handleSE {
				r.Max.X = max(min(at.X, bounds.Max.X), r.Min.X+transformCropMinPx)
			}
			if d.handle == handleNW || d.handle == handleN || d.handle == handleNE {
				r.Min.Y = min(max(at.Y, bounds.Min.Y), r.Max.Y-transformCropMinPx)
			}
			if d.handle == handleSW || d.handle == handleS || d.handle == handleSE {
				r.Max.Y = max(min(at.Y, bounds.Max.Y), r.Min.Y+transformCropMinPx)
			}
			e.crop = r
		}
		if phase == core.GestureEnded {
			e.cropDrag = nil
		}
	case core.GestureCancelled:
		if e.cropDrag != nil {
			e.crop = e.cropDrag.origin
		} else {
			e.resetCrop()
		}
		e.cropDrag = nil
	}
}

func (v *lightboxViewport) transformOverlay(display *core.Memo[imageDisplay]) core.Node {
	return core.Show{
		When: func() bool {
			e := v.editor.Get()
			return (e.cropping() && !e.crop.Empty()) || e.selected >= 0
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				PointerEvents: core.PointerEventsNone,
				Style: core.Style{
					Position: core.Absolute,
					Left:     core.Pt(0),
					Top:      core.Pt(0),
					Right:    core.Pt(0),
					Bottom:   core.Pt(0),
				},
				Children: []core.Node{core.Canvas{
					TestID:         "image-editor-transform-box",
					ElementsHidden: true,
					Style:          fillBox,
					Draw: func(d *core.Drawing, size core.Size) {
						e := v.editor.Get()
						disp := display.Get()
						box, ok := e.activeTransformBox(disp)
						if !ok || size.Width <= 0 || size.Height <= 0 {
							return
						}
						drawTransformBox(d, disp.frame, box, v.scale.Get(), uiRoles(cx).Accent)
					},
				}},
			}
		},
	}
}

func drawTransformBox(d *core.Drawing, picFrame core.Bounds, box transformBox, zoom float32, accent core.Color) {
	inv := float32(transformScaleFactor(zoom))
	hw, hh := float32(box.width)/2, float32(box.height)/2
	cx, cy := float32(box.center.X), float32(box.center.Y)

	if box.caps.dimOutside {
		// Dim outside the crop box within the picture frame.
		dim := core.RGBA(0x000000, 0.52)
		px, py := float32(picFrame.Origin.X), float32(picFrame.Origin.Y)
		pw, ph := float32(picFrame.Size.Width), float32(picFrame.Size.Height)
		x0, y0 := cx-hw, cy-hh
		x1, y1 := cx+hw, cy+hh
		d.SetFillColor(dim)
		if y0 > py {
			d.FillRect(px, py, pw, y0-py)
		}
		if y1 < py+ph {
			d.FillRect(px, y1, pw, py+ph-y1)
		}
		if x0 > px {
			d.FillRect(px, y0, x0-px, y1-y0)
		}
		if x1 < px+pw {
			d.FillRect(x1, y0, px+pw-x1, y1-y0)
		}
	}

	d.Save().Translate(cx, cy).Rotate(float32(box.angle))

	if box.caps.dimOutside {
		// Subtle rule-of-thirds guides inside the crop box.
		gridW := float32(uiPt(1)) * inv
		d.SetStrokeColor(core.RGBA(0xffffff, 0.34)).SetLineWidth(gridW)
		for _, frac := range [2]float32{1.0 / 3.0, 2.0 / 3.0} {
			gx := -hw + float32(box.width)*frac
			gy := -hh + float32(box.height)*frac
			d.BeginPath().MoveTo(gx, -hh).LineTo(gx, hh).Stroke()
			d.BeginPath().MoveTo(-hw, gy).LineTo(hw, gy).Stroke()
		}

		// Crisp white crop border with dark contrast halo.
		d.SetStrokeColor(core.RGBA(0x000000, 0.45)).SetLineWidth(float32(uiPt(3))*inv).StrokeRect(-hw, -hh, float32(box.width), float32(box.height))
		d.SetStrokeColor(core.RGBA(0xffffff, 0.95)).SetLineWidth(float32(uiPt(1.5))*inv).StrokeRect(-hw, -hh, float32(box.width), float32(box.height))

		// L-shaped corner brackets.
		arm := min(float32(uiPt(14))*inv, min(hw, hh)*0.6)
		thick := float32(uiPt(3)) * inv
		shadow := float32(uiPt(4.5)) * inv
		corners := [4]struct{ sx, sy float32 }{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
		for _, c := range corners {
			x, y := c.sx*hw, c.sy*hh
			d.SetStrokeColor(core.RGBA(0x000000, 0.45)).SetLineWidth(shadow)
			d.BeginPath().MoveTo(x, y-c.sy*arm).LineTo(x, y).LineTo(x-c.sx*arm, y).Stroke()
			d.SetStrokeColor(core.RGB(0xffffff)).SetLineWidth(thick)
			d.BeginPath().MoveTo(x, y-c.sy*arm).LineTo(x, y).LineTo(x-c.sx*arm, y).Stroke()
		}

		// Centered edge bars.
		edgeHalf := min(float32(uiPt(10))*inv, min(hw, hh)*0.35)
		if edgeHalf >= float32(uiPt(3))*inv {
			for _, sy := range [2]float32{-1, 1} {
				y := sy * hh
				d.SetStrokeColor(core.RGBA(0x000000, 0.45)).SetLineWidth(shadow)
				d.BeginPath().MoveTo(-edgeHalf, y).LineTo(edgeHalf, y).Stroke()
				d.SetStrokeColor(core.RGB(0xffffff)).SetLineWidth(thick)
				d.BeginPath().MoveTo(-edgeHalf, y).LineTo(edgeHalf, y).Stroke()
			}
			for _, sx := range [2]float32{-1, 1} {
				x := sx * hw
				d.SetStrokeColor(core.RGBA(0x000000, 0.45)).SetLineWidth(shadow)
				d.BeginPath().MoveTo(x, -edgeHalf).LineTo(x, edgeHalf).Stroke()
				d.SetStrokeColor(core.RGB(0xffffff)).SetLineWidth(thick)
				d.BeginPath().MoveTo(x, -edgeHalf).LineTo(x, edgeHalf).Stroke()
			}
		}
	} else {
		// Selection outline for text / sticker layers.
		d.SetStrokeColor(core.RGBA(0x000000, 0.35)).SetLineWidth(float32(uiPt(3))*inv).StrokeRect(-hw, -hh, float32(box.width), float32(box.height))
		d.SetStrokeColor(accent).SetLineWidth(float32(uiPt(1.5))*inv).StrokeRect(-hw, -hh, float32(box.width), float32(box.height))

		if box.caps.rotate {
			stem := float32(transformRotateStem(zoom))
			knobR := float32(uiPt(transformRotateRadiusPt)) * inv
			// Stem from top-center edge to rotation knob.
			d.SetStrokeColor(core.RGBA(0x000000, 0.35)).SetLineWidth(float32(uiPt(3)) * inv)
			d.BeginPath().MoveTo(0, -hh).LineTo(0, -hh-stem).Stroke()
			d.SetStrokeColor(accent).SetLineWidth(float32(uiPt(1.5)) * inv)
			d.BeginPath().MoveTo(0, -hh).LineTo(0, -hh-stem).Stroke()
			// Rotation knob.
			ry := -hh - stem
			d.SetFillColor(core.RGB(0xffffff)).BeginPath().Ellipse(0, ry, knobR, knobR).Fill()
			d.SetStrokeColor(accent).SetLineWidth(float32(uiPt(1.75))*inv).BeginPath().Ellipse(0, ry, knobR, knobR).Stroke()
			// Circular arc cue inside rotation knob.
			arcR := knobR * 0.48
			d.SetStrokeColor(accent).SetLineWidth(float32(uiPt(1.25)) * inv)
			d.BeginPath().Arc(0, ry, arcR, -math.Pi*0.75, math.Pi*0.65, false).Stroke()
		}

		if box.caps.resizeCorners {
			r := float32(uiPt(transformCornerRadiusPt)) * inv
			strokeW := float32(uiPt(1.75)) * inv
			for _, pt := range [4][2]float32{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}} {
				d.SetFillColor(core.RGB(0xffffff)).BeginPath().Ellipse(pt[0], pt[1], r, r).Fill()
				d.SetStrokeColor(accent).SetLineWidth(strokeW).BeginPath().Ellipse(pt[0], pt[1], r, r).Stroke()
			}
		}
	}

	d.Restore()
}
