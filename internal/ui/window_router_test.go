// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestWindowRouterNotification(t *testing.T) {
	t.Parallel()
	a, app, alice, bob := desktopChats(t, core.OSLinux)
	p := openTestChat(t, a, app, alphaRoom)
	bob.Store.WithTrackedLock(func(st *state.Store) {
		st.Rooms[alphaRoom] = &state.Room{ID: alphaRoom, Name: "Alpha Room"}
	})
	app.Post(func() { a.switchAccount(bob.ID); a.selectRoom(betaRoom) })
	app.Settle()
	other := openTestChat(t, a, app, alphaRoom)
	app.Post(func() { p.window.Hide(); other.window.Hide(); a.window.Hide() })
	app.Settle()
	n := mxmodel.Notification{AccountID: alice.ID, RoomID: alphaRoom, RoomName: "Alpha Room", Messages: notificationTextMessages("Other", "Ping")}
	a.OnAccountNotification(n)
	app.Settle()
	chat := app.Surface("title:Alpha Room (@alice:example.org)")
	before := len(chat.Window())
	app.PressNotification(notificationIDOf(n))
	app.Settle()
	if requests := chat.Window()[before:]; len(requests) == 0 || requests[len(requests)-1].Action != nsgotest.WindowOrderFront {
		t.Fatal("notification did not bring chat forward")
	}
	if !p.visible() || other.visible() || a.visible() || a.activeAccountKey() != bob.ID || a.selectedRoom.Get() != betaRoom {
		t.Fatal("notification press hijacked main")
	}
	app.Post(func() { p.window.Close() })
	app.Settle()
	a.OnAccountNotification(n)
	app.Settle()
	app.PressNotification(notificationIDOf(n))
	app.Advance(roomOpenHoldMax)
	app.Settle()
	if !a.visible() || other.visible() || a.activeAccountKey() != alice.ID || a.selectedRoom.Get() != alphaRoom {
		t.Fatal("press did not restore main on the requested account")
	}
}

func TestWindowRouterExistingPane(t *testing.T) {
	t.Parallel()
	a, app, _, room, msgs := newPaneApp(t)
	if a.destinationPane(roomDestination{roomID: room}) != a {
		t.Fatal("visible main pane was not matched")
	}
	p := openTestChat(t, a, app, room)
	app.Post(func() { a.openGlobalSearchFor(a.cx, room, paletteTarget{event: msgs[4].EventID}, nil) })
	app.Settle()
	if !p.chatView.CanJumpBack() || a.chatView.CanJumpBack() {
		t.Fatal("search jump landed in the wrong timeline")
	}
	app.Post(func() { a.routeRoom(roomDestination{roomID: room, threadRoot: msgs[2].EventID}) })
	app.Settle()
	if p.threadRoot.Get() != msgs[2].EventID || a.threadRoot.Get() != "" {
		t.Fatal("thread opened in the wrong pane")
	}
}
