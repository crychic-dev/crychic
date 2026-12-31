// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
)

const (
	lightboxSwipePanSlop          core.Points = 10
	lightboxSwipeMinDistance      core.Points = 56
	lightboxSwipeCommitFraction               = 0.22
	lightboxSwipeFlickVelocity    core.Points = 500
	lightboxSwipeFlickMinDistance core.Points = 24
)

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

type lightboxPagerState uint8

const (
	lightboxPagerIdle lightboxPagerState = iota
	lightboxPagerDragging
	lightboxPagerSettlingCommit
	lightboxPagerSettlingSpring
)

type lightboxPagerDrag struct {
	prev, next *lightboxTarget
	originX    float64
	rawX       float64
}

// lightboxPager drives the lightbox stage's three-page strip: the current
// picture or video in the middle with previews of its neighbors at either
// side, and one-finger horizontal swipes between them.
type lightboxPager struct {
	cx *core.Scope

	neighbors  func() (prev, next *lightboxTarget)
	showTarget func(*lightboxTarget)
	canSwipe   func() bool

	width      func() core.Points
	Offset     *core.AnimatedValue
	busyCh     *core.Signal[bool]
	state      lightboxPagerState
	panOwned   bool
	pinching   bool
	multiTouch bool
	drag       lightboxPagerDrag
	run        *core.AnimationRun
	seq        uint64
}

func newLightboxPager(cx *core.Scope) *lightboxPager {
	return &lightboxPager{
		cx:     cx,
		Offset: core.NewAnimatedValue(cx, 0),
		busyCh: core.NewSignal(cx, false),
	}
}

func (p *lightboxPager) bind(
	neighbors func() (prev, next *lightboxTarget),
	show func(*lightboxTarget),
	canSwipe func() bool,
) {
	p.neighbors = neighbors
	p.showTarget = show
	p.canSwipe = canSwipe
}

func (p *lightboxPager) bindWidth(width func() core.Points) {
	p.width = width
}

func (p *lightboxPager) stageWidth() core.Points {
	if p.width == nil {
		return 0
	}
	return p.width()
}

// onTouch tracks fingers so a second finger cancels a swipe instead of
// starting or finishing it, and keeps it cancelled until all fingers lift.
func (p *lightboxPager) onTouch(ev core.TouchEvent) {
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

func (p *lightboxPager) interruptForMultiTouch() {
	switch p.state {
	case lightboxPagerDragging:
		p.springBack()
	case lightboxPagerSettlingCommit:
		p.abort()
	}
}

// onPan handles a touch drag as a page swipe. It reports whether it consumed
// the pan; otherwise the viewport handles zoomed panning or editing.
func (p *lightboxPager) onPan(ev core.PanEvent) bool {
	return p.stripPan(ev)
}

func (p *lightboxPager) stripPan(ev core.PanEvent) bool {
	if ev.Pointer != core.PointerTouch {
		return false
	}
	if p.state == lightboxPagerDragging {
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
	if p.state != lightboxPagerIdle || p.pinching || p.multiTouch || !p.swipeAllowed() {
		return false
	}
	tx, ty := float64(ev.Translation.X), float64(ev.Translation.Y)
	if math.Abs(tx) <= math.Abs(ty) {
		return false
	}
	if p.neighbors == nil {
		return false
	}
	prev, next := p.neighbors()
	if prev == nil && next == nil {
		return false
	}
	p.panOwned = true
	p.state = lightboxPagerDragging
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
	p.drag = lightboxPagerDrag{prev: prev, next: next, originX: originX, rawX: tx - originX}
	p.applyDrag()
	return true
}

func (p *lightboxPager) swipeAllowed() bool {
	return p.canSwipe == nil || p.canSwipe()
}

func (p *lightboxPager) applyDrag() {
	width := p.stageWidth()
	p.Offset.Set(lightboxSwipeOffset(
		core.Points(p.drag.rawX), width, p.drag.prev != nil, p.drag.next != nil,
	))
}

func (p *lightboxPager) settle(vx core.Points) {
	width := p.stageWidth()
	base := lightboxSwipeOffset(
		core.Points(p.drag.rawX), width, p.drag.prev != nil, p.drag.next != nil,
	)
	step := lightboxSwipeCommit(
		core.Points(p.drag.rawX), vx, width, p.drag.prev != nil, p.drag.next != nil,
	)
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
	p.drag = lightboxPagerDrag{}
	if core.Untracked(p.cx, p.cx.Env().ReduceMotion) {
		p.abort()
		if p.showTarget != nil {
			p.showTarget(target)
		}
		return
	}
	p.state = lightboxPagerSettlingCommit
	p.seq++
	seq := p.seq
	p.stopRun()
	// The new current page starts where the neighbor preview was, then
	// settles to rest while the target already shows the new item.
	p.Offset.Set(to)
	if p.showTarget != nil {
		p.showTarget(target)
	}
	// The gesture runs under a transient page scope; arm the settle on the
	// pager's scope so switching from an image to a video does not stop it
	// with the outgoing page.
	p.cx.Run(func() {
		p.run = p.cx.StartAnimation(core.Timing(p.Offset, 0, core.TimingConfig{
			Duration: motionPane,
			Easing:   core.BezierEasing(snappyCurve),
		}), func(finished bool) {
			if !finished || seq != p.seq {
				return
			}
			p.run = nil
			p.state = lightboxPagerIdle
			p.Offset.Set(0)
			p.setBusy(false)
		})
	})
}

func (p *lightboxPager) springBack() {
	if p.state != lightboxPagerDragging {
		return
	}
	p.drag = lightboxPagerDrag{}
	p.seq++
	seq := p.seq
	p.stopRun()
	if core.Untracked(p.cx, p.cx.Env().ReduceMotion) {
		p.Offset.Stop()
		p.Offset.Set(0)
		p.state = lightboxPagerIdle
		p.setBusy(false)
		return
	}
	p.state = lightboxPagerSettlingSpring
	p.cx.Run(func() {
		p.run = p.cx.StartAnimation(core.Spring(p.Offset, 0, motionSwipeSpring()), func(finished bool) {
			if !finished || seq != p.seq {
				return
			}
			p.run = nil
			p.state = lightboxPagerIdle
			p.Offset.Set(0)
			p.setBusy(false)
		})
	})
}

// onPinch cancels any active swipe as a zoom gesture takes over.
func (p *lightboxPager) onPinch(ev core.GestureEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		p.pinching = true
		p.interruptForMultiTouch()
	case core.GestureEnded, core.GestureCancelled:
		p.pinching = false
	}
}

// goTo retargets the lightbox immediately, cancelling any swipe or settle.
func (p *lightboxPager) goTo(target *lightboxTarget) {
	if target == nil {
		return
	}
	p.cancel()
	if p.showTarget != nil {
		p.showTarget(target)
	}
}

// cancel stops any swipe or settle animation and returns the strip to rest.
func (p *lightboxPager) cancel() {
	p.abort()
	p.pinching = false
	p.multiTouch = false
}

func (p *lightboxPager) abort() {
	p.seq++
	p.stopRun()
	p.Offset.Stop()
	p.Offset.Set(0)
	p.state = lightboxPagerIdle
	p.panOwned = false
	p.drag = lightboxPagerDrag{}
	p.setBusy(false)
}

// busy reports whether a swipe or its settling animation is in progress.
func (p *lightboxPager) busy() bool {
	return p.busyCh.Get()
}

func (p *lightboxPager) setBusy(v bool) {
	if p.busyCh.GetUntracked() != v {
		p.busyCh.Set(v)
	}
}

func (p *lightboxPager) stopRun() {
	if p.run != nil {
		run := p.run
		p.run = nil
		run.Stop()
	}
}

// strip lays out the three moving pages over the stage. Its touch listener
// sees every finger on the stage so multi-touch cancels an active swipe.
func (p *lightboxPager) strip(children ...core.Node) core.Node {
	style := core.Style{
		Width:      core.Pct(100),
		Height:     core.Pct(100),
		Position:   core.Relative,
		Overflow:   core.Hidden,
		Background: theme.ColorRail,
	}
	return core.LayoutBuilder{
		Style: style,
		Build: func(_ *core.Scope, box core.LayoutBox) core.Node {
			p.bindWidth(func() core.Points { return box.Width() })
			return core.View{
				OnTouch: p.onTouch,
				Style: core.Style{
					Width:    core.Pct(100),
					Height:   core.Pct(100),
					Position: core.Relative,
				},
				Children: children,
			}
		},
	}
}

// slot wraps one page's content in its moving full-stage layer.
func (p *lightboxPager) slot(side lightboxPageSide, content core.Node) core.Node {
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
			width := float64(p.stageWidth())
			switch side {
			case lightboxPageCurrent:
				st.Animated = &core.AnimatedStyle{TranslateX: p.Offset}
			case lightboxPagePrev:
				st.PointerEvents = core.PointerEventsNone
				st.Animated = &core.AnimatedStyle{TranslateX: core.Add(p.Offset, core.Constant(-width))}
			case lightboxPageNext:
				st.PointerEvents = core.PointerEventsNone
				st.Animated = &core.AnimatedStyle{TranslateX: core.Add(p.Offset, core.Constant(width))}
			}
			return st
		},
		Children: []core.Node{content},
	}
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
