// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"net/url"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// Cautions show as lines of this height above a message's text.
const (
	cautionLineHeight core.Points = 18
	cautionGap        core.Points = 4
)

// cautionCache holds the cautions of formatted bodies, as row height
// estimates read them for every unmeasured row on each timeline update.
var cautionCache = struct {
	sync.Mutex
	byBody map[string]mxmodel.Caution
}{byBody: map[string]mxmodel.Caution{}}

// cautionCacheMax bounds the cache: it starts over once this full.
const cautionCacheMax = 1024

// messageCautions returns the ways m's formatted body may mislead.
func messageCautions(m *state.Message) mxmodel.Caution {
	if !isFormattedMessage(m) {
		return 0
	}
	cautionCache.Lock()
	defer cautionCache.Unlock()
	c, ok := cautionCache.byBody[m.FormattedBody]
	if !ok {
		c = matrix.Cautions(m.FormattedBody)
		if len(cautionCache.byBody) >= cautionCacheMax {
			clear(cautionCache.byBody)
		}
		cautionCache.byBody[m.FormattedBody] = c
	}
	return c
}

// cautionsHeight is the height the cautions of m take above its text.
func cautionsHeight(windowScale float32, m *state.Message, textScale float32) core.Points {
	c := messageCautions(m)
	n := 0
	for ; c != 0; c &= c - 1 {
		n++
	}
	if n == 0 {
		return 0
	}
	return core.Points(n)*messagePt(windowScale, cautionLineHeight, textScale) + kit.ScalePt(cautionGap, windowScale)
}

// cautionContrast is the least contrast of caution lines with the view:
// WCAG's floor for small text, as they are 12.5 points.
const cautionContrast = 4.5

// cautionColor is the theme's yellow, darkened or lightened just enough
// to read at cautionContrast on the view, as Latte's is too pale.
func (a *App) cautionColor() core.Color {
	p := a.roles()
	return theme.Readable(p.Warning, p.View, cautionContrast)
}

// messageCautionsNode shows what in the message at msgAt may mislead, a
// line for each kind, above its text.
func (a *App) messageCautionsNode(cx *core.Scope, msgAt func() *state.Message) core.Node {
	cautions := core.NewMemo(cx, func() mxmodel.Caution {
		if m := msgAt(); m != nil && showMessageBodyText(m) {
			return messageCautions(m)
		}
		return 0
	})
	line := func(kind mxmodel.Caution, label func() string) core.Node {
		return core.View{
			StyleFunc: func() core.Style {
				if cautions.Get()&kind == 0 {
					return core.Style{Display: core.DisplayNone}
				}
				return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), MinHeight: core.Pt(a.chatTextPt(kit.Pt(cx, cautionLineHeight)))}
			},
			Children: []core.Node{
				core.Icon{
					SVG: lucide.TriangleAlert(),
					StyleFunc: func() core.Style {
						return core.Style{FontSize: kit.Pt(cx, 13), Color: a.cautionColor(), FlexShrink: core.NoShrink}
					},
				},
				core.Text{
					ContentFunc: label,
					StyleFunc: func() core.Style {
						return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12.5)), LineHeight: a.chatTextPt(kit.Pt(cx, cautionLineHeight)), Color: a.cautionColor(),
							FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}
					},
				},
			},
		}
	}
	return core.View{
		TestID: "message-cautions",
		StyleFunc: func() core.Style {
			if cautions.Get() == 0 {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{Margin: core.Edges{Bottom: kit.Pt(cx, cautionGap)}}
		},
		Children: []core.Node{
			line(matrix.CautionDisguisedLink, func() string { return locales.For(cx).MsgCautionDisguisedLink() }),
			line(matrix.CautionFakeMention, func() string { return locales.For(cx).MsgCautionFakeMention() }),
			line(matrix.CautionExternalImage, func() string { return locales.For(cx).MsgCautionExternalImage() }),
		},
	}
}

// linkConfirm is a link whose text shows another address than it opens,
// awaiting the reader's choice.
type linkConfirm struct {
	Shown, URL string
}

// openMessageLink opens rawURL, a link in a message showing shown, after
// asking when shown is a disguise.
func (a *App) openMessageLink(cx *core.Scope, shown, rawURL string) {
	if mxmodel.DisguisedLink(shown, rawURL) {
		a.openLinkConfirm(linkConfirm{Shown: strings.TrimSpace(shown), URL: rawURL})
		return
	}
	cx.OpenURL(rawURL, nil)
}

// linkDestination is what a link to rawURL opens, as a reader knows it:
// its site, or the address of a mailto link.
func linkDestination(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return rawURL
	}
	if u.Host != "" {
		return u.Host
	}
	if u.Opaque != "" {
		addr, _, _ := strings.Cut(u.Opaque, "?")
		return addr
	}
	return rawURL
}

// openLinkConfirm asks before opening a disguised link, naming where it
// really goes.
func (a *App) openLinkConfirm(initial linkConfirm) {
	if initial.URL == "" {
		return
	}
	presentPopup(a, "link-confirm", initial, func(cx *core.Scope, target func() linkConfirm, dismiss func()) adwPopupSpec {
		open := func() {
			t := target()
			dismiss()
			if t.URL != "" {
				cx.OpenURL(t.URL, nil)
			}
		}
		return adwPopupSpec{
			TitleFunc: func() string { return locales.LinkConfirmTitle(cx) },
			Width:     kit.Pt(cx, 380),
			Body: []core.Node{
				core.View{
					Style: core.Style{Padding: core.All(kit.Pt(cx, 16)), Gap: kit.Pt(cx, 10)},
					Children: []core.Node{
						core.Text{
							ContentFunc: func() string {
								t := target()
								return locales.LinkConfirmBody(cx, truncateRunes(t.Shown, 64))
							},
							Style: core.Style{FontSize: kit.Pt(cx, 13.5), LineHeight: kit.Pt(cx, 20), Color: theme.ColorText},
						},
						core.Text{
							ContentFunc: func() string { return truncateRunes(target().URL, 200) },
							Selectable:  core.SelectableOn,
							StyleFunc: func() core.Style {
								return core.Style{FontFamily: a.effectiveMonoFontFamily(), FontSize: kit.Pt(cx, 12.5), LineHeight: kit.Pt(cx, 18), Color: a.roles().TextSecondary}
							},
						},
					},
				},
			},
			Footer: []core.Node{
				a.adwCompactButton(cx, func() string { return locales.CommonCancel(cx) }, adwButtonRegular, dismiss),
				a.adwCompactButton(cx, func() string {
					return locales.MsgOpenTarget(cx, linkDestination(target().URL))
				}, adwButtonRegular, open),
			},
		}
	})
}
