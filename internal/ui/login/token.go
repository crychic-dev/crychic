// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package login

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// loginTokenEntry is the login step that takes a one-time code made on a
// device that is already logged in.
func (host Host) loginTokenEntry(cx *core.Scope, code *core.Signal[string], busy func() bool, submit func()) core.Node {
	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 18)},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return locales.LoginTokenEntryDesc(cx) },
				Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary, TextAlign: core.TextAlignCenter},
			},
			kit.BoxedList(cx,
				kit.WithTestID(kit.EntryRow(cx, func() string { return locales.LoginTokenLabel(cx) }, nil, code, false, submit), "login-token-entry"),
			),
			core.View{
				Style: core.Style{AlignItems: core.AlignCenter},
				Children: []core.Node{
					kit.WithTestID(kit.PillButtonBusy(cx, func() string { return locales.LoginLogIn(cx) }, kit.ButtonSuggested, busy, submit), "login-token-submit"),
				},
			},
		},
	}
}
