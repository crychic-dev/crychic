// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/state"
)

func (a *App) detachedChat() bool {
	return a.WindowController != nil && a.role == chatWindow
}

func (a *App) chatSession(room id.RoomID) *matrix.AccountSession {
	if a.quitting || !a.isKnownRoom(room) || !readAccount(a, loggedInAndVerified) || a.sessionEnded() {
		return nil
	}
	sess := a.session
	if a.accounts != nil {
		if sess == nil || a.accounts.Session(sess.ID) != sess {
			return nil
		}
	} else if sess == nil {
		sess = &matrix.AccountSession{ID: a.activeAccountKey(), Store: a.store, Service: a.matrix, Prefs: a.accountPrefsStore}
	}
	return sess
}

func (a *App) openChatWindow(room id.RoomID) {
	sess := a.chatSession(room)
	if sess == nil || !desktop.IsAvailable(a.cx) {
		return
	}
	// The native key deduplicates opens. Each new lifetime still gets a fresh
	// pane ID so a late completion can't target a reopened window.
	a.openWindow(desktop.WindowOptions{
		Key: fmt.Sprintf("chat:%q:%q", sess.ID, room), Title: a.chatWindowTitle(room), Width: 760, Height: 720,
	}, func(cx *core.Scope) core.Node {
		w := a.mountWindow(cx, chatWindow)
		p := a.mountChatPane(cx, w, fmt.Sprintf("chat:%d", w.windowID), sess, room)
		b := p.ui
		b.onSelectSpace = func(space id.RoomID) {
			if main := b.focusMain(sess.ID); main != nil {
				main.navigateSpace(space)
			}
		}
		b.onSelectInvite = func(room id.RoomID) { b.routeRoom(roomDestination{roomID: room, invite: true}) }
		b.floating = core.NewSignal(cx, false)
		cx.Effect(func() { desktop.SetTitle(cx, b.chatWindowTitle(room)) })
		cx.OnKeyWith("mod+w", core.KeyOptions{When: core.KeyAlways}, w.window.Close)
		return b.windowSurface(cx, b.chatWindowContent)
	})
}

func (a *App) chatWindowAccount() string {
	_ = a.accountRev.Get()
	if a.accountCount() > 1 {
		return string(a.ownUserID())
	}
	return ""
}

func (a *App) chatWindowTitle(room id.RoomID) string {
	name := readTimelineRoom(a, room, func(r *state.Room) string { return r.Name })
	if name == "" {
		name = string(room)
	}
	if account := a.chatWindowAccount(); account != "" {
		name += " (" + account + ")"
	}
	return name
}

func (a *App) chatWindowContent(cx *core.Scope) core.Node {
	return core.Group{
		a.workspaceView(cx),
		a.accountDialogs(cx),
		a.rootModalHost.Node(cx),
		a.toastOverlay(cx),
	}
}

func (a *App) pressRoomRow(cx *core.Scope, e core.PressEvent, room id.RoomID) {
	mod := e.Modifiers.Control
	if cx.Env().OS() == core.OSMacOS {
		mod = e.Modifiers.Platform
	}
	if mod && desktop.IsAvailable(cx) {
		a.openChatWindow(room)
		return
	}
	a.openRoomHere(room)
}

func (a *App) windowMenuAvailable(cx *core.Scope) bool {
	if a.detachedChat() {
		return desktop.CanSetWindowLevel(cx)
	}
	return desktop.IsAvailable(cx) && a.selectedRoom.Get() != "" && !a.isSelectedRoomPreview()
}

func (a *App) roomWindowMenuItem(cx *core.Scope, room func() id.RoomID) core.Node {
	if !desktop.IsAvailable(cx) {
		return nil
	}
	if !a.detachedChat() {
		return a.adwContextMenuItemFunc(lucide.ExternalLink, func() string { return locales.RoomOpenWindow(cx) }, func() { a.openChatWindow(room()) })
	}
	if !desktop.CanSetWindowLevel(cx) {
		return nil
	}
	return a.adwContextMenuCheckedItemFunc(core.RoleMenuItemCheckbox, lucide.Pin, func() string { return locales.RoomKeepOnTop(cx) }, a.floating.Get, func() {
		on := !a.floating.GetUntracked()
		level := desktop.WindowLevelNormal
		if on {
			level = desktop.WindowLevelFloating
		}
		desktop.SetWindowLevel(cx, level)
		a.floating.Set(on)
	})
}
