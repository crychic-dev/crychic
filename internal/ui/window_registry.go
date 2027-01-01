// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Only ordinary windows join windows. Panels never keep the app or Dock alive.
type windowRegistry struct {
	nextWindowID uint64
	windows      *core.Collection[uint64, *WindowController]
	panels       map[*desktop.Window]struct{}
	dockVisible  bool
	mainUI       *App
	tray         *desktop.Tray
	quitting     bool
}

func (a *App) initWindowRegistry(cx *core.Scope) {
	a.windows = core.NewCollection(cx, func(w *WindowController) uint64 { return w.windowID }, nil)
	a.panels = make(map[*desktop.Window]struct{})
}

func (a *App) bindDesktopLifecycle(cx *core.Scope, main *desktop.Window) {
	desktop.SetShutdownMode(cx, desktop.ShutdownOnExplicit)
	desktop.OnReopen(cx, main.Focus)
	desktop.OnQuitRequest(cx, func(q *desktop.QuitRequest) {
		if q.Canceled() {
			return
		}
		a.beginQuit()
		main.Close()
	})
	main.OnClosing(cx, func(c *desktop.WindowClosing) {
		if a.quitting {
			return
		}
		if !a.IsStartupDowngraded() && (a.tray.Visible() || a.secondaryVisible()) {
			c.Cancel()
			main.Hide()
			return
		}
		// Capture the viewport before the platform disposes the main surface.
		a.beginQuit()
		// RequestQuit also honors updates scheduled for installation on quit.
		cx.Post(func() { desktop.RequestQuit(cx) })
	})
	if cx.Env().OS() == core.OSMacOS {
		a.dockVisible = true
		cx.Effect(func() {
			visible := main.Visible() || a.secondaryVisible()
			if !a.quitting && visible != a.dockVisible {
				a.dockVisible = visible
				desktop.SetDockVisible(cx, visible)
			}
		})
	}
}

func (r *windowRegistry) secondaryVisible() bool {
	for _, w := range r.windows.Items() {
		if w.role != mainWindow && w.visible() {
			return true
		}
	}
	return false
}

func (a *App) secondaryClosed() {
	// The window is still in the native close transaction during disposal.
	a.postToApp(func(cx *core.Scope) {
		if !a.quitting && !desktop.MainWindow(cx).Visible() && !a.secondaryVisible() && !a.tray.Visible() {
			if a.activeCall.GetUntracked().Active() {
				a.focusMain("")
				return
			}
			desktop.RequestQuit(cx)
		}
	})
}

func (a *App) beginQuit() {
	if a.quitting {
		return
	}
	a.quitting = true
	if !a.IsStartupDowngraded() {
		a.SnapshotActiveAnchor()
	}
	a.calls.Leave()
	for panel := range a.panels {
		panel.Close()
	}
	for _, w := range a.windows.Items() {
		if w.role != mainWindow {
			w.window.Close()
		}
	}
}
