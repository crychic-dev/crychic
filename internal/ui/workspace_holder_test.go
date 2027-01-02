// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

func TestWorkspaceKeepsConversationAcrossPaneChanges(t *testing.T) {
	t.Parallel()
	a, app, _, rid, _ := newJumpBackTestApp(t, 24, 600, 720, nil)
	a.selectRoom(rid)
	app.Advance(kit.MotionNav)
	app.Settle()

	const draft = "unsent draft"
	app.Type(composerEditorSel, draft)
	app.Settle()
	timeline := app.Find("id:chat-timeline-scroll").ID
	editor := app.Find(composerEditorTextbox).ID
	check := func(single bool) {
		t.Helper()
		if a.isSinglePane() != single || a.selectedRoom.GetUntracked() != rid {
			t.Fatalf("mode = %v, room = %q, want single pane = %v, room = %q", a.layoutMode(), a.selectedRoom.GetUntracked(), single, rid)
		}
		if got := app.Find("id:chat-timeline-scroll").ID; got != timeline {
			t.Fatalf("timeline remounted: %v -> %v", timeline, got)
		}
		if box := app.Find(composerEditorTextbox); box.ID != editor || !box.Focused {
			t.Fatalf("composer ID = %v, want %v; focused = %v", box.ID, editor, box.Focused)
		}
		if got := a.composer.markdownUntracked(); got != draft {
			t.Fatalf("draft = %q, want %q", got, draft)
		}
	}
	check(true)
	app.Resize(900, 720)
	app.Settle()
	check(false)
	app.Resize(600, 720)
	app.Settle()
	check(true)
}

func TestWorkspaceTabletPanes(t *testing.T) {
	t.Parallel()
	for _, os := range []core.OS{core.OSAndroid, core.OSIOS} {
		t.Run(string(os), func(t *testing.T) {

			const room = "!lobby:example.org"
			env := core.Environment{OS: os, Idiom: core.IdiomTablet, Locale: "en-US"}
			a, app := newMobileFullScreenTestApp(t, env, 820, 1180, func(s *state.Store) {
				s.Account.UserID = "@alice:example.org"
				s.Rooms[room] = &state.Room{ID: room, Name: "Lobby"}
			})
			const row = "id:room-sidebar-list >> text:Lobby"
			app.Press(row)
			app.Settle()
			app.Type(composerEditorSel, "unsent draft")
			app.Settle()
			checkSplit := func(want layoutMode) {
				t.Helper()
				list := app.Find("id:room-sidebar-list").WindowFrame()
				chat := app.Find("id:chat-timeline-scroll").WindowFrame()
				if a.layoutMode() != want || list.Size.Width <= 0 || chat.Size.Width <= 0 || list.Origin.X+list.Size.Width > chat.Origin.X {
					t.Fatalf("mode = %v, list = %+v, chat = %+v, want side by side in %v", a.layoutMode(), list, chat, want)
				}
				if a.listSelectedRoom() != room || a.composer.markdownUntracked() != "unsent draft" {
					t.Fatal("split view lost the selected room or draft")
				}
			}
			checkSplit(layoutHalf)
			app.Resize(1180, 820)
			app.Settle()
			checkSplit(layoutFull)
			app.Resize(820, 1180)
			app.Settle()
			checkSplit(layoutHalf)

			a.setInterfaceScale(125)
			app.Settle()
			assertPaneInert(t, app, "id:room-sidebar-list")
			if !a.isSinglePane() || !app.Exists(composerEditorTextbox) {
				t.Fatalf("after scaling: mode = %v, pane = %v, want chat alone", a.layoutMode(), a.activePane.Get())
			}
			app.Press("label:Back to rooms")
			app.Advance(kit.MotionNav)
			app.Settle()
			if a.listSelectedRoom() != "" || a.activePane.Get() != paneRooms {
				t.Fatal("back did not clear the room selection")
			}
			app.Press(row)
			app.Advance(kit.MotionNav)
			app.Settle()
			if !app.Exists(composerEditorTextbox) || a.composer.markdownUntracked() != "unsent draft" {
				t.Fatal("reopening the room did not restore the draft")
			}
			a.setInterfaceScale(100)
			app.Settle()
			checkSplit(layoutHalf)
		})
	}
}

func TestWorkspaceFoldIntoConversation(t *testing.T) {
	t.Parallel()
	const room, invite = "!lobby:example.org", "!invite:example.org"
	a, app := newMobileFullScreenTestApp(t, mobileTestEnv(), 884, 720, func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Rooms[room] = &state.Room{ID: room, Name: "Lobby"}
		s.Invites[invite] = state.Invite{RoomID: invite, Name: "Club"}
	})
	app.Press("id:room-sidebar-list >> text:Lobby")
	app.Settle()
	app.Type(composerEditorSel, "draft")
	app.Settle()
	app.Resize(390, 844)
	app.Settle()
	assertPaneInert(t, app, "id:room-sidebar-list")
	if !app.Exists(composerEditorTextbox) || a.composer.markdownUntracked() != "draft" {
		t.Fatalf("folded into %v, editor = %v, draft = %q", a.activePane.Get(), app.Exists(composerEditorTextbox), a.composer.markdownUntracked())
	}
	app.Back()
	app.Settle()
	if a.activePane.Get() != paneRooms || a.canHandleBack(a.rootCx) {
		t.Fatal("back did not return to the room list")
	}
	app.Resize(884, 720)
	app.Settle()
	a.selectInvite(invite)
	app.Settle()
	app.Resize(390, 844)
	app.Settle()
	assertPaneInert(t, app, "id:room-sidebar-list")
	app.Find("id:invite-title")
}

func TestWorkspaceDisposesConversationOnAccountSwitch(t *testing.T) {
	t.Parallel()
	a, _, _, bob, app := newMultiAccountTestApp(t)
	before := a.chatView.bindCx
	if before == nil || before.Disposed() {
		t.Fatal("first account has no live chat scope")
	}
	if !a.switchAccount(bob.ID) {
		t.Fatal("account switch failed")
	}
	app.Settle()
	if !before.Disposed() {
		t.Fatal("previous account's chat scope is still live")
	}
	if after := a.chatView.bindCx; after == nil || after.Disposed() {
		t.Fatal("new account has no live chat scope")
	}
}
