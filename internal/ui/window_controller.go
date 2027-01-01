// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/ui/kit"
)

type windowRole uint8

const (
	mainWindow windowRole = iota
	secondaryWindow
	chatWindow
	callWindow
	panelWindow
)

// WindowController owns presentation for one mounted window, including
// platforms where the main view uses the app's only surface.
type WindowController struct {
	windowID      uint64
	role          windowRole
	cx            *core.Scope
	window        *desktop.Window
	env           kit.Env
	verticalBar   verticalBar
	rootModalHost *modalHost
	activeChat    *core.Signal[*ChatPane]
	split         *core.Signal[*ChatPane]
	splitSeq      uint64
	fold          *core.Memo[foldLayout]
	feedbackState
	fileDragOver *core.Signal[bool]
	floating     *core.Signal[bool]
}

func (w *WindowController) visible() bool {
	return w.window == nil || w.window.Visible()
}

func (w *WindowController) focused() bool   { return w.cx.Env().WindowFocused() }
func (w *WindowController) minimized() bool { return w.cx.Env().Minimized() }

func (a *App) mountWindow(cx *core.Scope, role windowRole) *WindowController {
	w := &WindowController{}
	if role == mainWindow {
		w = a.WindowController
	}
	a.nextWindowID++
	*w = WindowController{windowID: a.nextWindowID, role: role, cx: cx, window: desktop.CurrentWindow(cx)}
	w.rootModalHost = newModalHost(cx)
	w.fileDragOver = core.NewSignal(cx, false)
	w.activeChat = core.NewSignal[*ChatPane](cx, nil)
	if role == mainWindow {
		w.split = core.NewSignal[*ChatPane](cx, nil)
		w.fold = core.NewMemo(cx, func() foldLayout {
			env := cx.Env()
			return resolveFoldLayout(env.Window(), env.SafeArea(), env.Geometry())
		})
	}
	w.toastLimit = core.NewSignal(cx, mxmodel.UserLimit{})
	w.toastText = core.NewSignal(cx, "")
	// Direct mounts share the app surface. Publish presentation at that
	// surface's root, keeping the effects and modal host owned by the mount.
	root := cx
	if appCx := a.appScope(); role == mainWindow && appCx.Env() == cx.Env() {
		root = appCx
	}
	w.env = a.bindUIEnv(root, &w.verticalBar)
	active := core.NewSignal(cx, 0)
	root.Run(func() {
		modalHostKey.Provide(root, w.rootModalHost)
		activeModalHostKey.Provide(root, active)
		if root != cx {
			kit.ProvideEnv(root, w.env)
		}
	})
	if root != cx {
		cx.Cleanup(func() {
			root.Run(func() {
				modalHostKey.Provide(root, nil)
				activeModalHostKey.Provide(root, nil)
				kit.ProvideEnv(root, kit.Env{})
				root.SetTheme(nil)
			})
		})
	}
	textview.Provide(cx, a.richTextPlugins()...)
	cx.SetScrollbars(appScrollbarMaker(cx, 0))
	// Decoded pictures share the media memory budget, so a pane of
	// animated stickers keeps the ones scrolled past.
	cx.Effect(func() {
		cx.SetImageCacheLimit(imageCacheBytes(a.memoryCacheMB.Get()))
	})
	if role == mainWindow {
		a.scopeMu.Lock()
		a.rootCx = root
		a.scopeMu.Unlock()
		a.trackWindowFrame(cx)
	}
	if role == panelWindow {
		return w
	}
	a.windows.Set(w)
	if role != mainWindow {
		cx.Cleanup(a.secondaryClosed)
	}
	cx.Cleanup(func() {
		a.windows.Delete(w.windowID)
		if role == mainWindow {
			a.scopeMu.Lock()
			a.rootCx = nil
			a.scopeMu.Unlock()
		}
	})
	return w
}
