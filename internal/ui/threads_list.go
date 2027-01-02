// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"slices"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// threadsSupported reports whether the server can list the room's threads.
func (a *App) threadsSupported() bool {
	a.observeService()
	return a.matrix != nil && a.matrix.SupportsThreadList()
}

// threadsPaneBody lists the selected room's threads, newest activity first,
// with filters for unread threads and for the threads the user took part in.
func (a *App) threadsPaneBody(cx *core.Scope) core.Node {
	participated := core.NewSignal(cx, false)
	unreadOnly := core.NewSignal(cx, false)
	items := core.NewSignalFunc(cx, []mxmodel.ThreadListItem(nil), func(x, y []mxmodel.ThreadListItem) bool {
		return slices.EqualFunc(x, y, func(p, q mxmodel.ThreadListItem) bool {
			return p.Root == q.Root && p.Summary == q.Summary
		})
	})
	nextBatch := ""
	loading := core.NewSignal(cx, false)
	failed := core.NewSignal(cx, false)
	var gen uint64

	load := func(rid id.RoomID, mine bool, from string) {
		if a.matrix == nil || rid == "" {
			return
		}
		gen++
		myGen := gen
		loading.Set(true)
		failed.Set(false)
		svc := a.matrix
		go func() {
			page, err := svc.ListThreads(context.Background(), rid, mine, from)
			cx.Post(func() {
				if myGen != gen {
					return
				}
				loading.Set(false)
				if err != nil {
					failed.Set(true)
					return
				}
				nextBatch = page.NextBatch
				if from == "" {
					items.Set(page.Items)
				} else {
					items.Set(append(append([]mxmodel.ThreadListItem(nil), items.GetUntracked()...), page.Items...))
				}
			})
		}()
	}
	cx.Effect(func() {
		rid := a.selectedRoom.Get()
		mine := participated.Get()
		cx.Untrack(func() {
			items.Set(nil)
			nextBatch = ""
			load(rid, mine, "")
		})
	})
	loadMore := func() {
		if nextBatch == "" || loading.GetUntracked() {
			return
		}
		load(a.selectedRoom.GetUntracked(), participated.GetUntracked(), nextBatch)
	}
	unreadOf := func(root id.EventID) state.UnreadCounts {
		rid := a.selectedRoom.Get()
		return readThreads(a, func(st *state.Store) state.UnreadCounts {
			return st.ThreadUnread[rid][root]
		})
	}
	shown := func() []mxmodel.ThreadListItem {
		all := items.Get()
		if !unreadOnly.Get() {
			return all
		}
		rid := a.selectedRoom.Get()
		return readThreads(a, func(st *state.Store) []mxmodel.ThreadListItem {
			unread := st.ThreadUnread[rid]
			filtered := make([]mxmodel.ThreadListItem, 0, min(len(all), len(unread)))
			for _, it := range all {
				if unread[it.Root.EventID].Messages != 0 {
					filtered = append(filtered, it)
				}
			}
			return filtered
		})
	}
	// The server cannot filter by unread, so the unread filter pages on
	// until every locally unread thread is listed.
	cx.Effect(func() {
		if !unreadOnly.Get() || loading.Get() {
			return
		}
		rid := a.selectedRoom.Get()
		listed := make(map[id.EventID]bool)
		for _, it := range items.Get() {
			listed[it.Root.EventID] = true
		}
		missing := readThreads(a, func(st *state.Store) bool {
			for root, c := range st.ThreadUnread[rid] {
				if c.Messages > 0 && !listed[root] {
					return true
				}
			}
			return false
		})
		if missing {
			cx.Untrack(loadMore)
		}
	})

	statusText := func(text func() string) core.Node {
		return core.View{
			Style: core.Style{AlignItems: core.AlignCenter, Padding: kit.EdgesXY(kit.Pt(cx, 16), kit.Pt(cx, 24))},
			Children: []core.Node{
				core.Text{
					ContentFunc: text,
					Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted},
				},
			},
		}
	}

	return core.View{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), Padding: kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 8)), FlexShrink: core.NoShrink},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							kit.ToggleGroup(cx,
								kit.ToggleOption{
									LabelFunc: func() string { return locales.ThreadsFilterAll(cx) },
									Active:    func() bool { return !participated.Get() && !unreadOnly.Get() },
									OnPress:   func() { participated.Set(false); unreadOnly.Set(false) },
								},
								kit.ToggleOption{
									LabelFunc: func() string { return locales.ThreadsFilterUnread(cx) },
									Active:    unreadOnly.Get,
									OnPress:   func() { participated.Set(false); unreadOnly.Set(true) },
								},
								kit.ToggleOption{
									LabelFunc: func() string { return locales.ThreadsFilterMine(cx) },
									Active:    participated.Get,
									OnPress:   func() { participated.Set(true); unreadOnly.Set(false) },
								},
							),
						},
					},
					kit.IconButton(cx, lucide.CheckCheck, func() string { return locales.ThreadsMarkAllRead(cx) }, nil, func() {
						if a.matrix == nil {
							return
						}
						rid := a.selectedRoom.GetUntracked()
						go a.matrix.MarkThreadsRead(context.Background(), rid)
					}),
				},
			},
			core.Scroll{
				Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				OnScroll: func(ev core.ScrollEvent) {
					if ev.ContentSize.Height-ev.Offset.Y-ev.Size.Height < kit.Pt(cx, 200) {
						loadMore()
					}
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 4)), Gap: kit.Pt(cx, 2)},
						Children: []core.Node{
							core.Each(shown, func(it mxmodel.ThreadListItem) string { return string(it.Root.EventID) },
								func(icx *core.Scope, item func() mxmodel.ThreadListItem, _ func() int) core.Node {
									return a.threadListRow(icx, item, func() state.UnreadCounts { return unreadOf(item().Root.EventID) })
								}),
							core.Show{
								When: loading.Get,
								Then: func(*core.Scope) core.Node {
									return core.View{
										Style: core.Style{AlignItems: core.AlignCenter, Padding: kit.EdgesXY(0, kit.Pt(cx, 12))},
										Children: []core.Node{
											nsui.Spinner{Size: kit.Pt(cx, 16), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().TextMuted }},
										},
									}
								},
							},
							core.Show{
								When: func() bool { return failed.Get() && !loading.Get() },
								Then: func(cx *core.Scope) core.Node {
									return core.View{
										Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), Padding: kit.EdgesXY(kit.Pt(cx, 16), kit.Pt(cx, 24))},
										Children: []core.Node{
											statusText(func() string { return locales.ThreadsLoadFailed(cx) }),
											kit.PillButton(cx, func() string { return locales.ThreadsRetry(cx) }, kit.ButtonRegular, func() {
												load(a.selectedRoom.GetUntracked(), participated.GetUntracked(), nextBatch)
											}),
										},
									}
								},
							},
							core.Show{
								When: func() bool { return !loading.Get() && !failed.Get() && len(shown()) == 0 },
								Then: func(cx *core.Scope) core.Node {
									return statusText(func() string {
										switch {
										case participated.Get():
											return locales.ThreadsEmptyMine(cx)
										case unreadOnly.Get():
											return locales.ThreadsEmptyUnread(cx)
										}
										return locales.ThreadsEmpty(cx)
									})
								},
							},
						},
					},
				},
			},
		},
	}
}

// threadListRow shows a thread root and its latest reply, and opens the
// thread when pressed.
func (a *App) threadListRow(cx *core.Scope, item func() mxmodel.ThreadListItem, unreadAt func() state.UnreadCounts) core.Node {
	root := func() *state.Message { return item().Root }
	latest := func() state.ReplyRef { return item().Summary.Latest }
	rootText := func() string {
		m := root()
		_, text := format.MessagePreview(locales.For(cx), mxmodel.BuildMessagePreview(m, a.selfUserID(), false))
		return text
	}
	return core.View{
		LabelFunc: rootText,
		OnPress: func(core.PressEvent) {
			m := root()
			if a.rightPopup.GetUntracked() == "threads" {
				a.closeMobilePopupInstant(func() { a.rightPopup.Set("") })
			}
			a.openThread(m.RoomID, m.EventID)
		},
		Style: core.Style{
			Direction:    core.Row,
			Gap:          kit.Pt(cx, 10),
			Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 8)),
			CornerRadius: kit.Pt(cx, 8),
			Cursor:       core.CursorPointer,
			Hover:        &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			a.adwAvatar(cx,
				func() id.ContentURIString { return root().SenderAvatarMXC },
				func() string { return root().SenderAbbr },
				func() int { return root().SenderColorIdx },
				kit.Pt(cx, 32), kit.Pt(cx, 999), kit.Pt(cx, 13)),
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 3)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return root().SenderName },
								MaxLines:    1,
								Style:       core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
							},
							core.Text{
								ContentFunc: func() string { return formatSidebarTimestamp(locales.For(cx), item().Summary.LatestAt) },
								MaxLines:    1,
								Style:       timestampStyle(cx),
							},
						},
					},
					a.richPreviewTextView(
						func() (textview.Document, []state.PreviewThumb) {
							msgs := locales.For(cx)
							p := a.roles()
							rt := root()
							prev := mxmodel.BuildMessagePreview(rt, a.selfUserID(), false)
							_, text := format.MessagePreview(msgs, prev)
							return a.messagePreviewDoc(rt.RoomID, rt.EventID, prev, text, p.Sidebar, p.TextSecondary)
						},
						2,
						func() core.Style {
							return core.Style{FontSize: kit.Pt(cx, 13), Color: a.roles().TextSecondary}
						},
						kit.Pt(cx, 16),
					),
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), Margin: core.Edges{Top: kit.Pt(cx, 2)}},
						Children: []core.Node{
							core.Show{
								When: func() bool { return unreadAt().Messages > 0 },
								Then: func(*core.Scope) core.Node { return a.threadUnreadDot(unreadAt) },
							},
							core.Text{
								ContentFunc: func() string {
									sum := item().Summary
									return threadReplyCountText(cx, &sum)
								},
								MaxLines: 1,
								Style:    core.Style{FlexShrink: core.NoShrink, FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
							},
							core.Text{
								ContentFunc: func() string {
									ref := latest()
									if ref.EventID == "" {
										return ""
									}
									return format.ReplySenderName(locales.For(cx), &ref)
								},
								MaxLines: 1,
								Style:    core.Style{FlexShrink: core.NoShrink, MaxWidth: core.Pt(kit.Pt(cx, 120)), FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary},
							},
							core.Text{
								ContentFunc: func() string {
									ref := latest()
									if ref.EventID == "" {
										return ""
									}
									return format.ReplyRefSnippet(locales.For(cx), &ref)
								},
								MaxLines: 1,
								Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
							},
						},
					},
				},
			},
		},
	}
}
