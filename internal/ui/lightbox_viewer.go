// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	lightboxSwipePanSlop          core.Points = 10
	lightboxSwipeMinDistance      core.Points = 56
	lightboxSwipeCommitFraction               = 0.22
	lightboxSwipeFlickVelocity    core.Points = 500
	lightboxSwipeFlickMinDistance core.Points = 24
	lightboxSwipeCommitDuration               = 220 * time.Millisecond
)

var lightboxSwipeSpring = core.SpringConfig{Stiffness: 340, Damping: 32, Mass: 1}

// lightboxPageSide names one of the three pages the lightbox stage lays out.
type lightboxPageSide uint8

const (
	lightboxPagePrev lightboxPageSide = iota
	lightboxPageCurrent
	lightboxPageNext
)

// lightboxPageStep is the page a committed horizontal swipe moves to.
type lightboxPageStep int

const (
	lightboxStepNone lightboxPageStep = iota
	lightboxStepPrev
	lightboxStepNext
)

type lightboxViewerState uint8

const (
	lightboxViewerIdle lightboxViewerState = iota
	lightboxViewerDragging
	lightboxViewerSettlingCommit
	lightboxViewerSettlingSpring
)

type lightboxViewerDrag struct {
	prev, next *lightboxTarget
	originX    float64
	rawX       float64
}

// lightboxViewer drives the lightbox stage: the current picture or video in
// the middle with previews of its neighbors at either side, one-finger page
// swipes, and the zoom/pan gestures of the picture itself.
type lightboxViewer struct {
	a  *App
	cx *core.Scope

	neighbors  func() (prev, next *lightboxTarget)
	showTarget func(*lightboxTarget)
	isEditing  func() bool

	stageSize *core.Signal[core.Size]
	stageRef  *core.Ref
	decoded   map[*lightboxTarget]lightboxPixels

	// Page strip state.
	Offset *core.AnimatedValue
	busyCh *core.Signal[bool]

	state      lightboxViewerState
	panOwned   bool
	pinching   bool
	multiTouch bool
	drag       lightboxViewerDrag
	run        *core.AnimationRun
	seq        uint64

	// Zoom/pan state.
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
		decoded:   map[*lightboxTarget]lightboxPixels{},
		Offset:    core.NewAnimatedValue(cx, 0),
		busyCh:    core.NewSignal(cx, false),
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
			p.cancel()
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

func (p *lightboxViewer) bind(neighbors func() (prev, next *lightboxTarget), show func(*lightboxTarget), editing func() bool) {
	p.neighbors = neighbors
	p.showTarget = show
	p.isEditing = editing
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

func (p *lightboxViewer) editing() bool {
	return p.isEditing != nil && p.isEditing()
}

// --- Page strip ---

// onTouch tracks fingers so a second finger cancels a swipe instead of
// starting it, and keeps it cancelled until all fingers lift.
func (p *lightboxViewer) onTouch(ev core.TouchEvent) {
	lifted := ev.Phase == core.TouchEnd || ev.Phase == core.TouchCancel
	active := 0
	for _, t := range ev.Touches {
		if lifted && t.Changed {
			continue
		}
		active++
	}
	switch {
	case active > 1:
		p.multiTouch = true
		p.interruptForMultiTouch()
	case active == 0:
		p.multiTouch = false
	}
}

func (p *lightboxViewer) interruptForMultiTouch() {
	switch p.state {
	case lightboxViewerDragging:
		p.springBack()
	case lightboxViewerSettlingCommit:
		p.abort()
	}
}

// onPan handles a stage drag: first as a one-finger page swipe, otherwise as
// a pan of the zoomed picture.
func (p *lightboxViewer) onPan(ev core.PanEvent) {
	if p.stripPan(ev) {
		return
	}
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

func (p *lightboxViewer) stripPan(ev core.PanEvent) bool {
	if ev.Pointer != core.PointerTouch {
		return false
	}
	if p.state == lightboxViewerDragging {
		switch ev.Phase {
		case core.GestureChanged:
			p.drag.rawX = float64(ev.Translation.X) - p.drag.originX
			p.applyDrag()
		case core.GestureEnded:
			p.panOwned = false
			p.drag.rawX = float64(ev.Translation.X) - p.drag.originX
			p.applyDrag()
			p.settle(ev.Velocity.X)
		case core.GestureCancelled:
			p.panOwned = false
			p.springBack()
		}
		return true
	}
	if p.panOwned {
		if ev.Phase == core.GestureEnded || ev.Phase == core.GestureCancelled {
			p.panOwned = false
		}
		return true
	}
	if ev.Phase != core.GestureBegan {
		return false
	}
	if p.state != lightboxViewerIdle || p.pinching || p.multiTouch || !p.canSwipe() {
		return false
	}
	tx, ty := float64(ev.Translation.X), float64(ev.Translation.Y)
	if math.Abs(tx) <= math.Abs(ty) {
		return false
	}
	prev, next := p.neighbors()
	if prev == nil && next == nil {
		return false
	}
	p.panOwned = true
	p.state = lightboxViewerDragging
	p.setBusy(true)
	// The stage keeps the platform's default pan activation so zoomed
	// pictures can still pan vertically; subtract its slop here so the page
	// follows the finger without a first-frame jump.
	slop := float64(lightboxSwipePanSlop)
	var originX float64
	if tx < 0 {
		originX = max(tx, -slop)
	} else {
		originX = min(tx, slop)
	}
	p.drag = lightboxViewerDrag{prev: prev, next: next, originX: originX, rawX: tx - originX}
	p.applyDrag()
	return true
}

func (p *lightboxViewer) canSwipe() bool {
	return !p.editing() && p.scale.GetUntracked() <= 1.001 &&
		p.panX.GetUntracked() == 0 && p.panY.GetUntracked() == 0
}

func (p *lightboxViewer) applyDrag() {
	width := p.stageSize.Get().Width
	p.Offset.Set(lightboxSwipeOffset(core.Points(p.drag.rawX), width, p.drag.prev != nil, p.drag.next != nil))
}

func (p *lightboxViewer) settle(vx core.Points) {
	width := p.stageSize.Get().Width
	base := lightboxSwipeOffset(core.Points(p.drag.rawX), width, p.drag.prev != nil, p.drag.next != nil)
	step := lightboxSwipeCommit(core.Points(p.drag.rawX), vx, width, p.drag.prev != nil, p.drag.next != nil)
	var target *lightboxTarget
	var to float64
	switch step {
	case lightboxStepNext:
		target = p.drag.next
		to = base + float64(width)
	case lightboxStepPrev:
		target = p.drag.prev
		to = base - float64(width)
	}
	if target == nil || width <= 0 {
		p.springBack()
		return
	}
	p.drag = lightboxViewerDrag{}
	if core.Untracked(p.cx, p.cx.Env().ReduceMotion) {
		p.abort()
		p.showTarget(target)
		return
	}
	p.state = lightboxViewerSettlingCommit
	p.seq++
	seq := p.seq
	p.stopRun()
	p.Offset.Set(to)
	p.showTarget(target)
	p.run = p.cx.StartAnimation(core.Timing(p.Offset, 0, core.TimingConfig{
		Duration: lightboxSwipeCommitDuration,
		Easing:   core.BezierEasing(core.EaseOut),
	}), func(finished bool) {
		if !finished || seq != p.seq {
			return
		}
		p.run = nil
		p.state = lightboxViewerIdle
		p.Offset.Set(0)
		p.setBusy(false)
	})
}

func (p *lightboxViewer) springBack() {
	if p.state != lightboxViewerDragging {
		return
	}
	p.drag = lightboxViewerDrag{}
	p.seq++
	seq := p.seq
	p.stopRun()
	if core.Untracked(p.cx, p.cx.Env().ReduceMotion) {
		p.Offset.Stop()
		p.Offset.Set(0)
		p.state = lightboxViewerIdle
		p.setBusy(false)
		return
	}
	p.state = lightboxViewerSettlingSpring
	p.run = p.cx.StartAnimation(core.Spring(p.Offset, 0, lightboxSwipeSpring), func(finished bool) {
		if !finished || seq != p.seq {
			return
		}
		p.run = nil
		p.state = lightboxViewerIdle
		p.Offset.Set(0)
		p.setBusy(false)
	})
}

// goTo retargets the viewer immediately, cancelling any swipe or settle.
func (p *lightboxViewer) goTo(target *lightboxTarget) {
	if target == nil {
		return
	}
	p.cancel()
	p.showTarget(target)
}

// cancel stops any swipe or settle animation and returns the stage to rest.
func (p *lightboxViewer) cancel() {
	p.abort()
	p.pinching = false
	p.multiTouch = false
}

func (p *lightboxViewer) abort() {
	p.seq++
	p.stopRun()
	p.Offset.Stop()
	p.Offset.Set(0)
	p.state = lightboxViewerIdle
	p.panOwned = false
	p.drag = lightboxViewerDrag{}
	p.setBusy(false)
}

// busy reports whether a swipe or its settling animation is in progress.
func (p *lightboxViewer) busy() bool {
	return p.busyCh.Get()
}

func (p *lightboxViewer) setBusy(v bool) {
	if p.busyCh.GetUntracked() != v {
		p.busyCh.Set(v)
	}
}

func (p *lightboxViewer) stopRun() {
	if p.run != nil {
		run := p.run
		p.run = nil
		run.Stop()
	}
}

// slot wraps one page's content in its moving full-stage layer.
func (p *lightboxViewer) slot(side lightboxPageSide, content core.Node) core.Node {
	testID := "lightbox-page-current"
	switch side {
	case lightboxPagePrev:
		testID = "lightbox-page-prev"
	case lightboxPageNext:
		testID = "lightbox-page-next"
	}
	return core.View{
		TestID: testID,
		StyleFunc: func() core.Style {
			st := core.Style{
				Position: core.Absolute,
				Left:     core.Pt(0),
				Top:      core.Pt(0),
				Right:    core.Pt(0),
				Bottom:   core.Pt(0),
			}
			switch side {
			case lightboxPageCurrent:
				st.Animated = &core.AnimatedStyle{TranslateX: p.Offset}
			case lightboxPagePrev:
				st.PointerEvents = core.PointerEventsNone
				st.Animated = &core.AnimatedStyle{TranslateX: core.Add(p.Offset, core.Constant(-float64(p.stageSize.Get().Width)))}
			case lightboxPageNext:
				st.PointerEvents = core.PointerEventsNone
				st.Animated = &core.AnimatedStyle{TranslateX: core.Add(p.Offset, core.Constant(float64(p.stageSize.Get().Width)))}
			}
			return st
		},
		Children: []core.Node{content},
	}
}

// --- Zoom and pan ---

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
	switch ev.Phase {
	case core.GestureBegan:
		p.pinching = true
		p.interruptForMultiTouch()
	case core.GestureEnded, core.GestureCancelled:
		p.pinching = false
	}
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

// lightboxSwipeOffset maps raw horizontal drag distance to the strip's visual
// offset, resisting past the edges that have no neighboring item.
func lightboxSwipeOffset(dx, width core.Points, canPrev, canNext bool) float64 {
	if width <= 0 {
		return 0
	}
	lo, hi := -float64(width), float64(width)
	if !canNext {
		lo = 0
	}
	if !canPrev {
		hi = 0
	}
	return core.RubberBandClamp(float64(dx), lo, hi, float64(width))
}

// lightboxSwipeCommit decides whether releasing at dx with velocity vx turns
// the page in a direction that has a neighbor.
func lightboxSwipeCommit(dx, vx, width core.Points, canPrev, canNext bool) lightboxPageStep {
	threshold := max(uiPt(lightboxSwipeMinDistance), core.Points(float64(width)*lightboxSwipeCommitFraction))
	if width <= 0 {
		threshold = uiPt(lightboxSwipeMinDistance)
	}
	flickMin := uiPt(lightboxSwipeFlickMinDistance)
	flickVelocity := uiPt(lightboxSwipeFlickVelocity)
	if dx < 0 && canNext && (-dx >= threshold || (vx <= -flickVelocity && -dx >= flickMin)) {
		return lightboxStepNext
	}
	if dx > 0 && canPrev && (dx >= threshold || (vx >= flickVelocity && dx >= flickMin)) {
		return lightboxStepPrev
	}
	return lightboxStepNone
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
