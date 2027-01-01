// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	localSearchDebounce  = 150 * time.Millisecond
	serverSearchDebounce = 400 * time.Millisecond
)

// messageSearch keeps the last hits visible while the next query debounces.
type messageSearch struct {
	hits    *core.Signal[[]state.SearchHit]
	loading *core.Signal[bool]
	errText *core.Signal[string]
	// next continues the server's results, "" when there are no more.
	next *core.Signal[string]

	run func(from string)
}

func (a *App) newMessageSearch(cx *core.Scope, plan func() searchPlan, scope func() messageScope, order func() mxmodel.SearchOrder) *messageSearch {
	m := &messageSearch{
		hits:    core.NewSignalFunc[[]state.SearchHit](cx, nil, nil),
		loading: core.NewSignal(cx, false),
		errText: core.NewSignal(cx, ""),
		next:    core.NewSignal(cx, ""),
	}
	fetch := &paletteFetch{cx: cx}
	cx.Cleanup(func() { fetch.start(0, nil) })
	cx.Effect(func() {
		p := plan()
		var sc messageScope
		var ord mxmodel.SearchOrder
		var onServer bool
		if p.messages {
			sc = scope()
			ord = order()
			onServer = p.serverEligible() && a.publicRoomSearchOnServer(p.publicRoom)
		}
		cx.Untrack(func() {
			m.next.Set("")
			svc := a.matrix
			if !p.messages || svc == nil || sc.filtered && len(sc.rooms) == 0 {
				fetch.start(0, nil)
				m.run = nil
				m.hits.Set(nil)
				m.errText.Set("")
				m.loading.Set(false)
				return
			}
			search := svc.SearchLocal
			delay := localSearchDebounce
			if onServer {
				search = svc.SearchServer
				delay = serverSearchDebounce
			}
			m.run = func(from string) {
				wait := delay
				if p.text == "" || from != "" {
					wait = 0
				}
				m.loading.Set(true)
				m.errText.Set("")
				fetch.start(wait, func(ctx context.Context, post func(func())) {
					page, err := search(ctx, p.text, sc.rooms, p.sender, ord, from)
					post(func() {
						m.loading.Set(false)
						if err != nil {
							if from == "" {
								m.hits.Set(nil)
							}
							m.errText.Set(locales.ModalSearchFailed(cx, a.inlineMatrixError(locales.For(cx), err)))
							return
						}
						hits := page.Hits
						if from != "" {
							hits = append(append([]state.SearchHit(nil), m.hits.GetUntracked()...), hits...)
						}
						m.hits.Set(hits)
						m.next.Set(page.NextBatch)
					})
				})
			}
			m.run("")
		})
	})
	return m
}

// more loads the next page of hits.
func (m *messageSearch) more() {
	if from := m.next.GetUntracked(); from != "" && !m.loading.GetUntracked() && m.run != nil {
		m.run(from)
	}
}

// openSearchHit shows the message h found in its room.
func (a *App) openSearchHit(h state.SearchHit) {
	a.routeRoom(roomDestination{roomID: h.RoomID, eventID: h.EventID})
}

// searchHitSpans is the text of h, with the words searched for in the
// primary text color and semibold.
func (a *App) searchHitSpans(h state.SearchHit) []core.Span {
	if len(h.Snippet) == 0 {
		return []core.Span{{Content: h.Body}}
	}
	spans := make([]core.Span, 0, len(h.Snippet))
	for _, p := range h.Snippet {
		span := core.Span{Content: p.Text}
		if p.Hit {
			span.Style = core.Style{FontWeight: core.FontWeightSemibold, Color: theme.ColorText}
		}
		spans = append(spans, span)
	}
	return spans
}

// searchHitRow shows a message found by a search: its sender and time over
// its text, and its room when the scope spans multiple rooms.
func (a *App) searchHitRow(cx *core.Scope, item func() state.SearchHit, withRoom func() bool) core.Node {
	header := []core.Node{
		core.Text{
			ContentFunc: func() string { return item().SenderName },
			MaxLines:    1,
			Style:       core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
		},
	}
	header = append(header, core.Show{When: withRoom, Then: func(*core.Scope) core.Node {
		return core.Text{
			ContentFunc: func() string { return item().RoomName },
			MaxLines:    1,
			Style:       core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
		}
	}})
	header = append(header,
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Text{
			ContentFunc: func() string { return formatSidebarTimestamp(locales.For(cx), item().Timestamp) },
			MaxLines:    1,
			Style:       core.Style{FlexShrink: core.NoShrink, FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextMuted},
		},
	)
	return core.View{
		Style: core.Style{Direction: core.Row, Gap: kit.Pt(cx, 10), FlexGrow: 1, MinWidth: core.Pt(0)},
		Children: []core.Node{
			a.adwAvatar(cx,
				func() id.ContentURIString { return item().SenderAvatarMXC },
				func() string { return item().SenderAbbr },
				func() int { return item().SenderColorIdx },
				kit.Pt(cx, 32), kit.Pt(cx, 999), kit.Pt(cx, 13)),
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 3)},
				Children: []core.Node{
					core.View{
						Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
						Children: header,
					},
					core.Text{
						SpansFunc:     func() []core.Span { return a.searchHitSpans(item()) },
						MaxLines:      8,
						EllipsizeMode: core.EllipsizeTail,
						Style:         core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary},
					},
				},
			},
		},
	}
}
