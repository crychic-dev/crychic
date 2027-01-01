// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"crychic/internal/matrix"
)

// AppCore lives for one nsgo.Run, across main-view replacements.
type AppCore struct {
	scopeMu      sync.RWMutex
	appCx        *core.Scope
	appContext   context.Context
	nextWindowID uint64
	windows      *core.Collection[uint64, *WindowController]

	accounts *matrix.AccountManager
	appPrefs
	accountPreferenceState
	callUIState
	transferState
	voicePlay     *voicePlayer
	activity      inputActivity
	reclaim       idleReclaim
	update        updateState
	notifications notificationTracker
}

// BindAppScope installs the shared observers before the first window opens.
func (a *App) BindAppScope(appCx *core.Scope) {
	a.scopeMu.Lock()
	if a.appCx != nil {
		a.scopeMu.Unlock()
		return
	}
	a.appCx = appCx
	a.scopeMu.Unlock()
	a.runOnApp(a.initApp)
}

func (c *AppCore) appScope() *core.Scope {
	c.scopeMu.RLock()
	defer c.scopeMu.RUnlock()
	return c.appCx
}

// Child, Context and Cleanup follow the running owner, even when called
// on a longer-lived scope from inside an effect.
func (c *AppCore) runOnApp(fn func(*core.Scope)) {
	cx := c.appScope()
	cx.Run(func() { fn(cx) })
}

func (c *AppCore) postToApp(fn func(*core.Scope)) {
	if cx := c.appScope(); cx != nil {
		// Post already runs its callback under cx.
		cx.Post(func() { fn(cx) })
	}
}

func (c *AppCore) openWindow(opts desktop.WindowOptions, content func(*core.Scope) core.Node) *desktop.Window {
	var window *desktop.Window
	c.runOnApp(func(cx *core.Scope) { window = desktop.OpenWindow(cx, opts, content) })
	return window
}

func (c *AppCore) openPanel(opts desktop.PanelOptions, content func(*core.Scope) core.Node) *desktop.Window {
	var panel *desktop.Window
	c.runOnApp(func(cx *core.Scope) { panel = desktop.OpenPanel(cx, opts, content) })
	return panel
}
