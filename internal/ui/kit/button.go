// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/theme"
)

func BackButton(cx *core.Scope, tip func() string, onPress func()) core.View {
	return IconButtonWith(cx, core.Icon{Symbol: &core.Symbol{Name: "chevron.backward"}, SVGFunc: lucide.ArrowLeft}, tip, nil, onPress)
}

func CopyButton(cx *core.Scope, tip func() string, onPress func()) core.View {
	return IconButtonWith(cx, core.Icon{Symbol: &core.Symbol{Name: "doc.on.doc"}, SVGFunc: lucide.Copy}, tip, nil, onPress)
}

func IconButton(cx *core.Scope, svg func() *core.SVG, tip func() string, active func() bool, onPress func()) core.View {
	return IconButtonWith(cx, core.Icon{SVGFunc: svg}, tip, active, onPress)
}

func IconButtonWith(cx *core.Scope, icon core.Icon, tip func() string, active func() bool, onPress func()) core.View {
	// Menus and popovers own their trigger's press. Even an actionless Button would intercept it.
	var view core.View
	if onPress != nil {
		button := base.Button{OnPress: func(core.PressEvent) { onPress() }}
		if cx == nil {
			view.OnPress = button.OnPress
		} else if rendered, ok := button.Render(cx).(core.View); ok {
			view = rendered
		} else {
			panic("base.Button.Render must return core.View")
		}
	}
	view.LabelFunc = tip
	view.Tooltip = Tooltip(tip)
	view.HitSlop = RowTouchHitSlop(cx, IconButtonSize, 4)
	view.Selected = active
	view.StyleFunc = nil
	view.Style = core.Style{
		Width:          core.Pt(Pt(cx, IconButtonSize)),
		Height:         core.Pt(Pt(cx, IconButtonSize)),
		CornerRadius:   Pt(cx, nsui.RadiusControl),
		Background:     core.Transparent,
		Color:          NamedColor(cx, theme.RoleTextSecondary),
		FontSize:       Pt(cx, 16),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Cursor:         core.CursorPointer,
		Selected:       &core.Style{Background: theme.ColorActive, Color: theme.ColorText},
		FocusVisible:   nsui.FocusRing(-2),
		Hover:          &core.Style{Background: theme.ColorHover},
		Disabled:       &core.Style{Opacity: core.Alpha(0.5), Cursor: core.CursorDefault},
	}
	view.Children = []core.Node{icon}
	return view
}
