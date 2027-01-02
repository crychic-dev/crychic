// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/ui/kit"
)

// AppCore lives for one nsgo.Run, across main-view replacements.
type AppCore struct {
	scopeMu    sync.RWMutex
	appCx      *core.Scope
	appContext context.Context
	windowRegistry

	accounts backend.Accounts
	// One read each of what a details dialog or the source viewer opens with.
	roomDetailsRead, userDetailsRead, sourceRead *kit.ScopedOp
	// stopAccountEvents ends the subscription to accounts.
	stopAccountEvents func()
	// dismissedPins holds the newest pin of each room whose pin bar is hidden.
	dismissedPins *kit.KeyedValues[accountRoomKey, id.EventID]
	// dismissedTimelineOrder hides the out-of-order timeline banner per room.
	dismissedTimelineOrder *kit.KeyedValues[accountRoomKey, bool]
	galleryModes           *kit.KeyedValues[accountTarget, galleryMode]
	// composerDrafts holds the unsent draft and reply target of each
	// composer target whose composer shows something else.
	composerDrafts *kit.KeyedValues[accountTarget, composerDraft]

	roomNotifyPending *kit.KeyedValues[accountRoomKey, pendingRoomNotify]
	// pendingOps counts in-flight room and rail actions.
	pendingOps *kit.KeyedValues[accountRoomKey, int]
	// messageOps counts in-flight pins, reaction toggles and resends.
	messageOps *kit.KeyedValues[messageOp, int]
	panes      map[string]*ChatPane
	writers    composerOwnership
	callUIState
	presentation *CallPresentationCoordinator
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
	if c == nil {
		return nil
	}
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
	if c.quitting {
		return nil
	}
	var window *desktop.Window
	c.runOnApp(func(cx *core.Scope) { window = desktop.OpenWindow(cx, opts, content) })
	return window
}

func (c *AppCore) openPanel(opts desktop.PanelOptions, content func(*core.Scope) core.Node) *desktop.Window {
	if c.quitting {
		return nil
	}
	var panel *desktop.Window
	c.runOnApp(func(cx *core.Scope) {
		panel = desktop.OpenPanel(cx, opts, content)
		if _, tracked := c.panels[panel]; panel != nil && !tracked {
			c.panels[panel] = struct{}{}
			panel.OnClose(cx, func() { delete(c.panels, panel) })
		}
	})
	return panel
}
