// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/locales"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// serverRow names the server of a user or room and opens its details.
func (a *App) serverRow(cx *core.Scope, serverName string) core.Node {
	return a.adwMonoActionRowFunc(cx,
		func() string { return locales.DetailsServer(cx) },
		func() string { return serverName },
		adwRowTrailingIcon(cx, core.Icon{
			SVG:   lucide.ChevronRight(),
			Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary},
		}),
		func() { a.openServerDetails(serverName) },
	)
}

// openServerDetails shows the account's own server on the Server settings
// tab and any other server in its own dialog. Only the latter contacts the
// server directly from this device.
func (a *App) openServerDetails(serverName string) {
	if serverName == "" {
		return
	}
	if serverName == a.ownUserID().Homeserver() {
		a.closeMobilePopupInstant(func() {
			a.userDetailsID.Set("")
			a.detailsRoom.Set("")
			a.dismissModal("room-source")
		})
		a.openSettingsTab("server")
		return
	}
	presentPopup(a, "server-details", serverName, func(cx *core.Scope, target func() string, _ func()) adwPopupSpec {
		v := newServerInfoView(cx)
		cx.Effect(func() {
			name := target()
			cx.Untrack(func() {
				v.reset(name)
				if name != "" {
					a.refreshServerInfo(cx, v)
				}
			})
		})
		return adwPopupSpec{
			TitleFunc:        target,
			Width:            kit.Pt(cx, 560),
			Height:           kit.Pt(cx, 640),
			MobileFullScreen: true,
			HeaderExtra: []core.Node{
				core.Show{
					When: v.loading.Get,
					Then: func(cx *core.Scope) core.Node {
						return core.View{
							Style: core.Style{
								Width:          core.Pt(kit.Pt(cx, 32)),
								Height:         core.Pt(kit.Pt(cx, 32)),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							},
							Children: []core.Node{
								nsui.Spinner{
									Size:      kit.Pt(cx, 15),
									LineWidth: kit.Pt(cx, 2),
									Tint:      func() core.Color { return a.roles().TextSecondary },
								},
							},
						}
					},
					Else: func(cx *core.Scope) core.Node {
						return a.adwIconButtonFunc(cx, lucide.RefreshCw, func() string { return locales.SettingsServerRefresh(cx) }, nil, func() {
							a.refreshServerInfo(cx, v)
						})
					},
				},
			},
			Body: []core.Node{
				core.Scroll{
					Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{a.serverInfoPage(cx, v)},
				},
			},
		}
	})
}
