// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"crychic/assets"
	"crychic/internal/locales"
	"crychic/internal/ui/kit"
)

// InstallTray binds desktop lifecycle after SetMainView has created the native window.
func (a *App) InstallTray(cx *core.Scope) {
	mainWindow := desktop.MainWindow(cx)
	a.bindDesktopLifecycle(cx, mainWindow)
	opts := desktop.TrayOptions{
		Tooltip: locales.AppName(cx),
		OnClick: mainWindow.Focus,
		Menu: func() []desktop.MenuItem {
			if a.IsStartupDowngraded() {
				return []desktop.MenuItem{
					{Label: locales.TrayShowApp(cx), OnSelect: mainWindow.Focus},
					{Separator: true},
					{Label: locales.TrayQuit(cx), Role: desktop.MenuQuit},
				}
			}
			enabled := a.notifyPrefs.GetUntracked().Enabled
			items := []desktop.MenuItem{{Label: locales.TrayShowApp(cx), OnSelect: mainWindow.Focus}}
			st := a.activeCall.GetUntracked()
			if st.ScreenSharing || st.ScreenPending {
				items = append(items, desktop.MenuItem{Label: locales.CallScreenShareStop(cx), OnSelect: func() {
					if a.currentCall(st.InstanceID) {
						a.stopSharing()
					}
				}})
			}
			return append(items,
				desktop.MenuItem{
					Label:     locales.SettingsNotifShow(cx),
					Checkable: true,
					Checked:   enabled && !a.notificationsBlocked(),
					Disabled:  a.notificationsBlocked(),
					OnSelect:  func() { a.switchNotifications(cx, !enabled) },
				},
				desktop.MenuItem{Separator: true},
				desktop.MenuItem{Label: locales.TrayQuit(cx), Role: desktop.MenuQuit},
			)
		},
	}
	// A tray host looks an icon name up in its own theme, which lacks the
	// app's icon until it is installed, so every platform gets pixels.
	initial := a.trayUnreadState()
	a.trayStatus = core.NewSignal(cx, initial)
	switch cx.Env().OS() {
	case core.OSMacOS:
		opts.Icon, opts.Template = assets.TrayTemplateIcon(initial), true
	case core.OSLinux:
		// Draw the monochrome symbol through a tray view so nsgo adapts its
		// color to the panel's light/dark appearance and rasterizes it cleanly
		// at each StatusNotifierItem icon size.
		opts.View = func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{
					Width:          core.Pt(kit.Pt(cx, 22)),
					Height:         core.Pt(kit.Pt(cx, 22)),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Icon{
						TestID: "tray-status-icon",
						SVGFunc: func() *core.SVG {
							return assets.TraySymbol(a.trayStatus.Get())
						},
						StyleFunc: func() core.Style {
							c := core.RGB(0x000000)
							if cx.Dark() {
								c = core.RGB(0xffffff)
							}
							return core.Style{Width: core.Pt(kit.Pt(cx, 18)), Height: core.Pt(kit.Pt(cx, 18)), Color: c}
						},
					},
				},
			}
		}
	default:
		opts.Icon = assets.TrayColorIcon(initial)
	}
	tray := desktop.NewTray(cx, opts)
	a.tray = tray
	if cx.Env().OS() != core.OSLinux {
		last := initial
		template := cx.Env().OS() == core.OSMacOS
		cx.Effect(func() {
			next := a.trayStatus.Get()
			if next == last {
				return
			}
			last = next
			if template {
				tray.SetIcon(assets.TrayTemplateIcon(next), true)
			} else {
				tray.SetIcon(assets.TrayColorIcon(next), false)
			}
		})
	}
	if root := a.chatRootScope(); root != nil {
		a.watchTrayStatus(root)
	}
}
