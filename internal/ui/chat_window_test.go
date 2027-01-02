// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix"
	"crychic/internal/secretstore/secretstoretest"
	"crychic/internal/state"
)

const (
	alphaRoom id.RoomID = "!alpha:example.org"
	betaRoom  id.RoomID = "!beta:example.org"
)

func desktopChats(t *testing.T, os core.OS) (*App, *nsgotest.App, *matrix.AccountSession, *matrix.AccountSession) {
	t.Helper()
	a, _, alice, bob := newMultiAccountClient(t, &secretstoretest.Memory{})
	a.SetInitialRoom(alphaRoom)
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.BindAppScope(cx)
		nsgo.SetMainView(cx, a.Root)
		a.InstallTray(cx)
	}, nsgotest.Size(1250, 740), nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Locale: "en-US", ReduceMotion: true}))
	app.NotificationPermission = core.NotificationsGranted
	app.Settle()
	return a, app, alice, bob
}

func openTestChat(t *testing.T, a *App, app *nsgotest.App, room id.RoomID) *ChatPane {
	t.Helper()
	app.Post(func() { a.openChatWindow(room) })
	app.Settle()
	for _, p := range a.panes {
		if p.role == chatWindow && p.selectedRoom.Get() == room && p.ui.activeAccountKey() == a.activeAccountKey() {
			return p
		}
	}
	t.Fatal("detached chat did not mount")
	return nil
}

func TestChatWindowIndependentSurface(t *testing.T) {
	t.Parallel()
	a, app, st, room, msgs := newPaneApp(t)
	main := app.Surface("index:0")
	main.Press(composerEditorSel)
	main.Type(composerEditorSel, "draft")
	if got := a.composer.markdown(); got != "draft" {
		t.Fatalf("main editor: %q", got)
	}
	p := openTestChat(t, a, app, room)
	s := app.Surface("title:General")
	if p.cx == a.cx || p.window == a.window || p.cx.Env() == a.cx.Env() || p.rootModalHost == a.rootModalHost || p.fileDragOver == a.fileDragOver || p.toastText == a.toastText || p.chatView == a.chatView || s.Exists("id:space-rail-container") {
		t.Fatal("detached surface reused main presentation")
	}
	app.SetWindowEnvironment("", func(e *core.Environment) { e.Minimized = true })
	app.SetWindowEnvironment("General", func(e *core.Environment) { e.Dark = true })
	if !a.minimized() || p.minimized() || p.ui.roles().View == a.roles().View {
		t.Fatal("minimized or theme state crossed windows")
	}
	before := a.prefsStore.Get()
	s.Resize(490, 610)
	if after := a.prefsStore.Get(); after.WindowWidth != before.WindowWidth || after.WindowHeight != before.WindowHeight || after.WindowPlaced != before.WindowPlaced {
		t.Fatal("detached resize changed the restore frame")
	}
	app.Post(p.window.Hide)
	app.Settle()
	if openTestChat(t, a, app, room) != p || len(a.windows.Items()) != 2 || !p.visible() {
		t.Fatal("reopening did not restore the existing window")
	}
	s.FocusWindow()
	s.Type(composerEditorSel, " more")
	if p.composer.markdown() != "draft more" || a.composer.markdown() != "" {
		t.Fatal("typing in the detached composer did not take over the draft")
	}
	jumpPane(t, app, &a.ChatPane, 1, msgs[29].EventID)
	if p.chatView.IsFocused() || !p.chatView.IsFollowingBottom() {
		t.Fatal("scroll crossed windows")
	}
	app.Post(func() { nsgo.SetMainView(a.appScope(), nil) })
	app.Settle()
	st.WithTrackedLock(func(st *state.Store) {
		st.UpsertMessageLocked(room, &state.Message{RoomID: room, EventID: "$update", Sender: "@alice:example.org", Body: "still live", Timestamp: time.Unix(200, 0)})
	})
	a.NotifyStateChanged()
	app.Settle()
	if p.cx.Disposed() || !s.Exists("text:still live") {
		t.Fatal("detached view stopped rendering")
	}
	s.Key("mod+f")
	if !p.ui.globalSearchOpen.Get() {
		t.Fatal("search shortcut missed the detached pane")
	}
	s.Key("escape")
	s.Settle()
	if p.ui.globalSearchOpen.Get() || p.selectedRoom.Get() != room {
		t.Fatal("escape did not return to the pinned room")
	}
	app.Settle()
	s.Key("mod+w")
	app.Settle()
	if !p.cx.Disposed() || a.panes[p.paneID] != nil || !p.window.Closed() {
		t.Fatalf("shortcut left a live pane: disposed=%t registered=%t closed=%t", p.cx.Disposed(), a.panes[p.paneID] != nil, p.window.Closed())
	}
}

func TestChatWindowEntryPoints(t *testing.T) {
	t.Parallel()
	for _, os := range []core.OS{core.OSLinux, core.OSMacOS} {
		t.Run(string(os), func(t *testing.T) {
			a, app, _, _ := desktopChats(t, os)
			main := app.Surface("index:0")
			app.Post(a.deselectRoom)
			app.Settle()
			row := "text:Alpha Room"
			main.PressWith(row, core.Modifiers{Control: os == core.OSLinux, Platform: os == core.OSMacOS})
			app.Settle()
			if len(a.panes) != 2 || a.selectedRoom.Get() != "" {
				t.Fatal("modified click changed the main room")
			}
			chat := app.Surface("title:Alpha Room (@alice:example.org)")
			chat.Close()
			main.RightClick(row)
			main.Press("role:menu >> label:Open in new window")
			app.Settle()
			if len(a.panes) != 2 {
				t.Fatal("context action did not open a chat")
			}
			main.Press(row)
			app.Advance(roomOpenHoldMax)
			if a.selectedRoom.Get() != alphaRoom {
				t.Fatal("plain click didn't open the room locally")
			}
			app.Surface("title:Alpha Room (@alice:example.org)").Close()
			main.Press("id:chat-header-more")
			main.Press("role:menu >> label:Open in new window")
			app.Settle()
			if len(a.panes) != 2 || a.selectedRoom.Get() != alphaRoom {
				t.Fatal("header action did not detach the current room")
			}
		})
	}
}

func TestChatWindowAccountLifecycle(t *testing.T) {
	t.Parallel()
	a, app, alice, bob := desktopChats(t, core.OSLinux)
	p := openTestChat(t, a, app, alphaRoom)
	app.Post(func() { a.switchAccount(bob.ID); a.selectRoom(betaRoom) })
	app.Settle()
	q := openTestChat(t, a, app, betaRoom)
	p.composer.setText("Alice draft")
	q.composer.setText("Bob draft")
	if p.session != alice || q.session != bob || p.composer.markdown() != "Alice draft" || a.selectedRoom.Get() != betaRoom {
		t.Fatal("account switch retargeted the detached conversation")
	}
	alice.Store.WithTrackedLock(func(st *state.Store) { st.Account.Verified = false })
	a.onAccountChanged(alice.ID)
	app.Settle()
	if !p.window.Closed() || q.window.Closed() || a.window.Closed() {
		t.Fatal("verification loss closed the wrong windows")
	}
	bob.Store.WithTrackedLock(func(st *state.Store) { delete(st.Rooms, betaRoom) })
	a.onAccountChanged(bob.ID)
	app.Settle()
	if !q.window.Closed() || len(a.panes) != 1 {
		t.Fatal("forgotten room remained open")
	}
}

func TestChatWindowLevel(t *testing.T) {
	t.Parallel()
	a, app, _, room, _ := newPaneApp(t)
	p := openTestChat(t, a, app, room)
	s := app.Surface("title:General")
	app.SetWindowEnvironment("General", func(e *core.Environment) { e.CanSetWindowLevel = false })
	s.Resize(1200, 700)
	if s.Exists("id:chat-header-more") {
		t.Fatal("unsupported level left an empty menu")
	}
	app.SetWindowEnvironment("General", func(e *core.Environment) { e.CanSetWindowLevel = true })
	for _, want := range []desktop.WindowLevel{desktop.WindowLevelFloating, desktop.WindowLevelNormal} {
		s.Press("id:chat-header-more")
		s.Press("role:menu >> label:Keep on top")
		app.Settle()
		if p.floating.Get() != (want == desktop.WindowLevelFloating) {
			t.Fatal("level did not toggle")
		}
		requests := s.Window()
		if len(requests) == 0 || requests[len(requests)-1].Action != nsgotest.WindowSetLevel || requests[len(requests)-1].Level != want {
			t.Fatalf("no window level request for %v", want)
		}
	}
}

func TestChatWindowLogoutAndUploads(t *testing.T) {
	t.Parallel()
	a, app, alice, bob := desktopChats(t, core.OSLinux)
	p := openTestChat(t, a, app, alphaRoom)
	app.Post(func() { a.switchAccount(bob.ID); a.selectRoom(betaRoom) })
	app.Settle()
	q := openTestChat(t, a, app, betaRoom)
	chat := app.Surface("title:Alpha Room (@alice:example.org)")
	chat.Type(composerEditorSel, "retained")
	path := filepath.Join(t.TempDir(), "attachment.txt")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	chat.DropFiles(composerEditorSel, "file://"+path)
	chat.Close()
	app.Settle()
	if !p.window.Closed() || q.window.Closed() || len(q.ui.roomUploadIDs(composerTarget{Room: betaRoom})) != 0 {
		t.Fatal("drop or close crossed accounts")
	}
	app.Post(func() { a.switchAccount(alice.ID) })
	app.Settle()
	waitUntil(t, app, "offline upload retained after close", func() bool {
		_, _, failed := a.roomUploadReadiness(composerTarget{Room: alphaRoom})
		return failed == 1
	})
	if a.composer.markdown() != "retained" {
		t.Fatalf("draft after close: %q", a.composer.markdown())
	}
	p = openTestChat(t, a, app, alphaRoom)
	if _, err := a.accounts.LogoutAccount(t.Context(), alice.ID); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	if !p.window.Closed() || q.window.Closed() || a.activeAccountKey() != bob.ID {
		t.Fatal("logout closed the wrong windows")
	}
}
