// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/theme"
)

const (
	FormRowHeight core.Points = 52
	FormRowInset  core.Points = 14
	FormRowGap    core.Points = 12
)

func FormRowPadding(cx *core.Scope) core.Edges {
	return EdgesXY(Pt(cx, FormRowInset), Pt(cx, 10))
}

// Nested rows that share a section slot supply their own divider.
func Hairline() core.Node {
	return core.View{Style: core.Style{Height: core.Pt(1), Background: nsui.ColorLine}}
}

func BoxedList(cx *core.Scope, rows ...core.Node) core.Node {
	return nsui.FormSection{
		Children:     rows,
		DividerInset: func(core.Node) (core.Points, bool) { return 0, true },
		CardStyle: core.Style{
			Background:   core.ColorSurface,
			CornerRadius: Pt(cx, nsui.RadiusCard),
			BorderCurve:  core.BorderCurveCircular,
		},
	}
}

// Both the heading and description precede the card in a preferences group.
func PreferencesGroup(cx *core.Scope, title, description func() string, rows ...core.Node) core.Node {
	var children []core.Node
	if title != nil {
		children = append(children, core.Text{
			ContentFunc: title,
			Style: core.Style{
				FontSize:   Pt(cx, 13),
				FontWeight: core.FontWeightSemibold,
				Color:      theme.ColorOnAccentContainer,
				Margin:     core.Edges{Left: Pt(cx, 2)},
			},
		})
	}
	if description != nil {
		children = append(children, core.Text{
			ContentFunc: description,
			Style: core.Style{
				FontSize: Pt(cx, 12),
				Color:    core.ColorTextMuted,
				Margin:   core.Edges{Left: Pt(cx, 2)},
			},
		})
	}
	return Anchor(cx, title, core.View{
		Style:    core.Style{Gap: Pt(cx, ControlGap)},
		Children: append(children, BoxedList(cx, rows...)),
	}, false)
}

// ActionRow renders an AdwActionRow with a reactive title.
func ActionRow(cx *core.Scope, title func() string, subtitle func() string, suffix core.Node, onPress func()) core.Node {
	return PrefixedActionRow(cx, nil, title, subtitle, suffix, onPress)
}

func PrefixedActionRow(cx *core.Scope, prefix core.Node, title func() string, subtitle func() string, suffix core.Node, onPress func()) core.Node {
	return FormRow(cx, nsui.FormRow{
		Leading:      prefix,
		LeadingWidth: formLeadingWidth(cx, prefix),
		TitleFunc:    title,
		DetailFunc:   subtitle,
		DetailStyle:  core.Style{FontSize: Pt(cx, 12), LineHeight: Pt(cx, 14)},
		Control:      suffix,
	}, onPress)
}

// FormRow reserves a fixed leading slot. Use the actual icon, avatar or preview
// width so a large thumbnail never overlaps the title.
func formLeadingWidth(cx *core.Scope, prefix core.Node) core.Points {
	var style core.Style
	var dynamic func() core.Style
	switch lead := prefix.(type) {
	case core.Icon:
		style, dynamic = lead.Style, lead.StyleFunc
	case core.View:
		style, dynamic = lead.Style, lead.StyleFunc
	default:
		return 0
	}
	if dynamic != nil {
		style = style.Merge(core.Untracked(cx, dynamic))
	}
	if width, ok := style.Width.Points(); ok {
		return width
	}
	return style.FontSize
}

// MonoActionRow keeps a selectable technical value on one monospace line.
func MonoActionRow(cx *core.Scope, title func() string, subtitle func() string, suffix core.Node, onPress func()) core.Node {
	return FormRow(cx, nsui.FormRow{
		TitleFunc:     title,
		TitleMaxLines: 1,
		Control:       suffix,
		Below: core.Show{
			When: func() bool { return subtitle != nil && subtitle() != "" },
			Then: func(*core.Scope) core.Node {
				return core.Text{
					ContentFunc: subtitle,
					Selectable:  core.SelectableOn,
					MaxLines:    1,
					Style:       core.Style{FontSize: Pt(cx, 12), Color: theme.ColorTextMuted},
					StyleFunc:   func() core.Style { return core.Style{FontFamily: MonoFontFamily(cx)} },
				}
			},
		},
	}, onPress)
}

func FormRow(cx *core.Scope, row nsui.FormRow, onPress func()) core.Node {
	row.MinHeight = Pt(cx, FormRowHeight)
	row.TitleStyle = core.Style{FontSize: Pt(cx, 14), LineHeight: Pt(cx, 17), FontWeight: core.FontWeightMedium}
	// Bind the action to the passive row: callers supply their own trailing
	// affordance, while FormRow.OnPress always adds a navigation chevron.
	rendered := row.Render(cx)
	view, ok := rendered.(core.View)
	if !ok {
		view = core.View{Children: []core.Node{rendered}}
	}
	view.Style.Padding = FormRowPadding(cx)
	view.Style.Gap = Pt(cx, FormRowGap)
	view.Style.JustifyContent = core.JustifySpaceBetween
	if onPress != nil {
		view.OnPress = func(core.PressEvent) { onPress() }
		view.Style.Cursor = core.CursorPointer
		view.Style.Hover = &core.Style{Background: core.ColorSurfaceHover}
		view.Style.Transition = TransitionBg()
	}
	return Anchor(cx, row.TitleFunc, view, true)
}

// RowTrailingIcon reserves the same slot for icons, spinners and row actions.
func RowTrailingIcon(cx *core.Scope, icon core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Width:          core.Pt(Pt(cx, IconButtonSize)),
			Height:         core.Pt(Pt(cx, IconButtonSize)),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
		},
		Children: []core.Node{icon},
	}
}

func RowSpinner(cx *core.Scope) core.Node {
	return nsui.Spinner{Size: Pt(cx, 15), LineWidth: Pt(cx, 2), Tint: func() core.Color { return Roles(cx).Accent }}
}

func ExternalLinkIcon(cx *core.Scope) core.Node {
	return RowTrailingIcon(cx, core.Icon{
		SVG:   lucide.ExternalLink(),
		Style: core.Style{FontSize: Pt(cx, 15), Color: theme.ColorTextSecondary},
	})
}

// ChevronIcon is the trailing chevron of a row that opens a dialog or page.
func ChevronIcon(cx *core.Scope) core.Node {
	return RowTrailingIcon(cx, core.Icon{
		SVG:   lucide.ChevronRight(),
		Style: core.Style{FontSize: Pt(cx, 15), Color: theme.ColorTextSubtle},
	})
}
