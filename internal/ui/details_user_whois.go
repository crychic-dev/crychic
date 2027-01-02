// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// adminSessionsGroup lists the devices of another account on the user's
// homeserver with where and when the server last saw each. Servers answer
// only their administrators, so it stays hidden for everyone else.
func (a *App) adminSessionsGroup(cx *core.Scope, userID id.UserID) core.Node {
	if userID.Homeserver() != a.ownUserID().Homeserver() {
		return nil
	}
	whois := a.adminWhoisFn
	if whois == nil {
		if a.matrix == nil {
			return nil
		}
		whois = a.matrix.AdminWhois
	}
	sessions := core.NewSignal[*[]mxmodel.WhoisSession](cx, nil)
	runScopedOpResult(cx, scopedOpResultOptions[*[]mxmodel.WhoisSession]{
		CancelOnDispose: true,
		Guard:           a.sameMatrix(a.matrix),
		Work: func(ctx context.Context) (*[]mxmodel.WhoisSession, error) {
			list, ok, err := whois(ctx, userID)
			if !ok {
				return nil, err
			}
			return &list, err
		},
		OnDone: func(list *[]mxmodel.WhoisSession, err error) {
			if err == nil {
				sessions.Set(list)
			}
		},
	})
	return core.Show{
		When: func() bool { return sessions.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			list := *sessions.GetUntracked()
			rows := make([]core.Node, 0, max(len(list), 1))
			for _, ws := range list {
				rows = append(rows, kit.MonoActionRow(cx,
					func() string { return string(ws.DeviceID) },
					func() string { return whoisSessionSubtitle(cx, ws) },
					nil, nil))
			}
			if len(rows) == 0 {
				rows = append(rows, kit.ActionRow(cx, func() string { return locales.DetailsAdminSessionsEmpty(cx) }, nil, nil, nil))
			}
			return kit.WithTestID(kit.PreferencesGroup(cx, func() string { return locales.DetailsAdminSessions(cx) }, nil, rows...), "user-details-admin-sessions")
		},
	}
}

func whoisSessionSubtitle(cx *core.Scope, ws mxmodel.WhoisSession) string {
	var parts []string
	if ws.IP != "" {
		parts = append(parts, ws.IP)
	}
	if !ws.LastSeen.IsZero() {
		parts = append(parts, locales.DateMonthDayTime(cx, ws.LastSeen.Local()))
	}
	if ws.UserAgent != "" {
		parts = append(parts, ws.UserAgent)
	}
	return format.CompactList(cx, parts)
}
