// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
)

func (a *App) stopSharing() {
	a.presentation.media.StopVideo(a.activeCall.GetUntracked().InstanceID, state.CallStreamScreen)
}

func (p *CallPresentationCoordinator) closeShare() {
	if w := p.share; w != nil {
		p.share = nil
		w.Close()
	}
}

func (p *CallPresentationCoordinator) hideShare(w *desktop.Window, instance uint64) {
	if p.share != w || !p.app.currentCall(instance) {
		return
	}
	p.shareHidden = true
	p.closeShare()
	if !p.app.tray.Visible() && !p.detachedVisible() && (!p.app.visible() || p.minimized.GetUntracked()) {
		p.app.returnToCall(instance)
	}
}

func (p *CallPresentationCoordinator) sharePlacementFailed(w *desktop.Window, instance uint64) {
	if p.share != w || !p.app.currentCall(instance) {
		return
	}
	p.closeShare()
	p.openShareControls(instance, false)
}

func (p *CallPresentationCoordinator) openShareControls(instance uint64, docked bool) {
	a := p.app
	a.runOnApp(func(appCx *core.Scope) {
		content := func(cx *core.Scope) core.Node {
			role := secondaryWindow
			if docked {
				role = panelWindow
			}
			return a.mountCallSurface(cx, role).shareControls(cx, instance, docked)
		}
		var w *desktop.Window
		if docked {
			w = a.openPanel(desktop.PanelOptions{
				Dock:  desktop.PanelDock{Edge: core.PlaceTop, Margin: 12},
				Width: 960, Height: 144, FitContent: true,
				Transparent: true, NoActivate: true, ExcludeFromCapture: true,
			}, content)
			if w == nil {
				p.openShareControls(instance, false)
				return
			}
		} else {
			w = a.openWindow(desktop.WindowOptions{Title: locales.CallScreenShareStart(appCx), Width: 380, Height: 60, ExcludeFromCapture: true}, content)
			if w == nil {
				if !a.tray.Visible() && !p.detachedVisible() && (!a.visible() || p.minimized.GetUntracked()) {
					a.focusMain("")
				}
				return
			}
		}
		p.share = w
		w.OnClose(appCx, func() { p.hideShare(w, instance) })
		if docked {
			w.OnPlacementError(appCx, func(error) { p.sharePlacementFailed(w, instance) })
			w.Show()
		}
	})
}

func (a *App) shareControls(cx *core.Scope, instance uint64, docked bool) core.Node {
	if !docked {
		cx.Effect(func() { a.window.SetFrame(desktop.WindowFrame{Width: uiPt(cx, 380), Height: uiPt(cx, 60)}) })
	}
	hide := a.adwIconButtonFunc(cx, lucide.X, func() string { return locales.CallHideShareBar(cx) }, nil, a.callAction(cx, func() { a.presentation.hideShare(a.window, instance) }))
	hide.TestID = "share-controls-hide"
	stopSharing := a.callAction(cx, a.stopSharing)
	label := func() string { return locales.CallScreenShareStop(cx) }
	stop := base.Button{TestID: "share-controls-stop", LabelFunc: label, OnPress: func(core.PressEvent) { stopSharing() }, StyleFunc: func() core.Style {
		p := a.roles()
		return core.Style{CornerRadius: uiPt(cx, 8), Padding: edgesXY(uiPt(cx, 10), uiPt(cx, 8)), Background: p.Fill, Color: p.Text, Cursor: core.CursorPointer, FlexShrink: core.NoShrink,
			Hover: &core.Style{Background: p.Danger, Color: p.OnAccent}, Active: &core.Style{Background: p.Active.Over(p.Danger), Color: p.OnAccent}, Transition: motionTransitionMedia(core.TransitionBackground)}
	}, Children: []core.Node{core.Text{ContentFunc: label, MaxLines: 1, Style: core.Style{FontSize: uiPt(cx, 13), FontWeight: core.FontWeightSemibold}}}}
	return core.View{TestID: "share-controls", StyleFunc: func() core.Style {
		st := core.Style{Background: theme.ColorView, FlexGrow: 1}
		if docked {
			st = a.floatingToolbarStyle(cx, a.mediaOverlaySurfaceStyle(uiPt(cx, 14)))
		}
		st.Direction, st.AlignItems, st.JustifyContent = core.Row, core.AlignCenter, core.JustifyCenter
		st.Gap, st.Padding = uiPt(cx, 6), core.All(uiPt(cx, 6))
		return st
	}, Children: []core.Node{
		core.View{TestID: "share-controls-return", LabelFunc: func() string { return locales.CallReturn(cx) }, Tooltip: a.tooltipFunc(func() string { return locales.CallReturn(cx) }), OnPress: a.callReturnPress(cx),
			Style: core.Style{Direction: core.Row, MinWidth: core.Pt(0), AlignItems: core.AlignCenter, Gap: uiPt(cx, 6), Padding: edgesXY(uiPt(cx, 8), uiPt(cx, 6)), CornerRadius: uiPt(cx, 8), Cursor: core.CursorPointer, Hover: &core.Style{Background: theme.ColorHover}}, Children: []core.Node{
				core.Icon{SVG: lucide.ScreenShare(), Style: core.Style{FontSize: uiPt(cx, 16), Color: theme.ColorText}},
				core.Text{ContentFunc: func() string {
					if a.activeCall.Get().ScreenPending {
						return locales.CallSharePending(cx)
					}
					return locales.CallSharing(cx)
				}, MaxLines: 1, Style: core.Style{FontSize: uiPt(cx, 13), FontWeight: core.FontWeightMedium, Color: theme.ColorText}},
			},
		}, a.callMicToggle(cx), stop, hide,
	}}
}
