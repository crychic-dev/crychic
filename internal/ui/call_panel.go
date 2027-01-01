// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (p *CallPresentationCoordinator) closePiP() {
	if w := p.pip.GetUntracked(); w != nil {
		p.pip.Set(nil)
		w.Close()
	}
}

func (p *CallPresentationCoordinator) dismissPiP(w *desktop.Window, instance uint64) {
	if p.pip.GetUntracked() != w || !p.app.currentCall(instance) {
		return
	}
	p.pipDismissed = true
	p.closePiP()
}

func (p *CallPresentationCoordinator) openPiP(instance uint64) {
	a := p.app
	a.runOnApp(func(appCx *core.Scope) {
		w := a.openPanel(desktop.PanelOptions{
			Width: 320, Height: 180, Floating: true, Transparent: true,
			NoActivate: true, ExcludeFromCapture: true, NoAnimation: true,
		}, func(cx *core.Scope) core.Node {
			return a.mountCallSurface(cx, panelWindow).callPanel(cx, instance)
		})
		if w == nil {
			p.pipDismissed = true
			return
		}
		p.pip.Set(w)
		dismiss := func() { p.dismissPiP(w, instance) }
		w.OnClose(appCx, dismiss)
		w.OnPlacementError(appCx, func(error) { dismiss() })
		w.Show()
	})
}

func (a *App) callPanel(cx *core.Scope, instance uint64) core.Node {
	widths := [...]core.Points{240, 320, 480}
	size := core.NewSignal(cx, 1)
	collapsed := core.NewSignal(cx, false)
	cx.Effect(func() {
		width := widths[size.Get()]
		height := width * 9 / 16
		if collapsed.Get() {
			width, height = 220, 48
		}
		a.window.SetFrame(desktop.WindowFrame{Width: kit.Pt(cx, width), Height: kit.Pt(cx, height)})
	})
	return core.View{TestID: "call-panel", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style: core.Style{FlexGrow: 1, CornerRadius: kit.Pt(cx, 14), Overflow: core.Hidden, Background: theme.ColorRail},
		Children: []core.Node{core.Show{When: collapsed.Get, Then: func(cx *core.Scope) core.Node {
			return a.callPanelPill(cx, func() { collapsed.Set(false) })
		}, Else: func(cx *core.Scope) core.Node {
			o := newCallStageOverlay(cx, func() bool { return true })
			return core.View{TestID: "call-panel-video", Style: core.Style{FlexGrow: 1},
				OnMouseEnter: func(core.MouseEvent) { o.show() }, OnMouseMove: func(core.MouseEvent) { o.show() },
				OnFocusIn: func() { o.focused.Set(true) }, OnFocusOut: func() { o.focused.Set(false) },
				TouchPassive: true, OnTouchCapture: func(e core.TouchEvent) {
					if e.Phase == core.TouchStart {
						o.show()
					}
				},
				Children: []core.Node{
					core.View{TestID: "call-panel-body", LabelFunc: func() string { return locales.CallReturn(cx) }, OnPress: a.callReturnPress(cx),
						Style: core.Style{FlexGrow: 1, Overflow: core.Hidden}, Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node {
								key := a.callPrimaryStream.Get()
								if key.ID == "" || key.instance != instance {
									return nil
								}
								return a.renderCallStreamSurface(cx, key, floatingPiP, rtc.VideoDemand{Kind: rtc.VideoPresentationPiP, MaxWidth: 480, MaxHeight: 270})
							}),
						},
					},
					a.callPanelToolbar(cx, o, func() { size.Set((size.GetUntracked() + 1) % len(widths)) }, func() { collapsed.Set(true) }, func() { a.presentation.dismissPiP(a.window, instance) }),
				},
			}
		}}},
	}
}

func (a *App) callPanelToolbar(cx *core.Scope, o *callStageOverlay, resize, collapse, hide func()) core.Node {
	fade := presenceMotionSpec{enterDur: kit.MotionQuick, exitDur: kit.MotionQuick}
	return animatedPresence(cx, o.visible.Get, fade, func(cx *core.Scope, animated *core.AnimatedStyle) core.Node {
		button := func(testID string, icon func() *core.SVG, label func() string, action func()) core.View {
			btn := a.adwIconButtonFunc(cx, icon, label, nil, a.callAction(cx, action))
			btn.TestID = testID
			return btn
		}
		instance := a.activeCall.GetUntracked().InstanceID
		bar := core.View{TestID: "call-panel-controls", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			InertFunc: func() bool { return !cx.Present() }, StyleFunc: func() core.Style {
				style := a.floatingToolbarStyle(cx, a.mediaOverlaySurfaceStyle(kit.Pt(cx, 12)))
				style.Direction, style.AlignItems = core.Row, core.AlignCenter
				style.Padding = core.All(kit.Pt(cx, 4))
				style.Animated = animated
				return style
			}, Children: []core.Node{
				a.callMicMenu(cx, a.callMicToggle(cx), func(open bool) { o.menuOpen.Set(open) }),
				a.callCameraButton(cx),
				button("call-panel-size", lucide.Scaling, func() string { return locales.CallPanelSize(cx) }, resize),
				button("call-panel-collapse", lucide.ChevronDown, func() string { return locales.CallPanelCollapse(cx) }, collapse),
				button("call-panel-return", lucide.Maximize2, func() string { return locales.CallReturn(cx) }, func() { a.returnToCall(instance) }),
				button("call-panel-hide", lucide.X, func() string { return locales.CallPanelHide(cx) }, hide),
				a.callLeaveIconButton(cx, "call-panel-leave"),
			},
		}
		o.holdBar(&bar)
		return core.View{PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute, Bottom: core.Pt(kit.Pt(cx, 6)), Left: core.Pt(0), Right: core.Pt(0), AlignItems: core.AlignCenter}, Children: []core.Node{bar}}
	})
}

func (a *App) callPanelPill(cx *core.Scope, expand func()) core.Node {
	name := func() string { return a.activeCall.Get().RoomName }
	room := a.activeCall.GetUntracked().RoomID
	btn := a.adwIconButtonFunc(cx, lucide.ChevronUp, func() string { return locales.CallPanelExpand(cx) }, nil, a.callAction(cx, expand))
	btn.TestID = "call-panel-expand"
	return core.View{TestID: "call-panel-pill", Style: core.Style{FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Padding: kit.EdgesXY(kit.Pt(cx, 8), 0), Background: theme.ColorSidebar}, Children: []core.Node{
		core.View{TestID: "call-panel-return", LabelFunc: func() string { return locales.CallReturn(cx) }, OnPress: a.callReturnPress(cx),
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)}, Children: []core.Node{
				a.adwAvatar(cx, func() id.ContentURIString {
					return readRoom(a, room, func(r *state.Room) id.ContentURIString { return r.AvatarMXC })
				}, func() string { return state.AbbrFor(name()) }, func() int { return state.ColorIndexFor(string(room)) }, kit.Pt(cx, 28), kit.Pt(cx, 14), kit.Pt(cx, 12)),
				core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
					core.Text{ContentFunc: name, MaxLines: 1, Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorText, FontWeight: core.FontWeightMedium}},
					core.Text{ContentFunc: func() string { return a.callStatusText(locales.For(cx)) }, MaxLines: 1, Style: core.Style{FontSize: kit.Pt(cx, 11), Color: theme.ColorTextSecondary, FontVariant: core.FontTabularNums}},
				}},
			},
		}, a.callMicToggle(cx), btn,
	}}
}
