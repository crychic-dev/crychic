// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/rs/zerolog"

	"crychic/internal/config"
	"crychic/internal/config/configtest"
	"crychic/internal/matrix"
	"crychic/internal/secretstore/secretstoretest"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

func TestAppCoreSurvivesDirectRootRemounts(t *testing.T) {
	t.Parallel()
	dirs := config.Dirs{Config: t.TempDir(), Data: t.TempDir(), Cache: t.TempDir(), Logs: t.TempDir()}
	prefs := configtest.PrefsStore(t, dirs.Config, config.DefaultPreferences())
	mgr := matrix.NewAccountManager(dirs, prefs, zerolog.Nop(), &secretstoretest.Memory{})
	t.Cleanup(mgr.FlushAndStop)
	if err := mgr.LoadLocal(t.Context()); err != nil {
		t.Fatal(err)
	}
	sess, err := mgr.BeginAddAccount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp(dirs, prefs, sess.Store)
	var mounted *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mounted = core.NewSignal(cx, true)
		return core.Show{When: mounted.Get, Then: a.Root}
	}, nsgotest.Size(960, 720))
	app.Post(func() { a.BindAccountManager(mgr.Backend()) })
	app.Settle()
	owner, calls, active, uploads, updates := a.appScope(), a.calls, a.activeCall, a.uploads, a.update.offer
	for range 2 {
		content := a.cx
		app.Post(func() { mounted.Set(false) })
		app.Settle()
		if !content.Disposed() || owner.Disposed() || a.appContext.Err() != nil || a.chatRootScope() != nil {
			t.Fatal("unmount must dispose only the window content")
		}
		if modalHostKey.Use(owner) != nil || activeModalHostKey.Use(owner) != nil || kit.EnvFor(owner).Scale != nil {
			t.Fatal("unmount left window presentation on the app surface")
		}
		app.Post(func() { mounted.Set(true) })
		app.Settle()
		if a.cx == content || a.appScope() != owner || a.calls != calls || a.activeCall != active || a.uploads != uploads || a.update.offer != updates {
			t.Fatal("remount did not reuse app-owned services")
		}
	}
	app.Post(func() { mounted.Set(false) })
	app.Settle()
	// One manager change and one entry write must each reach the app once,
	// even while no window is mounted.
	accountRev, notifyRev := a.accountRev.GetUntracked(), a.roomNotifyRev.GetUntracked()
	sess.Store.WithLock(func(st *state.Store) {
		st.Account = state.AccountState{Initialized: true, LoggedIn: true, Verified: true, UserID: "@alice:example.org"}
	})
	if _, err := mgr.CommitPendingAccount(); err != nil {
		t.Fatal(err)
	}
	sess.Prefs.SetRoomNotifyOverride("!room:example.org", config.RoomNotifyOff)
	app.Settle()
	if got := a.accountRev.GetUntracked() - accountRev; got != 1 {
		t.Fatalf("account changes = %d, want 1", got)
	}
	if got := a.roomNotifyRev.GetUntracked() - notifyRev; got != 1 {
		t.Fatalf("account preference notifications = %d, want 1", got)
	}
}

func TestWindowControllerSurvivesMainViewReplacement(t *testing.T) {
	t.Parallel()
	prefs := config.DefaultPreferences()
	prefs.Appearance = config.AppearanceSystem
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), state.NewStore())
	var owner *core.Scope
	var other *WindowController
	var panel *desktop.Window
	var presses, stops int
	t.Cleanup(func() {
		if stops != 1 || a.appContext.Err() == nil {
			t.Error("app shutdown must stop playback and cancel uploads")
		}
	})
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		owner = cx
		a.BindAppScope(cx)
		nsgo.SetMainView(cx, a.Root)
	}, nsgotest.Size(1080, 720), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	main, calls := a.cx, a.calls
	if owner != a.callScope(main) || owner == main {
		t.Fatal("call media must belong to the app scope")
	}
	main.Post(func() {
		main.Effect(func() {
			a.voicePlayback().cancel = func() { stops++ }
			panel = a.openPanel(desktop.PanelOptions{}, func(*core.Scope) core.Node { return nil })
			a.openWindow(desktop.WindowOptions{Title: "Other", Width: 412, Height: 840}, func(cx *core.Scope) core.Node {
				other = a.mountWindow(cx, secondaryWindow)
				return core.View{
					TestID:    "other",
					OnPress:   func(core.PressEvent) { presses++ },
					StyleFunc: func() core.Style { return core.Style{Height: core.Pt(kit.Pt(cx, 100)), Background: kit.Roles(cx).View} },
					Children:  []core.Node{core.Text{ContentFunc: func() string { return a.activeCall.Get().RoomName }}},
				}
			})
		})
	})
	app.Settle()
	surface := app.Surface("title:Other")
	app.SetWindowEnvironment("Other", func(e *core.Environment) {
		e.OS, e.Idiom, e.Dark = core.OSIOS, core.IdiomPhone, true
	})
	surface.FocusWindow()
	if other.window == nil || !other.visible() || !other.focused() || other.minimized() {
		t.Fatal("secondary window did not report its surface state")
	}
	if other.windowID == a.windowID || other.rootModalHost == a.rootModalHost || other.toastText == a.toastText || other.fileDragOver == a.fileDragOver {
		t.Fatal("secondary window did not get its own presentation host")
	}
	roles := other.env.Roles()
	if roles == a.env.Roles() || kit.Scale(main) == kit.Scale(other.cx) {
		t.Fatal("windows shared theme or scale despite different environments")
	}
	owner.Post(func() { nsgo.SetMainView(owner, nil) })
	app.Settle()
	if !main.Disposed() || other.cx.Disposed() || panel == nil || panel.Closed() {
		t.Fatal("secondary surfaces followed the initiating effect's lifetime")
	}
	a.postToApp(func(*core.Scope) {
		a.activeCall.Set(state.ActiveCall{RoomID: "!call:example.org", Phase: state.CallConnected, RoomName: "Standup"})
	})
	app.Settle()
	if stops != 0 || !surface.Exists("text:Standup") {
		t.Fatal("playback and call updates must outlive the initiating window")
	}
	a.postToApp(func(cx *core.Scope) { nsgo.SetMainView(cx, a.Root) })
	app.Settle()
	if a.cx == main || other.env.Roles() != roles || !near(surface.Find("id:other").Frame.Size.Height, 110) || !surface.Exists("text:Standup") {
		t.Fatal("replacement lost the secondary environment or call subscription")
	}
	surface.Press("id:other")
	if presses != 1 {
		t.Fatalf("presses = %d, want 1", presses)
	}
	surface.Close()
	app.Settle()
	if !other.cx.Disposed() || !other.window.Closed() || len(a.windows.Items()) != 1 {
		t.Fatal("closing the secondary must dispose and unregister its content")
	}
	if owner.Disposed() || a.cx.Disposed() || a.calls != calls || !a.activeCall.GetUntracked().Active() {
		t.Fatal("closing the secondary must leave the main window and active call intact")
	}
}
