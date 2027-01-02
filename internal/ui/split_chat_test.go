// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

func TestSplitChatExplicitOpenAndFocus(t *testing.T) {
	t.Parallel()
	env := core.Environment{Locale: "en-US", OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: true}
	a, _, app, _ := newRoomOpenTestAppWith(t, nsgotest.Environment(env))
	app.Resize(390, 760)
	app.Resize(1280, 760)
	if len(a.panes) != 1 || a.splitPane() != nil {
		t.Fatal("widening opened a second pane")
	}
	app.RightClick("id:room-sidebar-list >> text:Ready")
	app.Find("role:menu >> label:Open in new window")
	app.Press("role:menu >> label:Open in split view")
	app.Settle()
	p := a.splitPane()
	if p == nil || p.selectedRoom.Get() != openTestReady || a.selectedRoom.Get() != openTestOpen || p.WindowController != a.WindowController {
		t.Fatal("menu did not open Ready beside Open")
	}
	check := func(active, other *ChatPane) {
		t.Helper()
		app.Settle()
		reading := func(p *ChatPane) bool {
			return a.readingNotification(mxmodel.Notification{RoomID: p.selectedRoom.Get()})
		}
		if a.activeChat.Get() != active || !active.chatReading() || other.chatReading() || !reading(active) || reading(other) {
			t.Fatalf("want only %s reading; active=%s, reading=%v/%v, suppression=%v/%v", active.paneID, a.activeChat.Get().paneID, active.chatReading(), other.chatReading(), reading(active), reading(other))
		}
	}
	check(p, &a.ChatPane)
	app.Key("mod+f")
	if !p.ui.globalSearchOpen.Get() || a.globalSearchOpen.Get() {
		t.Fatal("search shortcut missed the secondary pane")
	}
	app.Key("escape")
	app.Settle()
	const row = "id:chat-primary >> id:message-row >> nth=0"
	app.MouseDown(row, core.MouseButtonLeft)
	app.MouseUp(row, core.MouseButtonLeft)
	check(&a.ChatPane, p)
	app.Focus("id:chat-secondary >> " + composerEditorTextbox)
	check(p, &a.ChatPane)
	app.Press("id:chat-primary >> " + composerEditorSel)
	app.Resize(390, 760)
	if !a.routeRoom(roomDestination{roomID: openTestReady}) {
		t.Fatal("notification not routed")
	}
	check(p, &a.ChatPane)
	if len(a.panes) != 2 || a.selectedRoom.Get() != openTestOpen || !p.onScreen() || a.onScreen() {
		t.Fatal("router duplicated the folded room")
	}
	app.Resize(1280, 760)
	app.Press("id:chat-secondary >> label:Close split view")
	app.Settle()
	if a.splitPane() != nil || len(a.panes) != 1 || a.activeChat.Get() != &a.ChatPane || !p.ui.rootCx.Disposed() {
		t.Fatal("close retained the secondary or lost main focus")
	}
	app.Press("id:chat-header-more")
	app.Press("role:menu >> label:Open in split view")
	app.Settle()
	p = a.splitPane()
	if p == nil || p.selectedRoom.Get() != openTestOpen || p.chatView == a.chatView || p.composer == a.composer {
		t.Fatal("same-room split shared a pane")
	}
	app.Press("id:chat-primary >> id:chat-header-more")
	app.Press("role:menu >> label:Close split view")
	app.Settle()
	if len(a.panes) != 1 {
		t.Fatal("header did not close split")
	}
}

func TestSplitChatCollapseAndRestore(t *testing.T) {
	t.Parallel()
	a, app, _, room, msgs := newPaneApp(t)
	a.rightPane.Set("members")
	a.openSplitChat(room)
	app.Settle()
	p := a.splitPane()
	if p == nil {
		t.Fatal("missing split")
	}
	left := kit.SpaceRailWidth + minLeftRoomWidth + 2*minChatPaneWidth + 1
	for _, w := range []core.Points{left + minRightSidebarW + 1, left} {
		app.Resize(w, 740)
		if got := app.Find("id:chat-secondary").WindowFrame().Size.Width; got < 320 {
			t.Errorf("width %v left only %v for the second chat", w, got)
		}
	}
	app.Resize(820, 740)
	if !a.isSinglePane() || a.rightSidebarOpen() || !a.dualChat() {
		t.Fatal("sidebars took priority over a chat")
	}
	assertPaneInert(t, app, "id:room-sidebar-list")
	app.Resize(640, 740)
	for _, pane := range []string{"chat-primary", "chat-secondary"} {
		prefix := "id:" + pane + " >> "
		f := app.Find(prefix + "id:chat-header").WindowFrame()
		editor := app.Find(prefix + composerEditorSel).WindowFrame()
		if f.Size.Width != minChatPaneWidth || editor.Size.Width <= 0 || editor.Origin.X < f.Origin.X || editor.Origin.X+editor.Size.Width > f.Origin.X+f.Size.Width {
			t.Fatalf("%s header %+v editor %+v", pane, f, editor)
		}
	}
	app.Type("id:chat-secondary >> "+composerEditorSel, "draft")
	jumpPane(t, app, p, 3, msgs[19].EventID)
	p.ui.openThread(room, msgs[0].EventID)
	app.Settle()
	_, ev, off, ok := p.chatView.TopPosition()
	if !ok {
		t.Fatal("no position")
	}
	timeline := app.Find("id:chat-secondary >> id:chat-timeline-scroll").ID
	thread := app.Find("id:thread-timeline-scroll").ID
	app.Press("id:chat-primary >> id:chat-header-more")
	app.Back()
	app.Resize(639, 740)
	if a.activeChat.Get() != &a.ChatPane || !a.onScreen() || p.onScreen() || app.Exists("id:chat-secondary") {
		t.Fatal("folded away the active primary")
	}
	app.Resize(640, 740)
	if a.splitPane() != p || p.selectedRoom.Get() != room || p.threadRoot.Get() != msgs[0].EventID || p.composer.markdownUntracked() != "draft" {
		t.Fatal("lost room, draft or thread on unfold")
	}
	if app.Find("id:chat-secondary >> id:chat-timeline-scroll").ID != timeline || app.Find("id:thread-timeline-scroll").ID != thread {
		t.Fatal("unfold remounted a timeline")
	}
	if _, got, y, ok := p.chatView.TopPosition(); !ok || got != ev || y != off {
		t.Fatalf("scroll moved from %s/%v to %s/%v", ev, off, got, y)
	}
	p.ui.closeThread()
	app.Settle()
	app.Press("id:chat-secondary >> " + composerEditorSel)
	app.Resize(390, 740)
	if !p.onScreen() || a.onScreen() || !app.Exists("id:chat-secondary") || app.Exists("id:chat-primary") {
		t.Fatal("folded away the active secondary")
	}
	app.Resize(1250, 740)
	if !a.dualChat() || !a.rightSidebarOpen() {
		t.Fatal("did not restore split and sidebar")
	}
}

func TestSplitChatAccountAndRoomCleanup(t *testing.T) {
	t.Parallel()
	t.Run("switch", func(t *testing.T) {
		a, _, _, bob, app := newMultiAccountTestApp(t)
		a.selectRoom(alphaRoom)
		a.openSplitChat(alphaRoom)
		app.Settle()
		p := a.splitPane()
		if p == nil || !a.switchAccount(bob.ID) {
			t.Fatal("split or account switch failed")
		}
		app.Settle()
		if len(a.panes) != 1 || a.splitPane() != nil || !p.ui.rootCx.Disposed() {
			t.Fatal("previous account retained its split")
		}
	})
	for _, reason := range []string{"logout", "removed"} {
		t.Run(reason, func(t *testing.T) {
			a, st, app, _ := newRoomOpenTestApp(t)
			a.openSplitChat(openTestReady)
			app.Settle()
			p := a.splitPane()
			if p == nil {
				t.Fatal("split not open")
			}
			st.WithTrackedLock(func(s *state.Store) {
				if reason == "logout" {
					s.Account.LoggedIn = false
				} else {
					delete(s.Rooms, openTestReady)
				}
			})
			a.NotifyStateChanged()
			app.Settle()
			if len(a.panes) != 1 || a.splitPane() != nil || !p.ui.rootCx.Disposed() {
				t.Fatal("stale split after " + reason)
			}
		})
	}
}
