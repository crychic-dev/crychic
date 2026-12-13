// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/foundation/motion"
	"pingwink/internal/ui/foundation/typography"
)

func Fill() core.Style {
	return core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), FlexShrink: core.Shrink(1)}
}

func Line(cx *core.Scope, content func() string, role typography.Role) core.Text {
	return core.Text{ContentFunc: content, MaxLines: 1, StyleFunc: func() core.Style {
		p := Colors(cx)
		s := role.Style()
		s.Color, s.FlexShrink = p.Text, core.Shrink(1)
		if role == typography.Caption {
			s.Color = p.Secondary
		}
		return s
	}}
}

func Flat(cx *core.Scope) core.Style {
	p := Colors(cx)
	return core.Style{MinHeight: core.Pt(36), MinWidth: core.Pt(36), CornerRadius: 16, Transition: motion.Fill(ReducedMotion(cx), motion.Press),
		Padding: core.Symmetric(6, 12), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Hover: &core.Style{Background: p.Hover}, Pressed: &core.Style{Background: p.Active},
		Selected: &core.Style{Background: p.Active}, FocusVisible: &core.Style{OutlineColor: p.Focus, OutlineWidth: 2, OutlineOffset: -3}}
}

func Action(cx *core.Scope, key string, label func() string, run func()) base.Button {
	text := Line(cx, label, typography.Body)
	text.MaxLines = 0
	return base.Button{TestID: key, LabelFunc: label, OnPress: func(core.PressEvent) { run() },
		StyleFunc: func() core.Style { return Flat(cx) }, Children: []core.Node{text}}
}

func Entry(cx *core.Scope) core.Style {
	p := Colors(cx)
	return core.Style{MinHeight: core.Pt(36), Padding: core.Symmetric(6, 12), CornerRadius: 12, FontSize: typography.Body.Size(),
		Color: p.Text, PlaceholderColor: p.Secondary, Background: p.Entry, CaretColor: p.Caret, SelectionColor: p.Selection, Focus: &core.Style{OutlineWidth: 2, OutlineColor: p.Focus}}
}

// Empty list content is measured without a viewport height. Give the
// label its intrinsic height rather than a zero flex basis.
func ListNotice(cx *core.Scope, content func() string) core.View {
	label := Line(cx, content, typography.Body)
	label.MaxLines = 0
	return core.View{Style: core.Style{Padding: core.All(12), AlignItems: core.AlignCenter}, Children: []core.Node{label}}
}

func Center(children ...core.Node) core.View {
	s := Fill()
	s.AlignItems = core.AlignCenter
	s.JustifyContent = core.JustifyCenter
	s.Gap = 12
	return core.View{Style: s, Children: children}
}
