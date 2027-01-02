// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// editorTextPopup shows the dialog build describes for a layer of text.
type editorTextPopup func(initial editorLayer, build func(cx *core.Scope, value func() editorLayer, dismiss func()) kit.PopupSpec)

// editImageText asks for the text of the layer at index, or of a new one when
// index is negative.
func editImageText(present editorTextPopup, editor *core.Signal[imageEditor], index int) {
	e := editor.GetUntracked()
	initial := editorLayer{color: e.color}
	if index >= 0 {
		initial = e.layers[index]
	}
	present(initial, func(cx *core.Scope, value func() editorLayer, dismiss func()) kit.PopupSpec {
		text := core.NewSignal(cx, value().text)
		ink := core.NewSignal(cx, value().color)
		busy := core.NewSignal(cx, false)
		errText := core.NewSignal(cx, "")
		empty := func() bool { return strings.TrimSpace(text.Get()) == "" }
		submit := func() {
			if empty() || busy.Get() {
				return
			}
			layer := value()
			layer.text, layer.color = text.Get(), ink.Get()
			busy.Set(true)
			renderEditorText(cx, layer, func(pixels *image.RGBA) {
				if !busy.GetUntracked() {
					return
				}
				busy.Set(false)
				if pixels == nil {
					errText.Set(locales.EditorTextFailed(cx))
					return
				}
				current := editor.GetUntracked()
				if current.original == e.original && current.version == e.version {
					size := current.pixels.Rect.Size()
					if index < 0 {
						layer.scale = min(0.15*float64(min(size.X, size.Y))/float64(pixels.Rect.Dy()), 0.9*float64(size.X)/float64(pixels.Rect.Dx()))
					} else {
						// Long strings may have been rasterized at a lower resolution.
						layer.scale *= float64(layer.pixels.Rect.Dy()) / float64(pixels.Rect.Dy())
					}
					layer.pixels = pixels
					current.putLayer(index, layer)
					editor.Set(current)
				}
				dismiss()
			})
		}
		label := func() string { return locales.EditorToolText(cx) }
		ref := new(core.Ref)
		cancel := func() { busy.Set(false); dismiss() }
		input := core.Input{
			TestID: "image-editor-input", Ref: ref, LabelFunc: label,
			Value: text.Get, OnChange: text.Set, AutoFocus: true, MaxLength: 256,
			OnSubmit: func(string) { submit() },
			Style: core.Style{
				Height: core.Pt(kit.Pt(cx, 36)), Padding: kit.EdgesXY(kit.Pt(cx, 8), 0), CornerRadius: kit.Pt(cx, 6),
				Background: theme.ColorField, FontSize: kit.Pt(cx, 14), Color: theme.ColorText,
			},
		}
		return kit.PopupSpec{
			TitleFunc: label, Width: kit.Pt(cx, 400),
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					cancel()
				}
			},
			Body: []core.Node{core.View{
				Style: core.Style{Padding: core.All(kit.Pt(cx, 16)), Gap: kit.Pt(cx, 12)},
				Children: []core.Node{
					kit.TextInputMenu(cx, kit.TextInputMenuOptions{Ref: ref}, input),
					core.View{Style: core.Style{Direction: core.Row, Gap: kit.Pt(cx, 8)}, Children: editorSwatches(cx, ink.Get, ink.Set)},
					kit.InlineError(cx, errText),
				},
			}},
			Footer: []core.Node{
				kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonRegular, cancel),
				kit.WithTestID(kit.CompactButtonBusy(cx, func() string { return locales.ModalSave(cx) }, kit.ButtonSuggested, empty, busy.Get, submit), "image-editor-apply"),
			},
		}
	})
}

// Shape and rasterize once with the platform's fallback fonts. Preview and
// export then use the very same glyphs, including color emoji.
func renderEditorText(cx *core.Scope, l editorLayer, done func(*image.RGBA)) {
	d := cx.NewDrawing()
	font := core.Font{Size: 96, Weight: core.FontWeightSemibold, Language: cx.Env().Locale()}
	metrics := d.TextMetrics(l.text, font)
	const pad = 12
	width := math.Ceil(float64(metrics.Width) + 2*pad)
	height := math.Ceil(float64(max(metrics.LineHeight, metrics.Ascent+metrics.Descent)) + 2*pad)
	d.SetFillColor(core.RGB(editorColorSwatches[l.color].Hex)).FillText(l.text, pad, pad+metrics.Ascent, font)
	cx.RenderDrawing(d, core.Size{Width: core.Points(width), Height: core.Points(height)}, min(2, 4096/width), func(img image.Image, err error) {
		if err != nil {
			done(nil)
			return
		}
		pixels, _ := img.(*image.RGBA)
		done(pixels)
	})
}
