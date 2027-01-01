// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/ui/kit"
)

// A call surface reads the call account without mounting a conversation,
// publishing read receipts or taking ownership of the room's draft.
func (a *App) mountCallSurface(cx *core.Scope, role windowRole) *App {
	st := a.activeCall.GetUntracked()
	b := &App{AppCore: a.AppCore, appPrefs: a.appPrefs, prefsStore: a.prefsStore, schemes: a.schemes,
		rootCx: cx, accountRev: a.accountRev, accountWorkspace: newAccountWorkspace(),
		ChatPane: ChatPane{WindowController: a.mountWindow(cx, role), activeAccountID: core.NewSignal(cx, st.AccountKey),
			rev: a.accountRev, mediaRetryGen: a.mediaRetryGen},
	}
	b.ui = b
	if a.accounts != nil {
		if session := a.accounts.Session(st.AccountKey); session != nil {
			b.session, b.store, b.matrix = session, session.Store, session.Service
		}
	} else {
		b.store, b.matrix = a.store, a.matrix
		b.callsRev, b.accountStateRev = a.callsRev, a.accountStateRev
	}
	b.rawWidth = core.NewMemo(cx, func() float32 { return float32(cx.Env().Window().Width) })
	return b
}

func (p *CallPresentationCoordinator) detach(instance uint64) {
	a := p.app
	if !a.currentCall(instance) || !desktop.IsAvailable(a.appScope()) {
		return
	}
	if w := p.detached.GetUntracked(); w != nil {
		w.Focus()
		return
	}
	a.runOnApp(func(appCx *core.Scope) {
		w := a.openWindow(desktop.WindowOptions{Title: a.activeCall.GetUntracked().RoomName, Width: 900, Height: 600}, func(cx *core.Scope) core.Node {
			b := a.mountCallSurface(cx, callWindow)
			b.modalHost = b.rootModalHost
			b.floating = core.NewSignal(cx, false)
			cx.OnKeyWith("mod+w", core.KeyOptions{When: core.KeyAlways}, b.callAction(cx, b.window.Close))
			cx.Effect(func() { desktop.SetTitle(cx, b.activeCall.Get().RoomName) })
			return core.View{TestID: "call-window", Style: core.Style{FlexGrow: 1}, Children: []core.Node{
				b.roomCallStage(cx), b.rootModalHost.Node(cx), b.toastOverlay(cx),
			}}
		})
		if w == nil {
			return
		}
		p.detached.Set(w)
		w.OnClose(appCx, func() {
			if p.detached.GetUntracked() == w {
				p.detached.Set(nil)
				if a.currentCall(instance) {
					a.callStage.Set(callStageCollapsed)
				}
			}
		})
	})
}

func (a *App) callWindowButtons(cx *core.Scope) core.Node {
	if !desktop.IsAvailable(cx) {
		return nil
	}
	instance := a.activeCall.GetUntracked().InstanceID
	if a.role != callWindow {
		btn := kit.IconButton(cx, lucide.ExternalLink, func() string { return locales.CallDetach(cx) }, nil,
			a.callAction(cx, func() { a.presentation.detach(instance) }))
		btn.TestID = "call-stage-detach"
		return btn
	}
	var keep core.Node
	if desktop.CanSetWindowLevel(cx) {
		btn := kit.IconButton(cx, lucide.Pin, func() string { return locales.RoomKeepOnTop(cx) }, a.floating.Get, a.callAction(cx, func() {
			on := !a.floating.GetUntracked()
			level := desktop.WindowLevelNormal
			if on {
				level = desktop.WindowLevelFloating
			}
			desktop.SetWindowLevel(cx, level)
			a.floating.Set(on)
		}))
		btn.TestID = "call-window-keep-on-top"
		keep = btn
	}
	dock := kit.IconButton(cx, lucide.PanelBottomClose, func() string { return locales.CallDock(cx) }, nil, a.callAction(cx, func() {
		if a.routeCallRoom(instance) {
			a.presentation.detached.Set(nil)
			a.window.Close()
		}
	}))
	dock.TestID = "call-window-dock"
	return core.Group{keep, dock}
}
