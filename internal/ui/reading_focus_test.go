// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"crychic/internal/connstate"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestReadingFocusSecondary(t *testing.T) {
	t.Parallel()
	a, app, st, room, msgs := newPaneApp(t)
	a.deselectRoom()
	b := mountSibling(t, a, app, nil, room)
	n := mxmodel.Notification{RoomID: room, RoomName: "General", Sender: "Bob"}
	check := func(want bool) {
		t.Helper()
		app.Settle()
		if a.readingNotification(n) != want {
			t.Fatalf("suppression for %+v = %v; focused=%v visible=%v minimized=%v active=%v onScreen=%v bottom=%v", n, !want, b.ui.focused(), b.ui.visible(), b.ui.minimized(), b.readingWindow(), b.onScreen(), b.chatView.IsFollowingBottom())
		}
	}
	check(true)
	serviceFor(b.ui).ConnAPI = endedConn{}
	check(false)
	serviceFor(b.ui).ConnAPI = nil
	st.WithTrackedLock(func(s *state.Store) {
		s.Account.SyncStatus = state.SyncFailed
		s.Account.SyncFailure = connstate.Failure{State: connstate.AccountError, Problem: connstate.ProblemAccountLocked}
	})
	check(false)
	st.WithTrackedLock(func(s *state.Store) {
		s.Account.SyncStatus = state.SyncOK
		s.Account.SyncFailure = connstate.Failure{}
	})
	check(true)
	a.postToApp(func(*core.Scope) {
		a.openWindow(desktop.WindowOptions{Title: "Other"}, func(*core.Scope) core.Node { return core.View{} })
	})
	app.Settle()
	other := app.Surface("title:Other")
	other.FocusWindow()
	check(false)
	if b.focused() || !b.visible() || b.minimized() {
		t.Fatal("expected visible, unfocused sibling")
	}
	other.Close()
	app.Surface("title:Sibling").FocusWindow()
	check(true)
	n.IsInvite = true
	n.RoomID = "!invite:example.org"
	st.WithTrackedLock(func(s *state.Store) { s.Invites[n.RoomID] = state.Invite{RoomID: n.RoomID, Name: "Book Club"} })
	check(false)
	b.ui.selectInvite(n.RoomID)
	check(true)
	n.IsInvite = false
	n.RoomID = room
	check(false)
	b.ui.closeInvitePreview()
	app.SetWindowEnvironment("Sibling", func(e *core.Environment) { e.Lifecycle = core.LifecycleBackground })
	check(false)
	app.SetWindowEnvironment("Sibling", func(e *core.Environment) { e.Lifecycle = core.LifecycleActive; e.Minimized = true })
	check(false)
	app.SetWindowEnvironment("Sibling", func(e *core.Environment) { e.Minimized = false })
	app.Surface("title:Sibling").FocusWindow()
	check(true)
	b.ui.activeChat.Set(nil)
	check(false)
	b.activate()
	b.ui.openThread(room, msgs[0].EventID)
	app.Settle()
	n.ThreadRoot = msgs[0].EventID
	check(true)
	b.threadNearBottom.Set(false)
	check(false)
	b.threadNearBottom.Set(true)
	n.ThreadRoot = msgs[1].EventID
	check(false)
	n.ThreadRoot = ""
	b.ui.closeThread()
	jumpPane(t, app, b, 4, msgs[20].EventID)
	check(false)
}
