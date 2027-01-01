// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
)

func Tooltip(text func() string) core.Node {
	return TooltipBubble("", text)
}

func TooltipBubble(text string, textFunc func() string) core.Node {
	if text == "" && textFunc == nil {
		return nil
	}
	return core.Func(func(cx *core.Scope) core.Node {
		return core.View{
			StyleFunc: func() core.Style {
				p := Roles(cx)
				return core.Style{
					Background:   p.Popover,
					BorderWidth:  1,
					BorderColor:  p.Border,
					CornerRadius: Pt(cx, InnerRadius),
					BorderCurve:  core.BorderCurveContinuous,
					Padding:      core.Symmetric(Pt(cx, 4), Pt(cx, 8)),
					MaxWidth:     core.Pt(Pt(cx, 280)),
					FontFamily:   OverlayFontFamily(cx),
					Shadows: []core.BoxShadow{
						{Offset: core.Point{Y: Pt(cx, 2)}, Blur: Pt(cx, 8), Color: p.Shadow},
					},
				}
			},
			Children: []core.Node{
				core.Text{
					Content:     text,
					ContentFunc: textFunc,
					Style: core.Style{
						Color:      theme.ColorText,
						FontSize:   Pt(cx, 12),
						FontWeight: core.FontWeightMedium,
					},
				},
			},
		}
	})
}
