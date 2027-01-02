// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func TestWindowRegistryLastClose(t *testing.T) {
	t.Parallel()
	for _, tray := range []bool{false, true} {
		a, app, _, _ := desktopChats(t, core.OSMacOS)
		app.SetTrayVisible("index:0", tray)
		p := openTestChat(t, a, app, alphaRoom)
		var panel *desktop.Window
		app.Post(func() {
			panel = a.openPanel(desktop.PanelOptions{Width: 200, Height: 180}, func(*core.Scope) core.Node { return nil })
		})
		app.Settle()
		if app.Surface("index:0").Close() {
			t.Fatal("main window was destroyed")
		}
		app.Settle()
		if a.visible() || !p.visible() || !a.dockVisible || panel == nil || len(a.panels) != 1 || app.Quits != 0 {
			t.Fatal("main close hid the detached chat")
		}
		chat := app.Surface("title:Alpha Room (@alice:example.org)")
		chat.Type(composerEditorSel, "still open")
		if p.composer.markdown() != "still open" {
			t.Fatal("chat stopped accepting input with main hidden")
		}
		chat.Close()
		app.Settle()
		if !tray {
			if !a.quitting || app.Quits != 1 || !panel.Closed() {
				t.Fatal("last ordinary window did not quit")
			}
			continue
		}
		if a.dockVisible || a.quitting || app.Quits != 0 || panel.Closed() {
			t.Fatal("closing to tray did not leave only the utility panel")
		}
		app.ClickTrayIndex(0, core.MouseButtonLeft)
		if !a.visible() || !a.dockVisible {
			t.Fatal("tray did not restore main")
		}
	}
}

func TestWindowRegistryQuit(t *testing.T) {
	t.Parallel()
	a, app, _, bob := desktopChats(t, core.OSLinux)
	p := openTestChat(t, a, app, alphaRoom)
	app.Post(func() { a.switchAccount(bob.ID) })
	app.Settle()
	q := openTestChat(t, a, app, betaRoom)
	app.RequestQuit(false)
	app.Settle()
	if !a.quitting || app.Quits != 1 || !a.window.Closed() || !p.window.Closed() || !q.window.Closed() || len(a.panes) != 0 || len(a.windows.Items()) != 0 {
		t.Fatalf("quit left windows: quits=%d panes=%d", app.Quits, len(a.panes))
	}
	app.Post(func() { a.openChatWindow(betaRoom) })
	app.Settle()
	if len(a.panes) != 0 {
		t.Fatal("accepted a window after quit")
	}
}
