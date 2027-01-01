// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/kit"
)

type callStageOverlay struct {
	floating                                      func() bool
	visible, hovered, touching, focused, menuOpen *core.Signal[bool]
	held                                          *core.Memo[bool]
	timer                                         *kit.ScopeTimer
}

func newCallStageOverlay(cx *core.Scope, floating func() bool) *callStageOverlay {
	o := &callStageOverlay{
		floating: floating,
		visible:  core.NewSignal(cx, true),
		hovered:  core.NewSignal(cx, false),
		touching: core.NewSignal(cx, false),
		focused:  core.NewSignal(cx, false),
		menuOpen: core.NewSignal(cx, false),
		timer:    kit.NewScopeTimer(cx),
	}
	o.held = core.NewMemo(cx, func() bool {
		return !floating() || o.hovered.Get() || o.touching.Get() || o.focused.Get() || o.menuOpen.Get() || cx.Env().ScreenReader()
	})
	cx.Effect(func() {
		if o.held.Get() || o.visible.GetUntracked() {
			o.show()
		}
	})
	return o
}

func (o *callStageOverlay) show() {
	o.visible.Set(true)
	if o.held.Get() {
		o.timer.Cancel()
		return
	}
	o.timer.After(videoControlsHideDelay, func() { o.visible.Set(false) })
}

func (o *callStageOverlay) toggle() {
	if o.held.Get() {
		return
	}
	if !o.visible.GetUntracked() {
		o.show()
		return
	}
	o.timer.Cancel()
	o.visible.Set(false)
}

func (a *App) callStageControls(cx *core.Scope, o *callStageOverlay, showFilmstrip func() bool) core.Node {
	fade := presenceMotionSpec{enterDur: kit.MotionQuick, exitDur: kit.MotionQuick}
	return animatedPresence(cx, o.visible.Get, fade, func(cx *core.Scope, animated *core.AnimatedStyle) core.Node {
		bar := a.callStageControlBar(cx, o.floating, func(open bool) { o.menuOpen.Set(open) })
		o.holdBar(&bar)
		return core.View{
			InertFunc:     func() bool { return !cx.Present() },
			PointerEvents: core.PointerEventsBoxNone,
			StyleFunc: func() core.Style {
				st := callStageControlsStyle(cx, o.floating(), showFilmstrip())
				st.Animated = animated
				return st
			},
			Children: []core.Node{bar},
		}
	})
}

func callStageControlsStyle(cx *core.Scope, floating, showFilmstrip bool) core.Style {
	st := core.Style{
		FlexShrink:     core.NoShrink,
		Direction:      core.Row,
		JustifyContent: core.JustifyCenter,
		Padding:        core.Edges{Left: kit.Pt(cx, 12), Right: kit.Pt(cx, 12), Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 10)},
	}
	if floating {
		st.Position = core.Absolute
		st.Left, st.Right, st.Bottom = core.Pt(0), core.Pt(0), core.Pt(0)
		if showFilmstrip {
			st.Bottom = core.Pt(kit.Pt(cx, callFilmstripH+callFilmstripGap+callSpotlightPadY))
		}
	}
	return st
}

func (o *callStageOverlay) holdBar(bar *core.View) {
	bar.OnMouseEnter = func(core.MouseEvent) { o.hovered.Set(true) }
	bar.OnMouseLeave = func(core.MouseEvent) { o.hovered.Set(false) }
	bar.TouchPassive = true
	bar.OnTouchCapture = func(e core.TouchEvent) {
		switch e.Phase {
		case core.TouchStart:
			o.touching.Set(true)
		case core.TouchEnd, core.TouchCancel:
			o.touching.Set(false)
		}
	}
}
