// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTrayRestoresMainWindow(t *testing.T) {
	t.Parallel()
	_, app := startTrayApp(t, core.NotificationsGranted)
	main := app.Surface("index:0")
	seen := len(app.Window)
	wantAction := func(want nsgotest.WindowAction) {
		t.Helper()
		app.Settle()
		requests := app.Window[seen:]
		if len(requests) == 0 || requests[len(requests)-1].Action != want {
			t.Fatalf("main window requests = %+v, want %s", requests, want)
		}
		seen = len(app.Window)
	}

	if main.Close() {
		t.Fatal("closing with a visible tray destroyed the main window")
	}
	wantAction(nsgotest.WindowHide)
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	wantAction(nsgotest.WindowOrderFront)
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	wantAction(nsgotest.WindowOrderFront)
	app.ClickTrayIndex(0, core.MouseButtonRight)
	app.ChoosePopup("Show Crychic")
	wantAction(nsgotest.WindowOrderFront)

	app.SetEnvironment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleBackground})
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	wantAction(nsgotest.WindowOrderFront)
}

func TestTrayUnavailableAllowsMainWindowClose(t *testing.T) {
	t.Parallel()
	a, app := startTrayApp(t, core.NotificationsGranted)
	var requests int
	app.Post(func() { desktop.OnQuitRequest(a.appScope(), func(*desktop.QuitRequest) { requests++ }) })
	app.Settle()
	app.SetTrayVisible("index:0", false)
	if !app.Surface("index:0").Close() {
		t.Fatal("closing without a tray left the app running with no way to restore it")
	}
	app.Settle()
	if requests != 1 || app.Quits != 1 {
		t.Fatalf("last close: %d quit requests, %d quits", requests, app.Quits)
	}
}
