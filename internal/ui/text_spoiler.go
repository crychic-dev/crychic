// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

type textSpoilerKey struct {
	room            id.RoomID
	message, source string
	index           int
}

type maskedRun struct {
	key    textSpoilerKey
	reason string
}

// Number nested spoilers even while their parents are masked, so opening
// one never changes which other spans the room session has revealed.
func (a *App) maskedDocument(m *state.Message, doc textview.Document) textview.Document {
	key := textSpoilerKey{room: m.RoomID, message: chatMessageKey(m), source: m.FormattedBody}
	var mask maskedRun
	return mapDocumentInlines(doc, func(runs []textview.Inline) []textview.Inline {
		return mapInlineTree(runs, func(in textview.Inline, recurse func([]textview.Inline) []textview.Inline) []textview.Inline {
			switch v := in.(type) {
			case textview.Spoiler:
				key.index++
				outer := mask
				if outer.key.index == 0 && !a.revealedText.Get(key) {
					mask = maskedRun{key, v.Reason}
				}
				content := recurse(v.Content)
				mask = outer
				return content
			case textview.Span:
				v.Content = recurse(v.Content)
				return []textview.Inline{v}
			case textview.Break:
				return []textview.Inline{v}
			}
			if mask.key.index == 0 {
				return []textview.Inline{in}
			}
			return []textview.Inline{textview.Custom{Name: "spoiler", Data: mask, Content: []textview.Inline{in}}}
		})
	})
}

// Keep the original glyphs for shaping and wrapping. The hidden run owns
// all input: a link or inline picture can only act on a subsequent press.
func (a *App) maskedSpan(view textview.TextView, c textview.Custom, mask maskedRun, reveal func(core.PressEvent)) core.Span {
	var span core.Span
	switch in := c.Content[0].(type) {
	case textview.Custom:
		span = view.CustomSpan(in)
	case textview.Code:
		span.Content = in.Code
		span.StyleFunc = func() core.Style { return view.StyleOf(textview.PartCode) }
	case textview.Keyboard:
		span.Content = in.Text
		span.StyleFunc = func() core.Style { return view.StyleOf(textview.PartKeyboard) }
	case textview.Math:
		span.Attachment = core.Func(func(cx *core.Scope) core.Node { return a.renderFormula(cx, in) })
	default:
		span.Content = textview.PlainText(c.Content)
	}
	var tip core.Node
	if mask.reason != "" {
		tip = view.SpoilerTooltip(mask.reason)
	}
	style := func() core.Style {
		st := span.Style
		if span.StyleFunc != nil {
			st = st.Merge(span.StyleFunc())
		}
		bar := view.StyleOf(textview.PartSpoiler)
		st.Background = bar.Background
		st.CornerRadius = bar.CornerRadius
		st.Color = core.SetColor(bar.Background.Faded(0))
		st.TextDecoration = core.TextDecorationNone
		st.Cursor = core.CursorPointer
		st.Hover = &core.Style{Background: bar.Background.Faded(0.86)}
		return st
	}
	out := core.Span{Content: span.Content, StyleFunc: style, OnPress: reveal, Tooltip: tip, Selectable: core.SelectableOff}
	if span.Attachment != nil {
		out.Attachment = core.View{StyleFunc: style, OnPress: reveal, Tooltip: tip, Children: []core.Node{
			core.View{Style: core.Style{Opacity: core.Alpha(0), PointerEvents: core.PointerEventsNone}, Children: []core.Node{span.Attachment}},
		}}
	}
	return out
}

var textDissolve = core.MustCompileShader(`package main
var Progress float
var Center vec2
func Fragment(dst vec4, pos vec2) vec4 {
	uv := pos / rectSize()
	old := image0At(uv * image0Size())
	next := image1At(uv * image1Size())
	grain := fract(52.982 * fract(dot(floor(pos), vec2(0.06711056, 0.00583715))))
	delay := min(0.45, distance(pos, Center) * 0.003) + 0.12 * grain
	return mix(old, next, smoothstep(delay, delay+0.43, Progress))
}
`)

func (a *App) withTextSpoilers(view textview.TextView, msgAt func() *state.Message) core.Node {
	return core.Show{
		When: func() bool { m := msgAt(); return m != nil && state.HasSpoilerMarkup(m.FormattedBody) },
		Else: func(*core.Scope) core.Node { return view },
		Then: func(cx *core.Scope) core.Node {
			origin := core.NewSignal(cx, core.Point{})
			presses := core.NewSignal(cx, 0)
			masked := view
			masked.DocumentFunc = func() textview.Document {
				m := msgAt()
				if m == nil {
					return textview.Document{}
				}
				return a.maskedDocument(m, view.DocumentFunc())
			}
			masked.CustomSpan = func(c textview.Custom) core.Span {
				run, ok := c.Data.(maskedRun)
				if !ok {
					return view.CustomSpan(c)
				}
				return a.maskedSpan(view, c, run, func(ev core.PressEvent) {
					if !cx.Env().ReduceMotion() && (a.chatView == nil || !a.chatView.IsMotionHeld()) {
						origin.Set(ev.Position)
						presses.Set(presses.GetUntracked() + 1)
					}
					a.revealedText.Set(run.key, true)
				})
			}
			return core.ShaderTransition{
				Program: textDissolve, Duration: kit.MotionPopover,
				Value: func() any { return presses.Get() },
				UniformsFunc: func() core.Uniforms {
					pt := origin.Get()
					return core.Uniforms{"Center": []float64{float64(pt.X), float64(pt.Y)}}
				},
				Children: []core.Node{masked},
			}
		},
	}
}
