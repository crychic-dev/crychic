// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/foundation/motion"
	"pingwink/internal/ui/foundation/typography"
)

// Group gives related preferences one surface. Its children keep independent
// hit targets and their native focus and keyboard behavior.
func Group(cx *core.Scope, children ...core.Node) core.View {
	return core.View{StyleFunc: func() core.Style {
		return core.Style{Background: Colors(cx).Card, CornerRadius: 20, Padding: core.All(6), Gap: 3}
	}, Children: children}
}

func Switch(cx *core.Scope, key string, icon *core.SVG, title, description func() string, checked func() bool, change func(bool), disabled func() bool) core.Node {
	secondary := Line(cx, description, typography.Caption)
	secondary.MaxLines = 0
	label := Line(cx, title, typography.Body)
	label.MaxLines = 0
	return base.Switch{TestID: key, LabelFunc: title, Checked: checked, OnChange: change, Disabled: disabled,
		StyleFunc: func() core.Style {
			s := Flat(cx)
			s.MinHeight = core.Pt(64)
			s.Direction = core.RowReverse
			s.Gap = 12
			s.JustifyContent = core.JustifyStart
			return s
		},
		TrackStyleFunc: func() core.Style {
			p := Colors(cx)
			s := core.Style{Width: core.Pt(52), Height: core.Pt(32), Padding: core.All(4), CornerRadius: 16, Background: p.Entry, OutlineWidth: 2, OutlineOffset: -2, OutlineColor: p.Secondary, JustifyContent: core.JustifyCenter, AlignItems: core.AlignStart, Transition: motion.Fill(ReducedMotion(cx), motion.Selection)}
			if checked() {
				s.Background = p.Accent
				s.OutlineColor = p.Accent
				s.AlignItems = core.AlignEnd
			}
			return s
		},
		ThumbStyleFunc: func() core.Style {
			color := Colors(cx).Secondary
			if checked() {
				color = Colors(cx).OnAccent
			}
			return core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 12, Background: color}
		},
		Children: []core.Node{core.View{Style: Fill(), Children: []core.Node{label, secondary}}, Symbol(cx, icon)}}
}

type Row struct {
	Key                string
	Icon               *core.SVG
	Label              func() string
	Ref                *core.Ref
	Activate           func()
	Selected, Disabled func() bool
}

func (r Row) Button(cx *core.Scope) base.Button {
	b := Action(cx, r.Key, r.Label, r.Activate)
	b.Selected, b.Disabled, b.Ref = r.Selected, r.Disabled, r.Ref
	b.StyleFunc = func() core.Style {
		s := Flat(cx)
		if r.Selected != nil {
			s.Transition = motion.Fill(ReducedMotion(cx), motion.Navigation)
		}
		s.MinHeight = core.Pt(52)
		s.Direction = core.Row
		s.JustifyContent = core.JustifyStart
		s.Gap = 12
		return s
	}
	title := Line(cx, r.Label, typography.Body)
	title.MaxLines = 0
	b.Children = []core.Node{title}
	if r.Icon != nil {
		b.Children = []core.Node{Symbol(cx, r.Icon), title}
	}
	return b
}

type Choice struct {
	Key               string
	Label             func() string
	Checked, Disabled func() bool
	Choose            func()
}

// Expanded scales the newly revealed group without animating its layout.
func Expanded(cx *core.Scope, children ...core.Node) core.View {
	visible := core.NewSignal(cx, false)
	progress := motion.Progress(cx, func() bool { return ReducedMotion(cx) }, motion.Expand, visible.Get)
	visible.Set(true)
	return core.View{StyleFunc: func() core.Style {
		return core.Style{Gap: 6, Transform: core.Transform{Scale: float32(.99 + .01*progress())}}
	}, Children: children}
}

func Choices(cx *core.Scope, key string, label func() string, choices ...Choice) core.Node {
	rows := make([]core.Node, 0, len(choices))
	for _, c := range choices {
		title := Line(cx, c.Label, typography.Body)
		title.MaxLines = 0
		marker := core.View{AccessibilityElementsHidden: func() bool { return true }, StyleFunc: func() core.Style {
			ink := Colors(cx).Secondary
			if c.Checked() {
				ink = Colors(cx).Focus
			}
			return core.Style{Width: core.Pt(18), Height: core.Pt(18), CornerRadius: 9, OutlineOffset: -2, OutlineWidth: 2, OutlineColor: ink, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter}
		}, Children: []core.Node{core.View{StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: Colors(cx).Focus}
			if !c.Checked() {
				s.Display = core.DisplayNone
			}
			return s
		}}}}
		rows = append(rows, base.Radio{TestID: c.Key, LabelFunc: c.Label, Checked: c.Checked, Disabled: c.Disabled, OnChange: func(yes bool) {
			if yes {
				c.Choose()
			}
		},
			StyleFunc: func() core.Style {
				s := Flat(cx)
				s.Transition = motion.Fill(ReducedMotion(cx), motion.Selection)
				s.MinHeight = core.Pt(48)
				s.Direction = core.Row
				s.JustifyContent = core.JustifyStart
				s.Gap = 12
				return s
			}, Children: []core.Node{marker, title}})
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{Line(cx, label, typography.Heading),
		core.Func(func(cx *core.Scope) core.Node {
			// RadioGroup exposes a static label. Bind its public View instead of
			// remounting the roving group (and losing focus) on a locale change.
			group := base.RadioGroup{TestID: key, StyleFunc: func() core.Style { return core.Style{Background: Colors(cx).Card, CornerRadius: 18} }, Children: rows}
			view := group.Render(cx).(core.View)
			view.LabelFunc = label
			return view
		})}}
}
