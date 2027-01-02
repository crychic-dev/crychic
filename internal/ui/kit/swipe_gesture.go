// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/mobile"
)

const (
	DefaultSwipeMinHorizRatio = float32(2.5) // ~21.8° cone from horizontal
	DefaultSwipeThreshold     = core.Points(44)
	DefaultSwipeMaxPull       = core.Points(56)
	DefaultSwipePanActiveX    = core.Points(10)
	DefaultSwipePanFailY      = core.Points(12)
)

// horizontalSwipeDirection identifies which way a horizontal swipe row is pulled.
type SwipeDirection uint8

const (
	SwipeNone  SwipeDirection = iota
	SwipeLeft                 // right-to-left (negative TranslateX)
	SwipeRight                // left-to-right (positive TranslateX)
)

type swipeSource uint8

const (
	swipeNone swipeSource = iota
	swipeTouchpad
	swipeTouchscreen
)

// horizontalSwipeConfig configures a reusable horizontal swipe-to-action gesture
// shared across touchpad two-finger swipes and touchscreen finger drags.
type HorizontalSwipeConfig struct {
	// CanSwipeLeft and CanSwipeRight report whether swiping in that direction
	// is currently enabled. Leaving either nil disables that direction.
	CanSwipeLeft  func() bool
	CanSwipeRight func() bool

	// OnCommitLeft and OnCommitRight run when a swipe in that direction is
	// released past Threshold.
	OnCommitLeft  func()
	OnCommitRight func()

	// OnBegin runs when a swipe gesture starts (for example, to record user input).
	OnBegin func()

	// Threshold is the visual pull distance required to arm a commit (default 44pt).
	Threshold core.Points
	// MaxPull is the distance before rubber-banding begins (default 56pt).
	MaxPull core.Points
	// MinHorizRatio is the touchpad WheelActivation horizontal-to-vertical ratio (default 2.5).
	MinHorizRatio float32
	// PanActiveX and PanFailY configure touchscreen PanActivation (defaults 10pt, 12pt).
	PanActiveX core.Points
	PanFailY   core.Points
}

// Direction keeps the revealed side mounted through the spring back to rest.
// Armed clears immediately on release or cancellation.
type HorizontalSwipe struct {
	TranslateX *core.AnimatedValue
	Armed      *core.Signal[bool]
	Direction  *core.Signal[SwipeDirection]

	cx           *core.Scope
	Config       HorizontalSwipeConfig
	active       swipeSource
	rawX         float64
	touchOriginX float64
}

func NewHorizontalSwipe(cx *core.Scope, cfg HorizontalSwipeConfig) *HorizontalSwipe {
	if cfg.Threshold <= 0 {
		cfg.Threshold = DefaultSwipeThreshold
	}
	if cfg.MaxPull <= 0 {
		cfg.MaxPull = DefaultSwipeMaxPull
	}
	if cfg.MinHorizRatio <= 0 {
		cfg.MinHorizRatio = DefaultSwipeMinHorizRatio
	}
	if cfg.PanActiveX <= 0 {
		cfg.PanActiveX = DefaultSwipePanActiveX
	}
	if cfg.PanFailY <= 0 {
		cfg.PanFailY = DefaultSwipePanFailY
	}
	return &HorizontalSwipe{
		TranslateX: core.NewAnimatedValue(cx, 0),
		Armed:      core.NewSignal(cx, false),
		Direction:  core.NewSignal(cx, SwipeNone),
		cx:         cx,
		Config:     cfg,
	}
}

func (s *HorizontalSwipe) canLeft() bool {
	return s.Config.CanSwipeLeft != nil && s.Config.CanSwipeLeft()
}

func (s *HorizontalSwipe) canRight() bool {
	return s.Config.CanSwipeRight != nil && s.Config.CanSwipeRight()
}

func (s *HorizontalSwipe) applyRaw(rawX float64, canLeft, canRight bool) {
	if !canLeft && rawX < 0 {
		rawX = 0
	}
	if !canRight && rawX > 0 {
		rawX = 0
	}
	s.rawX = rawX

	maxPull := float64(Pt(s.cx, s.Config.MaxPull))
	threshold := float64(Pt(s.cx, s.Config.Threshold))
	var lo, hi float64
	if canLeft {
		lo = -maxPull
	}
	if canRight {
		hi = maxPull
	}
	visualX := core.RubberBandClamp(s.rawX, lo, hi, maxPull*1.5)
	s.TranslateX.Set(visualX)

	wasArmed := s.Armed.GetUntracked()
	var armed bool
	switch {
	case visualX < 0:
		s.Direction.Set(SwipeLeft)
		armed = -visualX >= threshold
	case visualX > 0:
		s.Direction.Set(SwipeRight)
		armed = visualX >= threshold
	default:
		s.Direction.Set(SwipeNone)
	}
	s.Armed.Set(armed)
	if armed && !wasArmed {
		mobile.PlayHaptic(s.cx, mobile.HapticMedium)
	}
}

// Reset cancels any active swipe and returns the row to rest.
func (s *HorizontalSwipe) Reset(animate bool) {
	s.active = swipeNone
	s.rawX = 0
	s.touchOriginX = 0
	if animate && !core.Untracked(s.cx, s.cx.Env().ReduceMotion) {
		s.cx.StartAnimation(core.Spring(s.TranslateX, 0, MotionSwipeSpring()), func(finished bool) {
			if finished {
				s.Direction.Set(SwipeNone)
			}
		})
	} else {
		s.TranslateX.Set(0)
		s.Direction.Set(SwipeNone)
	}
	s.Armed.Set(false)
}

func (s *HorizontalSwipe) commit(dir SwipeDirection, canLeft, canRight bool) {
	switch dir {
	case SwipeLeft:
		if canLeft && s.Config.OnCommitLeft != nil {
			s.Config.OnCommitLeft()
		}
	case SwipeRight:
		if canRight && s.Config.OnCommitRight != nil {
			s.Config.OnCommitRight()
		}
	}
}

// OnWheel handles touchpad two-finger horizontal swipe gestures.
func (s *HorizontalSwipe) OnWheel(ev core.WheelEvent) bool {
	if !ev.Touchpad || s.active == swipeTouchscreen {
		return false
	}
	canL, canR := s.canLeft(), s.canRight()
	switch ev.Phase {
	case core.GestureBegan:
		if !canL && !canR {
			return false
		}
		if s.Config.OnBegin != nil {
			s.Config.OnBegin()
		}
		s.TranslateX.Stop()
		s.active = swipeTouchpad
		s.rawX = 0
		if ev.Delta.X != 0 {
			s.applyRaw(float64(ev.Delta.X), canL, canR)
		}
	case core.GestureChanged:
		if s.active != swipeTouchpad {
			return false
		}
		if !canL && !canR {
			s.Reset(true)
			return true
		}
		s.applyRaw(s.rawX+float64(ev.Delta.X), canL, canR)
	case core.GestureEnded, core.GestureCancelled:
		if s.active != swipeTouchpad {
			return false
		}
		dir := s.Direction.GetUntracked()
		committed := ev.Phase == core.GestureEnded && s.Armed.GetUntracked()
		s.Reset(true)
		if committed {
			s.commit(dir, canL, canR)
		}
	}
	return true
}

// OnPan handles touchscreen horizontal swipe gestures.
func (s *HorizontalSwipe) OnPan(ev core.PanEvent) {
	if ev.Pointer != core.PointerTouch || s.active == swipeTouchpad {
		return
	}
	canL, canR := s.canLeft(), s.canRight()
	switch ev.Phase {
	case core.GestureBegan:
		if !canL && !canR {
			return
		}
		// Reserve both physical edges for system back, regardless of layout direction.
		if IsMobilePlatform(s.cx) {
			const backEdge = 24
			start := ev.PagePosition.X - ev.Translation.X
			if start < backEdge || start > s.cx.Env().Window().Width-backEdge {
				return
			}
		}
		if s.Config.OnBegin != nil {
			s.Config.OnBegin()
		}
		s.TranslateX.Stop()
		s.active = swipeTouchscreen
		slop := float64(Pt(s.cx, s.Config.PanActiveX))
		tx := float64(ev.Translation.X)
		switch {
		case tx < 0 && canL:
			s.touchOriginX = max(tx, -slop)
		case tx > 0 && canR:
			s.touchOriginX = min(tx, slop)
		default:
			s.touchOriginX = 0
		}
		s.applyRaw(tx-s.touchOriginX, canL, canR)
	case core.GestureChanged:
		if s.active != swipeTouchscreen {
			return
		}
		if !canL && !canR {
			s.Reset(true)
			return
		}
		s.applyRaw(float64(ev.Translation.X)-s.touchOriginX, canL, canR)
	case core.GestureEnded, core.GestureCancelled:
		if s.active != swipeTouchscreen {
			return
		}
		if ev.Phase == core.GestureEnded && (canL || canR) {
			s.applyRaw(float64(ev.Translation.X)-s.touchOriginX, canL, canR)
		}
		dir := s.Direction.GetUntracked()
		committed := ev.Phase == core.GestureEnded && s.Armed.GetUntracked()
		s.Reset(true)
		if committed {
			s.commit(dir, canL, canR)
		}
	}
}

// WheelActivation returns the touchpad wheel activation filter for this swipe.
func (s *HorizontalSwipe) WheelActivation() core.WheelActivation {
	return core.WheelActivation{
		Source:             core.WheelTouchpad,
		MinHorizontalRatio: s.Config.MinHorizRatio,
	}
}

// PanActivation returns the touchscreen pan activation thresholds for this swipe.
func (s *HorizontalSwipe) PanActivation() core.PanActivation {
	return core.PanActivation{
		ActiveOffsetX: Pt(s.cx, s.Config.PanActiveX),
		FailOffsetY:   Pt(s.cx, s.Config.PanFailY),
	}
}

// Apply attaches the touchpad and touchscreen swipe handlers and activation
// filters to v.
func (s *HorizontalSwipe) Apply(v *core.View) {
	v.OnWheel = s.OnWheel
	v.WheelActivation = s.WheelActivation()
	v.OnPan = s.OnPan
	v.PanActivation = s.PanActivation()
}
