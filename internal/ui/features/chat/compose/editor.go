// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package compose

import (
	"math"
	"strings"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/application/composer"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
)

type Editor struct {
	Room                     func() string
	Draft                    func() composer.Draft
	Edit                     func(composer.Draft)
	Select                   func(int, int)
	Composition              func(bool)
	Send                     func(formatted bool)
	CanSend, Sending, Failed func() bool
}

func (e Editor) Mount(cx *core.Scope) core.Node {
	ref := new(core.Ref)
	measured := core.NewSignal(cx, core.Points(0))
	composing := false
	submit := func(formatted bool) {
		if !composing && e.CanSend() {
			e.Send(formatted)
		}
	}
	opts := core.KeyOptions{FocusWithin: ref, When: core.KeyAlways}
	cx.OnKeyWith("enter", opts, func() { submit(true) })
	cx.OnKeyWith("ctrl+enter", opts, func() { submit(false) })
	label := func() string { return locales.ChatMessagePlaceholder(cx, e.Room()) }
	input := core.Input{Ref: ref, TestID: "composer", LabelFunc: label, PlaceholderFunc: label,
		Multiline: true, Value: func() string { return e.Draft().Text },
		SelectedRange:       func() core.TextRange { d := e.Draft(); return core.TextRange{Start: d.Anchor, End: d.Caret} },
		OnCompositionChange: func(c core.Composition) { composing = c.Composing; e.Composition(composing) },
		OnSelectionChange:   func(r core.TextRange) { e.Select(r.Start, r.End) },
		OnChange: func(text string) {
			d := e.Draft()
			if text == d.Text {
				return
			}
			d.Text = text
			d.Caret = len(utf16.Encode([]rune(text)))
			d.Anchor = d.Caret
			e.Edit(d)
		},
		OnContentSizeChange: func(s core.Size) { measured.Set(s.Height) },
		StyleFunc: func() core.Style {
			s := gtk.Entry(cx)
			s.FlexGrow = 1
			s.FlexBasis = core.Pt(0)
			line := 20 * core.Points(max(1, cx.Env().FontScale()))
			n := core.Points(strings.Count(e.Draft().Text, "\n") + 1)
			n = max(n, core.Points(math.Ceil(float64(measured.Get()/line))))
			s.Height = core.Pt(min(8*line, max(36, 12+n*line)))
			return s
		}}
	gtk.TrackInput(cx, &input)
	send := gtk.Action(cx, "send", func() string {
		if e.Sending() {
			return locales.MsgSending(cx)
		}
		if e.Failed() {
			return locales.MsgRetrySend(cx)
		}
		return locales.ChatSendMessage(cx)
	}, func() { submit(true) })
	send.Disabled = func() bool { return !e.CanSend() }
	send.Busy = e.Sending
	return core.View{Style: core.Style{Padding: core.All(12), Direction: core.Row, Gap: 6, AlignItems: core.AlignEnd}, Children: []core.Node{input, send}}
}
