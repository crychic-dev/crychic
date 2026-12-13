// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"pingwink/internal/ui/foundation/motion"
	"pingwink/internal/ui/foundation/typography"
)

// ChoiceMenu uses the base popup's keyboard navigation and focus return.
// Construct the rows in the open popup, not in the trigger's scope.
func ChoiceMenu(cx *core.Scope, key string, label, value func() string, choices ...Choice) core.Node {
	open := core.NewSignal(cx, false)
	enter := motion.Opening(cx, func() bool { return ReducedMotion(cx) }, open.Get)
	return base.Menu{Open: open.Get, OnOpenChange: func(next bool, _ base.Reason) { open.Set(next) }, TestID: key, LabelFunc: func() string { return label() + ": " + value() }, StyleFunc: func() core.Style {
		s := Flat(cx)
		s.MinHeight = core.Pt(48)
		s.Background = Colors(cx).Card
		s.Direction = core.Row
		s.JustifyContent = core.JustifySpaceBetween
		s.Gap = 12
		return s
	}, Trigger: core.Group{Line(cx, value, typography.Body), Symbol(cx, lucide.ChevronDown())},
		PopupStyleFunc: func() core.Style {
			return Backdrop(cx, core.Style{Background: Colors(cx).Popup, Animation: enter(), CornerRadius: 16, Padding: core.All(6)})
		},
		Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
			items := make(core.Group, 0, len(choices))
			for _, c := range choices {
				mark := core.View{StyleFunc: func() core.Style {
					side := core.Pt(18 * core.Points(cx.Env().FontScale()))
					return core.Style{Width: side, Height: side}
				}, Children: []core.Node{core.Show{When: c.Checked, Then: func(cx *core.Scope) core.Node { return Symbol(cx, lucide.Check()) }}}}
				items = append(items, base.MenuItem{TestID: c.Key, Role: core.RoleMenuItemRadio, Checked: c.Checked, Disabled: c.Disabled, LabelFunc: c.Label, OnSelect: c.Choose,
					StyleFunc: func() core.Style {
						s := Flat(cx)
						s.Direction = core.Row
						s.Gap = 12
						s.JustifyContent = core.JustifyStart
						return s
					},
					Children: []core.Node{mark, Line(cx, c.Label, typography.Body)}})
			}
			return items
		})}}
}

func Slider(cx *core.Scope, key string, label func() string, maximum int, value func() int, display func(int) string, change func(int), disabled func() bool) core.Node {
	return core.View{Children: []core.Node{
		Line(cx, func() string { return label() + "  " + display(value()) }, typography.Body),
		base.Slider{ThumbTestID: key, LabelFunc: label, Disabled: disabled, Max: func() float64 { return float64(maximum) },
			Value:      func() base.SliderValue { return base.SingleValue(float64(value())) },
			ValueText:  func(v float64) string { return display(int(v)) },
			OnChange:   func(v base.SliderValue) { change(int(v.End)) },
			TrackStyle: core.Style{Height: core.Pt(48), Padding: core.Symmetric(0, 18), JustifyContent: core.JustifyCenter},
			IndicatorStyleFunc: func() core.Style {
				return core.Style{Height: core.Pt(4), Background: Colors(cx).Secondary, CornerRadius: 2}
			},
			RangeStyleFunc: func() core.Style { return core.Style{Background: Colors(cx).Focus, CornerRadius: 2} },
			ThumbStyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 11, Background: Colors(cx).Text,
					FocusVisible: &core.Style{OutlineColor: Colors(cx).Focus, OutlineWidth: 2, OutlineOffset: 3}}
			},
		},
	}}
}
