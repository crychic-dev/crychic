// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// sourceDoc is raw protocol data shown in the source dialog.
type sourceDoc struct {
	Title string
	Body  string
}

func (a *App) openSource(title, body string) {
	presentPopup(a, "source-doc", &sourceDoc{Title: title, Body: body}, func(cx *core.Scope, doc func() *sourceDoc, dismiss func()) kit.PopupSpec {
		field := func(get func(*sourceDoc) string) func() string {
			return func() string {
				if d := doc(); d != nil {
					return get(d)
				}
				return ""
			}
		}
		titleFn := field(func(d *sourceDoc) string { return d.Title })
		bodyFn := field(func(d *sourceDoc) string { return d.Body })
		return kit.PopupSpec{
			TitleFunc:        titleFn,
			Width:            kit.Pt(cx, 580),
			Height:           kit.Pt(cx, 560),
			MobileFullScreen: true,
			Body: []core.Node{
				core.Scroll{
					Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{
						core.View{
							Style:    core.Style{Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)}},
							Children: []core.Node{a.jsonSourceBlock(bodyFn)},
						},
					},
				},
			},
			Footer: []core.Node{
				kit.CompactButton(cx, func() string { return locales.ModalCopySource(cx) }, kit.ButtonRegular, func() {
					cx.SetClipboard(bodyFn())
					a.showToast(locales.SourceCopied(cx))
				}),
				kit.CompactButton(cx, func() string { return locales.CommonClose(cx) }, kit.ButtonSuggested, dismiss),
			},
		}
	})
}

// jsonSourceBlock shows pretty-printed JSON in a selectable monospace card
// that scrolls sideways instead of wrapping long lines.
func (a *App) jsonSourceBlock(content func() string) core.Node {
	return core.View{
		Style: core.Style{
			CornerRadius: a.uiPt(10),
			Background:   theme.ColorCard,
			BorderWidth:  1,
			BorderColor:  theme.ColorBorder,
			Overflow:     core.Hidden,
		},
		Children: []core.Node{
			core.Scroll{
				Horizontal: true,
				Style:      core.Style{Width: core.Pct(100)},
				Children: []core.Node{
					core.View{
						Selectable: true,
						Style:      core.Style{Padding: core.All(a.uiPt(12)), FlexShrink: core.NoShrink},
						Children: []core.Node{
							core.Text{
								ContentFunc: content,
								Selectable:  core.SelectableOn,
								StyleFunc: func() core.Style {
									p := a.roles()
									return core.Style{
										FontFamily:     a.effectiveMonoFontFamily(),
										FontSize:       a.uiPt(12),
										LineHeight:     a.uiPt(18),
										Color:          p.Text,
										SelectionColor: p.Selection,
									}
								},
							},
						},
					},
				},
			},
		},
	}
}
