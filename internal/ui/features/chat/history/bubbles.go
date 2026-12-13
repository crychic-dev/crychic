// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/design/gtk"
)

func rowStyle(m message, head bool) core.Style {
	row := core.Style{LayoutDirection: core.DirectionLTR, AlignItems: core.AlignStart, Padding: core.Symmetric(3, 18)}
	switch {
	case m.Update:
		row.AlignItems = core.AlignCenter
		row.Padding.Top = 12
	case head:
		row.Direction = core.Row
		if m.Own {
			row.Direction = core.RowReverse
		}
		row.Padding.Top = 12
		row.Gap = 9
	case m.Own:
		row.AlignItems = core.AlignEnd
	}
	return row
}

func bubbleStyle(cx *core.Scope, m message, head, wallpaper bool) core.Style {
	p := gtk.Colors(cx)
	s := core.Style{Background: p.Card, CornerRadius: 18, MaxWidth: core.Pct(88), Padding: core.Symmetric(10, 15), Gap: 3}
	if head {
		s.FlexShrink = core.Shrink(1)
	}
	switch {
	case m.Update:
		s.Background = 0
		if wallpaper {
			s.Background = p.Reading
		}
	case m.Own:
		s.Background = p.Hover
	}
	return gtk.Backdrop(cx, s)
}
