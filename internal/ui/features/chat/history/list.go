// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"cmp"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/application/timeline"
	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/components/avatar"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type message struct {
	Avatar                    id.ContentURIString
	Name, Initial, Time, Text string
	Own, Update               bool
}

type Feed struct {
	Background func() Background
	Pictures   avatar.Cache
	Available  func() bool
	Reader     *timeline.Reader
	Snapshot   func() *state.TimelineSnapshot
	Move       func() *timeline.Movement
	Earlier    func()
	Save       func(*state.TimelineView, *state.TimelineSnapshot, state.Reading)
}

func (f Feed) List(cx *core.Scope) core.Node {
	viewport := avatar.NewViewport(cx)
	ref := &viewport.Ref
	r := f.Reader
	count := func() int {
		if s := f.Snapshot(); s != nil {
			return s.Index.Len()
		}
		return 0
	}
	r.Reflow()
	cx.Effect(func() {
		snap := f.Snapshot()
		move := f.Move()
		if snap == nil || move == nil || snap.Initial {
			return
		}
		cx.RequestAnimationFrame(func(time.Time) {
			if r.Pending() != move || r.Snapshot() != snap {
				return
			}
			p, ok := move.Resolve()
			if !ok {
				return
			}
			if p.End {
				ref.ScrollToEnd(false)
			} else if i, found := snap.Index.Find(p.Event); found {
				ref.ScrollToIndexAt(i, 0, core.Points(p.Offset), false)
			}
		})
	})
	show := core.NewMemo(cx, func() bool { return f.Background != nil && f.Background().visible() })
	list := core.List{Ref: ref, OnViewableItemsChange: viewport.Changed, TestID: "history", StyleFunc: func() core.Style {
		s := gtk.Fill()
		if !show.Get() {
			s.Background = gtk.Colors(cx).Reading
		}
		return s
	}, EstimatedSize: 60, MaxCells: 24,
		Count: count, Key: func(i int) any { return f.Snapshot().Index.At(i).EventID },
		RowType:   func(i int) any { return attributed(f.Snapshot().Index, i) },
		Alignment: core.ListAlignEnd, MaintainVisibleContentPosition: &core.VisibleContentPosition{},
		OnLoadMoreAtStart: f.Earlier, LoadMoreAtStartThreshold: 0.25,
		OnScrollDragStart: func(core.ScrollEvent) { r.Interrupt() },
		OnScroll: func(e core.ScrollEvent) {
			snap := f.Snapshot()
			if snap == nil || e.Stale || snap.Initial || r.Pending() != nil {
				return
			}
			pos, ok := ref.ListPosition()
			if !ok || pos.Index < 0 || pos.Index >= snap.Index.Len() {
				return
			}
			entry := snap.Index.At(pos.Index)
			offset := -float32(pos.Offset)
			end := e.Offset.Y+e.Size.Height >= e.ContentSize.Height-1
			if !r.Record(snap, entry.EventID, offset, end) || !entry.Confirmed() {
				return
			}
			// A native offset alone is not evidence of reading. Store only
			// the local anchor, never a receipt or a through-event.
			p, ok := r.Reading(snap, state.Reading{Anchor: entry.EventID, Offset: offset})
			if ok {
				f.Save(r.View(), snap, p)
			}
		},
		Empty: core.View{StyleFunc: func() core.Style { return core.Style{Background: gtk.Colors(cx).Reading} }, Children: []core.Node{gtk.ListNotice(cx, func() string {
			if s := f.Snapshot(); s != nil && s.Initial {
				return locales.ChatLoadingEarlier(cx)
			}
			return locales.ChatNoMessagesTitle(cx)
		})}},
		Row: func(cx *core.Scope, slot core.ListRow) core.Node {
			head := slot.Type().(bool)
			msg := core.NewMemo(cx, func() message { return f.project(cx, slot.Index(), head) })
			cell := viewport.Cell(cx, slot)
			row := core.View{Ref: &cell.Ref, OnLayout: cell.Layout, StyleFunc: func() core.Style {
				return rowStyle(msg.Get(), head)
			}}
			bubble := core.View{TestID: "bubble", StyleFunc: func() core.Style {
				return bubbleStyle(cx, msg.Get(), head, show.Get())
			}}
			if head {
				portrait := avatar.Portrait{Cell: cell, Cache: f.Pictures, Edge: 36, Initial: func() string { return msg.Get().Initial }, URI: func() id.ContentURIString {
					if !f.Available() || !r.Current() {
						return ""
					}
					return msg.Get().Avatar
				}}
				row.Children = []core.Node{portrait.Render(cx)}
				bubble.Children = []core.Node{core.Text{MaxLines: 2, Spans: []core.Span{
					{ContentFunc: func() string { return msg.Get().Name }, StyleFunc: func() core.Style {
						s := typography.Heading.Style()
						s.Color = gtk.Colors(cx).Text
						return s
					}},
					{ContentFunc: func() string { return "\u2002" + msg.Get().Time }, StyleFunc: func() core.Style {
						s := typography.Caption.Style()
						s.Color = gtk.Colors(cx).Secondary
						return s
					}},
				}}}
			}
			text := core.Text{TestID: "message", ContentFunc: func() string { return msg.Get().Text }, Selectable: core.SelectableOn, StyleFunc: func() core.Style {
				p := gtk.Colors(cx)
				return core.Style{FontSize: typography.Body.Size(), Color: p.Text, SelectionColor: p.Range}
			}}
			bubble.Children = append(bubble.Children, text)
			row.Children = append(row.Children, bubble)
			return row
		}}
	return core.View{StyleFunc: func() core.Style {
		s := gtk.Fill()
		s.Overflow = core.Hidden
		s.Background = gtk.Colors(cx).Reading
		return s
	}, Children: []core.Node{
		core.Show{When: show.Get, Then: func(cx *core.Scope) core.Node { return decoration(cx, f.Background) }}, list,
	}}
}

// A cell has one shape throughout its lifetime. The list reuses group
// heads separately, without mounting a hidden portrait on every message.
func attributed(index *state.TimelineIndex, i int) bool {
	e := index.At(i)
	if e.Status || i == 0 {
		return !e.Status
	}
	prev := index.At(i - 1)
	return prev.Status || prev.Sender != e.Sender || e.Time.Sub(prev.Time) > 5*time.Minute || prev.Time.YearDay() != e.Time.YearDay()
}

func (f Feed) project(cx *core.Scope, i int, head bool) message {
	s := f.Snapshot()
	if s == nil || i < 0 || i >= s.Index.Len() {
		return message{}
	}
	item, ok := f.Reader.Item(s, i)
	if !ok || item.Message == nil {
		return message{}
	}
	m := item.Message
	e := s.Index.At(i)
	name := cmp.Or(m.SenderName, string(m.Sender))
	msg := message{Own: e.Own, Update: e.Status}
	if head {
		msg.Avatar, msg.Name, msg.Time = m.SenderAvatarMXC, name, locales.TimeShort(cx, m.Timestamp)
		msg.Initial = m.SenderAbbr
		if msg.Initial == "" {
			for _, ch := range strings.TrimPrefix(name, "@") {
				msg.Initial = strings.ToUpper(string(ch))
				break
			}
		}
	}
	switch {
	case m.IsRedacted:
		msg.Text = locales.MsgDeletedGeneric(cx)
	case m.DecryptionError != "":
		msg.Text = locales.MsgUnableToDecrypt(cx)
	case m.IsStatus && m.StatusKind == state.StatusMemberJoined:
		msg.Text = locales.StatusMemberJoined(cx, name)
	case m.IsStatus && m.StatusKind == state.StatusMemberLeft:
		msg.Text = locales.StatusMemberLeft(cx, name)
	default:
		msg.Text = cmp.Or(m.Body, locales.CommonUnavailable(cx))
	}
	return msg
}
