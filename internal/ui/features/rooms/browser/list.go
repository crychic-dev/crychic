// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/components/avatar"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type Visit struct {
	Child  bool
	Scope  state.RoomScope
	Name   string
	Parent *Visit
}

func (v Visit) Title(cx *core.Scope) string {
	switch v.Scope.Kind {
	case state.ScopeAll:
		return locales.NavigationAll(cx)
	case state.ScopeDirect:
		return locales.SpaceDMs(cx)
	default:
		return cmp.Or(v.Name, string(v.Scope.SpaceID))
	}
}

func (v *Visit) Contains(room id.RoomID) bool {
	for ; v != nil; v = v.Parent {
		if v.Scope.SpaceID == room {
			return true
		}
	}
	return false
}

type Model struct {
	Pictures    avatar.Cache
	Visible     func() bool
	Picture     func(Row) id.ContentURIString
	Invitations func() []state.Invite
	Inspect     func(state.Invite)
	Visit       *core.Signal[*Visit]
	Spaces      func() []state.Space
	Query       func(scope state.RoomScope, search bool) state.RoomList
	Active      func() id.RoomID
	Open        func(id.RoomID, id.EventID)
	WatchDraft  func(state.TimelineTarget, func(string)) func()
}

func (m Model) Roots() []Visit {
	roots := []Visit{{Scope: state.RoomScope{Kind: state.ScopeDirect}}}
	for _, space := range m.Spaces() {
		if space.Kind == state.SpaceMatrix {
			roots = append(roots, Visit{Scope: state.RoomScope{Kind: state.ScopeSpace, SpaceID: space.ID}, Name: space.Name})
		}
	}
	return roots
}

type Row struct {
	Invite                           state.Invite
	ID                               id.RoomID
	Name, Abbr, Preview, Count, Time string
	Space                            bool
	Match                            id.EventID
}

func matches(query string, fields ...string) bool {
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func Project(cx *core.Scope, v *Visit, list state.RoomList, search string) []Row {
	var rows []Row
	query := strings.ToLower(strings.TrimSpace(search))
	for _, rooms := range [][]*state.Room{list.Spaces, list.Rooms} {
		for _, r := range rooms {
			if r.IsSpace && v.Contains(r.ID) {
				continue
			}
			name := cmp.Or(r.Name, string(r.CanonicalAlias), string(r.ID))
			row := Row{ID: r.ID, Name: name, Abbr: cmp.Or(r.Abbr, initial(name)), Space: r.IsSpace}
			preview := r.Preview
			if preview.Kind == state.PreviewRedacted || preview.Kind == state.PreviewDecryptionError {
				preview = state.MessagePreview{}
			}
			if query != "" {
				// A room name can match alongside a message. Prefer the
				// latest matching event, even for a contact or room hit.
				recent, loaded := list.Recent[r.ID]
				if loaded {
					// A cached summary may predate an edit or redaction.
					preview = state.MessagePreview{}
				}
				for i, msg := range recent {
					match := matches(query, msg.Body, msg.Name, string(msg.Sender))
					if i == 0 || match {
						preview = state.MessagePreview{Text: msg.Body, SenderName: cmp.Or(msg.Name, string(msg.Sender))}
					}
					if match {
						row.Match = msg.Event
						break
					}
				}
				if row.Match == "" && !matches(query, name, string(r.ID), string(r.CanonicalAlias), string(r.DMUserID), preview.SenderName, preview.Text) {
					continue
				}
			}
			if r.IsSpace {
				row.Preview = locales.SpaceOpen(cx)
			} else {
				row.Preview = cmp.Or(preview.Text, locales.SidebarNoMessagesYet(cx))
				if preview.SenderName != "" && r.DMUserID == "" && preview.Text != "" {
					row.Preview = preview.SenderName + ": " + row.Preview
				}
			}
			if n := max(r.UnreadNotifs, r.UnreadMessages); n > 0 {
				row.Count = strconv.Itoa(n)
			} else if r.MarkedUnread {
				row.Count = locales.SidebarChipUnread(cx)
			}
			if !r.SortingTimestamp.IsZero() {
				row.Time = locales.TimeShort(cx, r.SortingTimestamp)
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return ""
}

type Cell struct {
	measured *avatar.Cell
	pictures avatar.Cache
	uri      func() id.ContentURIString
	Row      func() Row
	Preview  func() string
}

func (m Model) List(cx *core.Scope, rows *core.Memo[[]Row], searching func() bool, height core.Points, render func(*core.Scope, Cell) core.Node) core.List {
	view := avatar.NewViewport(cx)
	return core.List{TestID: "rooms", Ref: &view.Ref, OnViewableItemsChange: view.Changed, Style: gtk.Fill(), EstimatedSize: height, MaxCells: 16,
		Count: func() int { return len(rows.Get()) }, Key: func(i int) any {
			r := rows.Get()[i]
			if r.Invite.RoomID != "" {
				return r.Invite
			}
			return r.ID
		},
		RowType: func(i int) any { return rows.Get()[i].Invite.RoomID != "" },
		Empty: gtk.ListNotice(cx, func() string {
			if searching() {
				return locales.NavigationNoMatches(cx)
			}
			return locales.NavigationNoRooms(cx)
		}),
		Row: func(cx *core.Scope, slot core.ListRow) core.Node {
			row := core.NewMemo(cx, func() Row {
				if i := slot.Index(); i >= 0 && i < len(rows.Get()) {
					return rows.Get()[i]
				}
				return Row{}
			})
			key := core.NewMemo(cx, func() id.RoomID { return row.Get().ID })
			draft := core.NewSignal(cx, "")
			cx.Effect(func() {
				room := key.Get()
				draft.Set("")
				if room != "" && slot.Type() != true {
					cx.Cleanup(m.WatchDraft(state.TimelineTarget{Room: room}, draft.Set))
				}
			})
			preview := func() string {
				if d := draft.Get(); d != "" && !searching() {
					return locales.NavigationDraft(cx, d)
				}
				return row.Get().Preview
			}
			var down Row
			var origin *Visit
			cell := view.Cell(cx, slot)
			target := "browser-room"
			if slot.Type() == true {
				target = "browser-invitation"
			}
			selected := func() bool { return slot.Type() != true && key.Get() != "" && m.Active() == key.Get() }
			content := render(cx, Cell{measured: cell, pictures: m.Pictures, Row: row.Get, Preview: preview, uri: func() id.ContentURIString {
				if !m.Visible() {
					return ""
				}
				return m.Picture(row.Get())
			}})
			mark := core.View{StyleFunc: func() core.Style {
				style := core.Style{Position: core.Absolute, Left: core.Pt(3), Top: core.Pt(10), Bottom: core.Pt(10), Width: core.Pt(3), CornerRadius: 2, Background: gtk.Colors(cx).Focus}
				if !selected() {
					style.Display = core.DisplayNone
				}
				return style
			}}
			return base.Button{TestID: target, Ref: &cell.Ref, OnLayout: cell.Layout, LabelFunc: func() string { return strings.TrimSpace(row.Get().Name + " " + row.Get().Count + " " + preview()) },
				Selected:    selected,
				OnPressDown: func(core.PressEvent) { down, origin = row.Get(), m.Visit.Get() },
				OnPress: func(core.PressEvent) {
					r := row.Get()
					captured, visit := down, origin
					down, origin = Row{}, nil
					if r.ID == "" || !m.Visible() || visit != nil && (m.Visit.Get() != visit || captured.ID != r.ID || captured.Match != r.Match || captured.Invite != r.Invite) {
						return
					}
					if r.Invite.RoomID != "" {
						m.Inspect(r.Invite)
						return
					}
					if r.Space {
						parent := m.Visit.Get()
						if !parent.Contains(r.ID) {
							m.Visit.Set(&Visit{Child: true, Scope: state.RoomScope{Kind: state.ScopeSpace, SpaceID: r.ID}, Name: r.Name, Parent: parent})
						}
					} else {
						m.Open(r.ID, r.Match)
					}
				},
				StyleFunc: func() core.Style {
					s := gtk.Flat(cx)
					s.MinHeight = core.Pt(height)
					s.Padding = core.Symmetric(6, 9)
					s.AlignItems = core.AlignStretch
					return s
				}, Children: []core.Node{content, mark}}
		}}
}

func (c Cell) Portrait(edge core.Points) core.Node {
	return avatar.Portrait{Edge: edge, Cell: c.measured, Cache: c.pictures, URI: c.uri, Initial: func() string { return c.Row().Abbr }}
}

func Pair(cx *core.Scope, left func() string, right core.Node, size typography.Role) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 6}, Children: []core.Node{gtk.Line(cx, left, size), right}}
}

func (c Cell) Time(cx *core.Scope) core.Node {
	return gtk.Line(cx, func() string { return c.Row().Time }, typography.Caption)
}

func (c Cell) Unread(cx *core.Scope) core.Node {
	return core.Text{TestID: "room-unread", ContentFunc: func() string { return c.Row().Count }, StyleFunc: func() core.Style {
		if c.Row().Count == "" {
			return core.Style{Display: core.DisplayNone}
		}
		p := gtk.Colors(cx)
		return core.Style{FontSize: typography.Caption.Size(), Background: p.Unread, Color: p.UnreadText, Padding: core.Symmetric(1, 6), CornerRadius: 12}
	}}

}
