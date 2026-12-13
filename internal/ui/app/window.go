// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	goruntime "runtime"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink"
	"pingwink/assets"
	"pingwink/internal/appearance"
	"pingwink/internal/applog"
	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/matrix"
	"pingwink/internal/state"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
	"pingwink/internal/ui/runtime"
)

type Connection struct {
	Service *matrix.Service
	Store   *state.Store
}

type Window struct {
	Preferences *config.PrefsStore
	Open        func(context.Context, func(), func(*Connection))
	Report      applog.ExitReport
}

func (w Window) Root(cx *core.Scope) core.Node {
	cx.SetTitle(pingwink.Name)
	gtk.EnableNativeEditors(cx)
	icon := assets.TrayIcon
	template := goruntime.GOOS == "darwin"
	if template {
		icon = assets.TrayTemplate
	}
	show := func() { cx.MainWindow().Show() }
	cx.NewTray(core.TrayOptions{Icon: icon, Template: template, Tooltip: pingwink.Name, OnClick: show,
		Menu: func() []core.MenuItem {
			return []core.MenuItem{
				{Label: locales.TrayShowApp(cx), OnSelect: show},
				{Label: locales.TrayQuit(cx), OnSelect: cx.Quit},
			}
		},
	})
	return w.mount(cx, runtime.Desktop{Native: appearance.Native, Toolkit: appearance.WatchToolkit})
}

func (w Window) mount(cx *core.Scope, desktop runtime.Desktop) core.Node {
	prefs := w.Preferences
	design := runtime.BindDesign(cx, desktop, prefs)
	design.Attach(cx)
	ctx := cx.Context()
	revision := core.NewSignal(cx, 0)
	var posted atomic.Bool
	notify := func() {
		if posted.CompareAndSwap(false, true) {
			cx.Post(func() { posted.Store(false); revision.Update(func(n int) int { return n + 1 }) })
		}
	}
	failed := core.NewSignal(cx, false)
	slow := core.NewSignal(cx, false)
	ready := core.NewSignal[*Connection](cx, nil)
	attempt := core.NewSignal(cx, 1)
	cx.Effect(func() {
		ticket := attempt.Get()
		if ticket == 0 {
			return
		}
		cx.AfterFunc(200*time.Millisecond, func() {
			if attempt.Get() == ticket {
				slow.Set(true)
			}
		})
		w.Open(ctx, notify, func(conn *Connection) {
			cx.Post(func() {
				if ctx.Err() != nil || attempt.Get() != ticket {
					return
				}
				attempt.Set(0)
				if conn == nil {
					failed.Set(true)
					return
				}
				ready.Set(conn)
			})
		})
	})
	sequence := 1
	retry := func() {
		if !failed.Get() || attempt.Get() != 0 {
			return
		}
		failed.Set(false)
		slow.Set(false)
		sequence++
		attempt.Set(sequence)
	}
	save := core.NewSignal(cx, prefs.SaveState())
	cx.Cleanup(prefs.WatchSaves(func() { cx.Post(func() { save.Set(prefs.SaveState()) }) }))
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if c := ready.Get(); c != nil {
			pages := c.pages(cx, revision.Get)
			pages.Design = design
			pages.Navigation = runtime.Navigation{Backgrounds: backgrounds(prefs), Preferences: prefs.Get, SaveState: save.Get, RetrySave: prefs.RetrySave, SaveAppearance: prefs.Save}
			return pages.Mount(cx)
		}
		if failed.Get() {
			return gtk.Center(gtk.Line(cx, func() string { return locales.ErrClientUnavailable(cx) }, typography.Heading),
				gtk.Action(cx, "retry-start", func() string { return locales.MsgRetry(cx) }, retry),
				gtk.Action(cx, "quit", func() string { return locales.TrayQuit(cx) }, cx.Quit))
		}
		if slow.Get() {
			return gtk.Center(gtk.Progress(cx, func() string { return locales.ModalLoading(cx) }))
		}
		return core.View{}
	})
	children := []core.Node{}
	if len(w.Report.Crashes)+len(w.Report.Logs) > 0 {
		children = append(children, gtk.Line(cx, func() string { return locales.LastExitToast(cx) }, typography.Caption))
	}
	children = append(children, core.Dynamic(func(cx *core.Scope) core.Node {
		if save.Get() == config.SaveOK {
			return nil
		}
		retry := gtk.Action(cx, "retry-save", func() string { return locales.MsgRetry(cx) }, prefs.RetrySave)
		retry.Disabled = func() bool { return save.Get() == config.SaveRetrying }
		retry.Busy = retry.Disabled
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 12), Gap: 12}, Children: []core.Node{
			gtk.Line(cx, func() string { return locales.PreferencesNotSaved(cx) }, typography.Body), retry,
		}}
	}), body)
	return core.View{StyleFunc: func() core.Style { s := gtk.Fill(); s.Background = gtk.Colors(cx).Window; return s }, Children: children}
}
