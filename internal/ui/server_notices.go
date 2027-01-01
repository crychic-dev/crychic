// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// serverNoticeBanner shows the active notices of the selected server notices
// room: the server notice events pinned in it.
func (a *App) serverNoticeBanner(cx *core.Scope) core.Node {
	notices := func() []state.PinnedMessage {
		_, n := a.splitRoomPins(a.selectedRoom.Get())
		return n
	}
	return core.Each(notices, func(p state.PinnedMessage) id.EventID { return p.EventID }, func(cx *core.Scope, item func() state.PinnedMessage, _ func() int) core.Node {
		limit := func() string {
			l, _ := serverNoticeCard(locales.For(cx), item().ServerNotice)
			return l
		}
		contact := func() string {
			_, c := serverNoticeCard(locales.For(cx), item().ServerNotice)
			return c
		}
		title := func() string {
			if l := limit(); l != "" {
				return l
			}
			return strings.Join(strings.Fields(item().Body), " ")
		}
		return core.View{
			TestID: "server-notice-banner",
			Style: core.Style{
				FlexShrink:  core.NoShrink,
				Direction:   core.Row,
				AlignItems:  core.AlignCenter,
				Padding:     core.Edges{Left: kit.Pt(cx, 12), Top: kit.Pt(cx, 6), Right: kit.Pt(cx, 10), Bottom: kit.Pt(cx, 6)},
				Gap:         kit.Pt(cx, 8),
				Background:  theme.ColorFill,
				Borders:     core.Edges{Bottom: 1},
				BorderColor: theme.ColorHairline,
			},
			Children: []core.Node{
				core.View{
					LabelFunc: func() string { return locales.ChatJumpToServerNotice(cx) },
					Tooltip:   a.tooltipFunc(func() string { return locales.ChatJumpToServerNotice(cx) }),
					OnPress: func(core.PressEvent) {
						if eid := item().EventID; eid != "" {
							a.jumpToMessage(a.selectedRoom.Get(), eid)
						}
					},
					Style: core.Style{
						FlexGrow:     1,
						FlexShrink:   core.Shrink(1),
						MinWidth:     core.Pt(0),
						Direction:    core.Row,
						AlignItems:   core.AlignCenter,
						Gap:          kit.Pt(cx, 10),
						Padding:      kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 3)),
						CornerRadius: kit.Pt(cx, 6),
						Cursor:       core.CursorPointer,
						Hover:        &core.Style{Background: theme.ColorHover},
					},
					Children: []core.Node{
						core.Icon{
							SVG:   lucide.TriangleAlert(),
							Style: core.Style{FontSize: kit.Pt(cx, 16), FlexShrink: core.NoShrink, Color: theme.ColorTextSecondary},
						},
						core.View{
							Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 1},
							Children: []core.Node{
								core.Text{
									ContentFunc: title,
									MaxLines:    1,
									Style:       core.Style{FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
								},
								core.Show{
									When: func() bool { return limit() != "" && item().Body != "" },
									Then: func(cx *core.Scope) core.Node {
										return core.Text{
											ContentFunc: func() string { return strings.Join(strings.Fields(item().Body), " ") },
											MaxLines:    1,
											Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
										}
									},
								},
							},
						},
					},
				},
				core.Show{
					When: func() bool { return contact() != "" },
					Then: func(cx *core.Scope) core.Node {
						return core.View{
							TestID:    "server-notice-banner-contact",
							LabelFunc: func() string { return locales.MsgServerNoticeContactAdmin(cx) },
							Tooltip:   a.tooltipFunc(func() string { return formatLinkHoverTooltip(locales.For(cx), contact()) }),
							OnPress: func(core.PressEvent) {
								if u := contact(); u != "" {
									cx.OpenURL(u, nil)
								}
							},
							Style: core.Style{
								FlexShrink:   core.NoShrink,
								Direction:    core.Row,
								AlignItems:   core.AlignCenter,
								Gap:          kit.Pt(cx, 6),
								Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 5)),
								CornerRadius: kit.Pt(cx, 6),
								Cursor:       core.CursorPointer,
								Hover:        &core.Style{Background: theme.ColorHover},
							},
							Children: []core.Node{
								core.Icon{
									SVGFunc: func() *core.SVG {
										if strings.HasPrefix(strings.ToLower(contact()), "mailto:") {
											return lucide.Mail()
										}
										return lucide.ExternalLink()
									},
									Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextSecondary},
								},
								core.Text{
									ContentFunc: func() string { return locales.MsgServerNoticeContactAdmin(cx) },
									MaxLines:    1,
									Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorAccent},
								},
							},
						}
					},
				},
			},
		}
	})
}
