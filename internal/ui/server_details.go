// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/serverinfo"
)

func (a *App) newServerInfoView(cx *core.Scope) *serverinfo.View {
	return serverinfo.New(cx, serverinfo.Host{
		Fetcher: a.serverInfoFetcher,
		ConnectionStatus: func(homeserverURL string) mxmodel.HomeserverTLSStatus {
			a.observeService()
			if a.matrix == nil {
				return mxmodel.HomeserverTLSUnconfirmed
			}
			return a.matrix.Conn().HomeserverConnectionStatus(homeserverURL)
		},
		ErrorText:  func(err error) string { return a.inlineMatrixError(locales.For(cx), err) },
		Toast:      a.showToast,
		OpenSource: a.openSource,
		UserPill: func(cx *core.Scope, user id.UserID) core.Node {
			return a.adwUserPill(cx, adwUserPillOptions{
				UserID: func() id.UserID { return user },
				RoomID: func() id.RoomID { return "" },
				TestID: "server-contact-pill",
			})
		},
	})
}

func (a *App) serverInfoFetcher() serverinfo.FetchFunc {
	if a.fetchServerInfoFn != nil {
		return a.fetchServerInfoFn
	}
	svc := a.matrix
	return func(ctx context.Context, serverName string) (mxmodel.ServerInfo, error) {
		if svc == nil {
			return mxmodel.ServerInfo{}, mxerr.ErrClientUnavailable
		}
		if serverName == "" {
			return svc.FetchServerInfo(ctx)
		}
		return svc.FetchRemoteServerInfo(ctx, serverName)
	}
}

// serverRow names the server of a user or room and opens its details.
func (a *App) serverRow(cx *core.Scope, serverName string) core.Node {
	return kit.MonoActionRow(cx,
		func() string { return locales.DetailsServer(cx) },
		func() string { return serverName },
		kit.RowTrailingIcon(cx, core.Icon{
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
		v := a.newServerInfoView(cx)
		cx.Effect(func() {
			name := target()
			cx.Untrack(func() {
				v.Reset(name)
				if name != "" {
					v.Refresh()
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
					When: v.Loading,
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
						return kit.IconButton(cx, lucide.RefreshCw, func() string { return locales.SettingsServerRefresh(cx) }, nil, v.Refresh)
					},
				},
			},
			Body: []core.Node{
				core.Scroll{
					Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{v.Page(cx)},
				},
			},
		}
	})
}
