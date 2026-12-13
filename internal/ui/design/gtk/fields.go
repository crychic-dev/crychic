// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"pingwink/internal/locales"
	"pingwink/internal/ui/foundation/typography"
)

var preedit = core.NewKey[func(bool)]("pingwink.preedit", nil)

// ObserveComposition gates navigation until the last editor finishes preedit.
func ObserveComposition(cx *core.Scope) func() bool {
	n := core.NewSignal(cx, 0)
	ctx := cx.Context()
	preedit.Provide(cx, func(start bool) {
		if ctx.Err() != nil {
			return
		}
		if start {
			n.Set(n.GetUntracked() + 1)
		} else {
			n.Set(n.GetUntracked() - 1)
		}
	})
	return func() bool { return n.Get() != 0 }
}

// TrackInput reports transitions, not keystrokes. A disposed field must
// release its own outstanding preedit even without a final native event.
func TrackInput(cx *core.Scope, input *core.Input) func() bool {
	bindEditor(cx, input)
	notify := preedit.Use(cx)
	active := core.NewSignal(cx, false)
	report := input.OnCompositionChange
	input.OnCompositionChange = func(c core.Composition) {
		previous := active.GetUntracked()
		active.Set(c.Composing)
		if report != nil {
			report(c)
		}
		if notify != nil && previous != c.Composing {
			notify(c.Composing)
		}
	}
	cx.Cleanup(func() {
		if notify != nil && active.GetUntracked() {
			notify(false)
		}
	})
	return active.Get
}

// Field keeps the visible label outside the editor and its suffix a
// separate tab stop. The input owns native selection and composition.
func Field(cx *core.Scope, input core.Input, suffix ...core.Node) core.Node {
	if input.Ref == nil {
		input.Ref = new(core.Ref)
	}
	label := input.LabelFunc
	if label == nil {
		label = func() string { return input.Label }
	}
	title := Line(cx, label, typography.Caption)
	title.LabelFor = input.Ref
	title.MaxLines = 0
	input.StyleFunc = func() core.Style {
		s := Entry(cx)
		s.FlexGrow = 1
		s.FlexBasis = core.Pt(0)
		s.FlexShrink = core.Shrink(1)
		return s
	}
	active := TrackInput(cx, &input)
	var editor core.Node = input
	if input.Masked && input.AutoComplete == core.AutoCompletePassword {
		shown := core.NewSignal(cx, false)
		// Masked is a value, not a binding. Update the same native element;
		// rebuilding it would lose the selection and the editor's identity.
		var el *core.Element
		cx.Untrack(func() { el = core.NewElement(cx, input) })
		cx.Effect(func() {
			in := input
			in.Masked = !shown.Get()
			// Element.Set runs outside the effect's observer. Read all mutable
			// props here so each edit updates the controlled value before commit.
			value := input.Value()
			in.Value = func() string { return value }
			in.Style = input.StyleFunc()
			in.StyleFunc = nil
			if input.Disabled != nil {
				disabled := input.Disabled()
				in.Disabled = func() bool { return disabled }
			}
			el.Set(in)
		})
		editor = el
		reveal := func() string { return locales.ShowPassword(cx) }
		suffix = append(suffix, base.Toggle{TestID: input.TestID + "-reveal", Label: reveal(), Pressed: shown.Get,
			Disabled: func() bool { return active() || input.Disabled != nil && input.Disabled() },
			OnChange: func(next bool) {
				if !active() {
					shown.Set(next)
				}
			},
			Tooltip: Hint(cx, reveal), StyleFunc: func() core.Style { s := Flat(cx); s.Padding = core.All(6); return s },
			Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
				if shown.Get() {
					return Symbol(cx, lucide.EyeOff())
				}
				return Symbol(cx, lucide.Eye())
			})}})
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{title,
		core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: append([]core.Node{editor}, suffix...)}}}
}

func Feedback(cx *core.Scope, key string, message func() string) core.Text {
	text := Line(cx, message, typography.Caption)
	text.TestID = key
	text.Role = core.RoleStatus
	text.MaxLines = 0
	text.Style = core.Style{MinHeight: core.Pt(18)}
	return text
}
