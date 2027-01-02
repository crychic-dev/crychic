// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (a *App) usesInAppPiP() bool { return a.isSinglePane() || kit.IsMobilePlatform(a.cx) }

type callPiPCorner struct{ left, bottom bool }

type callPiPLayout struct {
	origin, travel core.Point
	size           core.Size
}

// A non-separating crease may leave the workspace in one region. Keep the
// larger side available for dragging, including for a zero-width fold.
func clearPiPFold(lo, hi, cut, width core.Points) (core.Points, core.Points) {
	if cut >= hi || cut+width <= lo {
		return lo, hi
	}
	if cut-lo >= hi-(cut+width) {
		return lo, cut
	}
	return cut + width, hi
}

// The viewport is the actual timeline (above the growing composer) or the
// room list (above the compact strip). Intersect it with one safe fold region
// in window coordinates; keyboard height is an occlusion, not extra padding.
func fitCallPiP(view core.Bounds, fold foldLayout, cuts []core.Obstruction, keyboardTop core.Points, factor float32, portrait bool) callPiPLayout {
	region := fold.first
	if fold.posture == book && view.Origin.X >= fold.second.Origin.X || fold.posture == tabletop && view.Origin.Y >= fold.second.Origin.Y {
		region = fold.second
	}
	x := max(view.Origin.X, region.Origin.X)
	y := max(view.Origin.Y, region.Origin.Y+kit.ScalePt(kit.HeaderBarHeight, factor))
	right := min(view.Origin.X+view.Size.Width, region.Origin.X+region.Size.Width)
	bottom := min(view.Origin.Y+view.Size.Height, region.Origin.Y+region.Size.Height, keyboardTop)
	for _, cut := range cuts {
		b := cut.Frame
		if cut.Horizontal {
			y, bottom = clearPiPFold(y, bottom, b.Origin.Y, b.Size.Height)
		} else {
			x, right = clearPiPFold(x, right, b.Origin.X, b.Size.Width)
		}
	}
	gap := kit.ScalePt(10, factor)
	w, h := right-x-2*gap, bottom-y-2*gap
	width := kit.ScalePt(148, factor)
	height := width * 9 / 16
	if portrait {
		width, height = height, width
	}
	ratio := min(1, w/width, h/height)
	width, height = width*ratio, height*ratio
	if max(width, height) < kit.ScalePt(3*kit.IconButtonSize+12, factor) {
		return callPiPLayout{}
	}
	return callPiPLayout{
		origin: core.Point{X: x + gap, Y: y + gap},
		travel: core.Point{X: max(0, w-width), Y: max(0, h-height)},
		size:   core.Size{Width: width, Height: height},
	}
}

func (a *App) callPiP(rooms *core.Ref) core.Node {
	return core.Show{
		When: func() bool { return a.presentation.target.Get() == inAppPiP && !a.addingAccount.Get() },
		Then: a.callContent(func(cx *core.Scope) core.Node {
			viewport := core.NewSignal(cx, core.Bounds{})
			cx.WatchBounds(func() *core.Ref {
				if a.activePane.Get() == paneRooms {
					return rooms
				}
				return &a.activeConversation().chatView.boxRef
			}, func(e core.BoundsEvent) { viewport.Set(e.Frame) })
			layout := core.NewMemo(cx, func() callPiPLayout {
				var portrait bool
				key := a.callPrimaryStream.Get()
				for _, s := range a.activeCall.Get().Streams {
					if s.ID == key.ID {
						portrait = s.Height > s.Width
						break
					}
				}
				env := cx.Env()
				return fitCallPiP(viewport.Get(), a.geometry(), env.Geometry().Obstructions, env.Window().Height-env.KeyboardHeight(), kit.Scale(cx), portrait)
			})
			return core.Show{When: func() bool { return layout.Get().size.Width > 0 }, Then: func(cx *core.Scope) core.Node {
				return a.callPiPVideo(cx, layout.Get)
			}}
		}),
	}
}

// PanValues live on the platform thread. Clamp their output, not the finger's
// translation, so grabbing a running spring resumes at its current position.
func callPiPAxis(v *core.AnimatedValue, distance core.Points) core.AnimatedNode {
	end := float64(distance)
	return core.Interpolate(v, core.Interpolation{Input: []float64{0, max(1, end)}, Output: []float64{0, end}, Extrapolate: core.ExtrapolateClamp})
}

func (a *App) callPiPVideo(cx *core.Scope, layout func() callPiPLayout) core.Node {
	pan := core.AnimatedXY{X: core.NewAnimatedValue(cx, 0), Y: core.NewAnimatedValue(cx, 0)}
	corner := &a.presentation.inAppCorner
	dragging := false
	snap := func(l callPiPLayout, animate bool) {
		var x, y float64
		if !corner.left {
			x = float64(l.travel.X)
		}
		if corner.bottom {
			y = float64(l.travel.Y)
		}
		if !animate || cx.Env().ReduceMotion() {
			pan.X.Set(x)
			pan.Y.Set(y)
			return
		}
		cfg := kit.MotionSwipeSpring()
		cfg.Damping = 2 * math.Sqrt(cfg.Stiffness*cfg.Mass)
		cx.StartAnimation(core.Parallel(core.Spring(pan.X, x, cfg), core.Spring(pan.Y, y, cfg)), nil)
	}
	// Follow interactive resizing and the keyboard directly. Only a release
	// should add motion on top of the platform's own layout changes.
	core.Watch(cx, layout, func(l callPiPLayout) {
		if !dragging {
			snap(l, false)
		}
	})
	o := newCallStageOverlay(cx, func() bool { return true })
	o.visible.Set(false)
	return core.View{
		TestID:    "call-pip",
		PanValues: pan,
		OnPan: func(e core.PanEvent) {
			switch e.Phase {
			case core.GestureBegan:
				dragging = true
			case core.GestureEnded, core.GestureCancelled:
				dragging = false
				l := layout()
				corner.left = e.Values.X < l.travel.X/2
				corner.bottom = e.Values.Y >= l.travel.Y/2
				snap(l, true)
			}
		},
		OnPress: func(core.PressEvent) { o.toggle() },
		StyleFunc: func() core.Style {
			l := layout()
			return core.Style{
				Position: core.Absolute,
				Left:     core.Pt(l.origin.X), Top: core.Pt(l.origin.Y),
				Width: core.Pt(l.size.Width), Height: core.Pt(l.size.Height),
				Overflow: core.Hidden, Background: theme.ColorRail,
				CornerRadius: kit.Pt(cx, 12), Cursor: core.CursorPointer,
				Animated: &core.AnimatedStyle{TranslateX: callPiPAxis(pan.X, l.travel.X), TranslateY: callPiPAxis(pan.Y, l.travel.Y)},
			}
		},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				return a.renderCallStreamSurface(cx, a.callPrimaryStream.Get(), inAppPiP, rtc.VideoDemand{Kind: rtc.VideoPresentationPiP, MaxWidth: 480, MaxHeight: 270})
			}),
			a.callPiPControls(cx, o, layout),
		},
	}
}

func (a *App) callPiPControls(cx *core.Scope, o *callStageOverlay, layout func() callPiPLayout) core.Node {
	fade := presenceMotionSpec{enterDur: kit.MotionQuick, exitDur: kit.MotionQuick}
	return animatedPresence(cx, o.visible.Get, fade, func(cx *core.Scope, animated *core.AnimatedStyle) core.Node {
		instance := a.activeCall.GetUntracked().InstanceID
		back := kit.IconButton(cx, lucide.Maximize2, func() string { return locales.CallReturn(cx) }, nil, a.callAction(cx, func() { a.returnToCall(instance) }))
		back.TestID = "call-pip-return"
		hide := kit.IconButton(cx, lucide.ChevronDown, func() string { return locales.CallPanelCollapse(cx) }, nil, a.callAction(cx, func() { a.presentation.inAppDismissed.Set(true) }))
		hide.TestID = "call-pip-hide"
		bar := core.View{TestID: "call-pip-controls", InertFunc: func() bool { return !cx.Present() }, StyleFunc: func() core.Style {
			st := a.floatingToolbarStyle(cx, a.mediaOverlaySurfaceStyle(kit.Pt(cx, 12)))
			if layout().size.Width > layout().size.Height {
				st.Direction = core.Row
			}
			st.Padding = core.All(kit.Pt(cx, 4))
			st.Animated = animated
			return st
		}, Children: []core.Node{back, a.callMicToggle(cx), hide}}
		o.holdBar(&bar)
		return core.View{
			PointerEvents: core.PointerEventsBoxNone,
			Style: core.Style{
				Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0),
				Width: core.Pct(100), Height: core.Pct(100),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{bar},
		}
	})
}
