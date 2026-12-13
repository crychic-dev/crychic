// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

func Account(cx *core.Scope, user string, rows []gtk.Row) core.Node {
	identity := gtk.Line(cx, func() string { return user }, typography.Heading)
	identity.MaxLines = 0
	children := []core.Node{identity}
	for _, r := range rows {
		children = append(children, r.Button(cx))
	}
	return core.View{TestID: "account-index", StyleFunc: func() core.Style {
		return core.Style{Gap: 6, Padding: core.All(12), CornerRadius: 12, Background: gtk.Colors(cx).Card}
	}, Children: children}
}
