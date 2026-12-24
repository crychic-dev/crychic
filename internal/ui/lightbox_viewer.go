// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// lightboxViewer owns the lightbox stage's zoom and pan gestures for the
// picture or video shown in the lightbox.
type lightboxViewer struct {
	a  *App
	cx *core.Scope

	stageSize *core.Signal[core.Size]
	stageRef  *core.Ref

	scale   *core.Signal[float32]
	panX    *core.Signal[core.Points]
	panY    *core.Signal[core.Points]
	panning *core.Signal[bool]

	animScale *core.AnimatedValue
	animPanX  *core.AnimatedValue
	animPanY  *core.AnimatedValue

	panStartX       core.Points
	panStartY       core.Points
	pinchStartScale float32
	pinchStartX     core.Points
	pinchStartY     core.Points
}

func newLightboxViewer(cx *core.Scope, a *App) *lightboxViewer {
	p := &lightboxViewer{
		a:         a,
		cx:        cx,
		stageSize: core.NewSignal(cx, core.Size{Width: uiPt(840), Height: uiPt(520)}),
		stageRef:  &core.Ref{},
		scale:     core.NewSignal[float32](cx, 1.0),
		panX:      core.NewSignal[core.Points](cx, 0),
		panY:      core.NewSignal[core.Points](cx, 0),
		panning:   core.NewSignal(cx, false),
		animScale: core.NewAnimatedValue(cx, 1.0),
		animPanX:  core.NewAnimatedValue(cx, 0),
		animPanY:  core.NewAnimatedValue(cx, 0),
	}
	// Keep zoomed pan offsets within bounds when the stage resizes (e.g. toggling fullscreen).
	cx.Effect(func() {
		_ = p.stageSize.Get()
		cx.Untrack(func() {
			if s := p.scale.GetUntracked(); s > 1.0 {
				nx, ny := p.clampPan(s, p.panX.GetUntracked(), p.panY.GetUntracked())
				if nx != p.panX.GetUntracked() || ny != p.panY.GetUntracked() {
					p.applyTransform(s, nx, ny, false)
				}
			}
		})
	})
	return p
}

func (p *lightboxViewer) onLayout(b core.Bounds) {
	if b.Size.Width > 0 && b.Size.Height > 0 {
		cur := p.stageSize.Get()
		if cur.Width != b.Size.Width || cur.Height != b.Size.Height {
			p.stageSize.Set(b.Size)
		}
	}
}

func (p *lightboxViewer) video() bool {
	t := p.a.lightbox.Get()
	return t != nil && t.IsVideo
}

// onPan pans the picture once it is zoomed in.
func (p *lightboxViewer) onPan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		p.panStartX = p.panX.Get()
		p.panStartY = p.panY.Get()
		p.panning.Set(p.scale.Get() > 1.0)
	case core.GestureChanged, core.GestureEnded:
		s := p.scale.Get()
		if s > 1.0 {
			nx, ny := p.clampPan(s, p.panStartX+ev.Translation.X, p.panStartY+ev.Translation.Y)
			p.applyTransform(s, nx, ny, false)
		}
		if ev.Phase == core.GestureEnded {
			p.panning.Set(false)
		}
	case core.GestureCancelled:
		p.panning.Set(false)
	}
}

func clampScale(s float32) float32 {
	if s < 1.0 {
		return 1.0
	}
	if s > 8.0 {
		return 8.0
	}
	return s
}

func (p *lightboxViewer) clampPan(scale float32, x, y core.Points) (core.Points, core.Points) {
	if scale <= 1.0 {
		return 0, 0
	}
	sz := p.stageSize.Get()
	maxX := sz.Width * core.Points(scale-1) / 2
	maxY := sz.Height * core.Points(scale-1) / 2
	if x < -maxX {
		x = -maxX
	} else if x > maxX {
		x = maxX
	}
	if y < -maxY {
		y = -maxY
	} else if y > maxY {
		y = maxY
	}
	return x, y
}

func (p *lightboxViewer) applyTransform(scale float32, x, y core.Points, animated bool) {
	p.scale.Set(scale)
	p.panX.Set(x)
	p.panY.Set(y)
	if animated {
		cfg := core.TimingConfig{
			Duration: 220 * time.Millisecond,
			Easing:   core.BezierEasing(core.EaseOut),
		}
		p.cx.StartAnimation(core.Parallel(
			core.Timing(p.animScale, float64(scale), cfg),
			core.Timing(p.animPanX, float64(x), cfg),
			core.Timing(p.animPanY, float64(y), cfg),
		), nil)
	} else {
		p.animScale.Set(float64(scale))
		p.animPanX.Set(float64(x))
		p.animPanY.Set(float64(y))
	}
}

func (p *lightboxViewer) zoomAround(fromScale float32, fromX, fromY core.Points, nextScale float32, anchor core.Point, animated bool) {
	nextScale = clampScale(nextScale)
	if fromScale <= 0 {
		fromScale = 1.0
	}
	sz := p.stageSize.Get()
	dx := anchor.X - sz.Width/2
	dy := anchor.Y - sz.Height/2
	ratio := core.Points(nextScale / fromScale)
	nx := dx - (dx-fromX)*ratio
	ny := dy - (dy-fromY)*ratio
	nx, ny = p.clampPan(nextScale, nx, ny)
	p.applyTransform(nextScale, nx, ny, animated)
}

func (p *lightboxViewer) setZoom(next float32, center *core.Point, animated bool) {
	sz := p.stageSize.Get()
	anchor := core.Point{X: sz.Width / 2, Y: sz.Height / 2}
	if center != nil {
		anchor = *center
	}
	p.zoomAround(p.scale.Get(), p.panX.Get(), p.panY.Get(), next, anchor, animated)
}

func (p *lightboxViewer) resetTransform() {
	p.applyTransform(1.0, 0, 0, false)
}

func (p *lightboxViewer) atRest() bool {
	return p.scale.GetUntracked() <= 1.001 &&
		p.panX.GetUntracked() == 0 && p.panY.GetUntracked() == 0
}

func (p *lightboxViewer) onDoubleClick(pos core.Point) {
	if p.scale.Get() > 1.05 {
		p.setZoom(1.0, nil, true)
		return
	}
	p.setZoom(2.5, &pos, true)
}

func (p *lightboxViewer) onPinch(ev core.GestureEvent) {
	if p.video() {
		return
	}
	switch ev.Phase {
	case core.GestureBegan:
		p.pinchStartScale = p.scale.Get()
		p.pinchStartX = p.panX.Get()
		p.pinchStartY = p.panY.Get()
	case core.GestureChanged, core.GestureEnded:
		if ev.Value > 0 {
			p.zoomAround(p.pinchStartScale, p.pinchStartX, p.pinchStartY, p.pinchStartScale*ev.Value, ev.Position, false)
		}
	}
}

func (p *lightboxViewer) onWheel(ev core.WheelEvent) bool {
	if p.video() {
		return false
	}
	if ev.Modifiers.Control || !ev.Touchpad {
		factor := float32(math.Exp(float64(ev.Delta.Y) * 0.004))
		p.zoomAround(p.scale.Get(), p.panX.Get(), p.panY.Get(), p.scale.Get()*factor, ev.Position, false)
		return true
	}
	if s := p.scale.Get(); s > 1.0 {
		nx, ny := p.clampPan(s, p.panX.Get()+ev.Delta.X, p.panY.Get()+ev.Delta.Y)
		p.applyTransform(s, nx, ny, false)
	}
	return true
}

func (p *lightboxViewer) cursor(editing bool) core.Cursor {
	return lightboxStageCursor(editing, p.scale.Get(), p.panning.Get())
}

// lightboxStageCursor is the pointer over the image stage: an open hand while
// a zoomed image can be dragged, a closed hand while it is being dragged.
func lightboxStageCursor(editing bool, scale float32, panning bool) core.Cursor {
	switch {
	case editing:
		return core.CursorAuto
	case panning:
		return core.CursorGrabbing
	case scale > 1.0:
		return core.CursorGrab
	default:
		return core.CursorAuto
	}
}
