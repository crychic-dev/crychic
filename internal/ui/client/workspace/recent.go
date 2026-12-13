// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package workspace

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/features/rooms/browser"
	"pingwink/internal/ui/foundation/typography"
)

func New(cx *core.Scope, m browser.Model, browsing *core.Signal[bool], canSearch func() bool) core.Node {
	query := core.NewSignal(cx, "")
	filter := core.NewMemo(cx, func() string { return strings.TrimSpace(query.Get()) })
	searching := core.NewMemo(cx, func() bool { return filter.Get() != "" })
	type selection struct {
		room  id.RoomID
		event id.EventID
	}
	cursor := core.NewSignal(cx, selection{})
	active := m.Active
	invites := core.NewSignal(cx, false)
	allInvites := core.NewMemoFunc(cx, m.Invitations, slices.Equal[[]state.Invite])
	button := gtk.Action(cx, "invitations", func() string {
		if invites.Get() {
			return locales.InviteBackToRooms(cx)
		}
		return locales.SidebarInvites(cx)
	}, func() { query.Set(""); invites.Set(!invites.Get()) })
	button.Selected = invites.Get
	button.StyleFunc = func() core.Style {
		s := gtk.Flat(cx)
		if !invites.Get() && len(allInvites.Get()) == 0 {
			s.Display = core.DisplayNone
		}
		return s
	}
	search := func() string { return locales.SidebarSearch(cx) }
	var ref core.Ref
	field := core.Input{TestID: "filter", Ref: &ref, LabelFunc: search, PlaceholderFunc: search, Value: query.Get, StyleFunc: func() core.Style { return gtk.Entry(cx) }}
	field.OnFocus = func() { browsing.Set(true) }
	gtk.TrackInput(cx, &field)
	var prior *core.Ref
	cx.Effect(func() {
		if !browsing.Get() {
			prior = nil
			query.Set("")
		}
	})
	cx.OnKeyWith("mod+k", core.KeyOptions{When: core.KeyAlways}, func() {
		if !canSearch() || ref.HoldsFocus() {
			return
		}
		prior = core.FocusedRef(cx)
		browsing.Set(true)
		invites.Set(false)
		ref.Focus()
	})
	closeSearch := func() {
		if !canSearch() {
			return
		}
		query.Set("")
		browsing.Set(false)
		if prior != nil {
			prior.Focus()
			prior = nil
		} else {
			ref.Blur()
		}
	}
	cancel := core.Show{When: func() bool {
		return browsing.Get() && (query.Get() != "" || active() != "")
	}, Then: func(cx *core.Scope) core.Node {
		return gtk.IconAction(cx, "search-back", func() string { return locales.CommonBack(cx) }, lucide.ArrowLeft(), closeSearch)
	}}
	scopes := core.Scroll{TestID: "space-tabs", Horizontal: true, NoShrink: true, Children: []core.Node{
		core.Each(func() []browser.Visit {
			return append([]browser.Visit{{Scope: state.RoomScope{Kind: state.ScopeAll}}}, m.Roots()...)
		},
			func(v browser.Visit) state.RoomScope { return v.Scope }, func(cx *core.Scope, v func() browser.Visit, _ func() int) core.Node {
				b := gtk.Action(cx, "scope", func() string { return v().Title(cx) }, func() {
					if !canSearch() {
						return
					}
					query.Set("")
					next := v()
					for p := m.Visit.Get(); p != nil; p = p.Parent {
						if p.Scope == next.Scope {
							invites.Set(false)
							m.Visit.Set(p)
							return
						}
					}
					invites.Set(false)
					next.Parent = m.Visit.Get()
					m.Visit.Set(&next)
				})
				b.Selected = func() bool { return m.Visit.Get().Scope == v().Scope }
				b.StyleFunc = func() core.Style {
					s := gtk.Flat(cx)
					s.Selected.Background = gtk.Colors(cx).Container
					return s
				}
				b.Children = append(b.Children, core.View{StyleFunc: func() core.Style {
					if !b.Selected() {
						return core.Style{Display: core.DisplayNone}
					}
					return core.Style{Position: core.Absolute, Bottom: core.Pt(3), Width: core.Pt(18), Height: core.Pt(2), CornerRadius: 1, Background: gtk.Colors(cx).Focus}
				}})
				return b
			}),
	}}
	back := core.Dynamic(func(cx *core.Scope) core.Node {
		v := m.Visit.Get()
		if invites.Get() || v.Parent == nil {
			return nil
		}
		return gtk.Action(cx, "scope-back", func() string { return locales.CommonBack(cx) + ": " + v.Parent.Title(cx) }, func() { m.Visit.Set(v.Parent) })
	})
	result := core.NewMemo(cx, func() *state.RoomList {
		list := m.Query(m.Visit.Get().Scope, searching.Get())
		return &list
	})
	rows := core.NewMemoFunc(cx, func() []browser.Row {
		if invites.Get() {
			return browser.Invitations(cx, allInvites.Get())
		}
		return browser.Project(cx, m.Visit.Get(), *result.Get(), filter.Get())
	}, slices.Equal[[]browser.Row])
	m.Active = func() id.RoomID {
		if searching.Get() {
			return cursor.Get().room
		}
		return active()
	}
	list := m.List(cx, rows, searching.Get, 66, room)
	var anchor id.RoomID
	var offset core.Points
	field.OnChange = func(value string) {
		if !searching.Get() && strings.TrimSpace(value) != "" {
			if pos, ok := list.Ref.ListPosition(); ok && pos.Index >= 0 && pos.Index < len(rows.Get()) {
				anchor, offset = rows.Get()[pos.Index].ID, pos.Offset
			}
		}
		cursor.Set(selection{})
		query.Set(value)
	}
	cx.Effect(func() {
		if filter.Get() != "" {
			list.Ref.ScrollToIndex(0, false)
		} else if anchor != "" {
			for i, row := range rows.Get() {
				if row.ID == anchor {
					list.Ref.ScrollToIndexAt(i, 0, -offset, false)
					break
				}
			}
			anchor = ""
		}
	})
	navigate := func(delta int) {
		if !canSearch() || !searching.Get() || invites.Get() {
			return
		}
		results := rows.Get()
		if len(results) == 0 {
			return
		}
		selected := cursor.Get()
		i := slices.IndexFunc(results, func(r browser.Row) bool { return r.ID == selected.room })
		if delta == 0 && selected.room != "" && (i < 0 || results[i].Match != selected.event) {
			return // A refresh removed the selected hit or changed its target.
		}
		i = max(0, min(len(results)-1, i+delta))
		row := results[i]
		if delta == 0 {
			same := active() == row.ID
			m.Open(row.ID, row.Match)
			if !browsing.Get() {
				if same && prior != nil {
					prior.Focus()
				} else {
					ref.Blur()
				}
			}
			return
		}
		cursor.Set(selection{row.ID, row.Match})
		list.Ref.ScrollToIndexAt(i, 0.5, 0, false)
		cx.Announce(row.Name + " " + row.Preview)
	}
	// Keep only the global shortcut registered outside a search visit.
	cx.Effect(func() {
		if !browsing.Get() {
			return
		}
		opts := core.KeyOptions{When: core.KeyAlways, FocusWithin: &ref}
		cx.OnKeyWith("escape", opts, closeSearch)
		cx.OnKeyWith("enter", opts, func() { navigate(0) })
		opts.Repeat = true
		cx.OnKeyWith("down", opts, func() { navigate(1) })
		cx.OnKeyWith("up", opts, func() { navigate(-1) })
	})
	s := gtk.Fill()
	s.Padding = core.All(12)
	s.Gap = 6
	return core.View{TestID: "room-browser", Style: s, Children: []core.Node{core.View{StyleFunc: func() core.Style {
		s := core.Style{Direction: core.Row, Gap: 6}
		if invites.Get() {
			s.Display = core.DisplayNone
		}
		return s
	}, Children: []core.Node{cancel, core.View{Style: gtk.Fill(), Children: []core.Node{field}}}}, button, scopes, back, list}}
}

func room(cx *core.Scope, c browser.Cell) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter}, Children: []core.Node{
		c.Portrait(42),
		core.View{Style: gtk.Fill(), Children: []core.Node{
			browser.Pair(cx, func() string { return c.Row().Name }, c.Time(cx), typography.Heading),
			browser.Pair(cx, c.Preview, c.Unread(cx), typography.Body),
		}},
	}}
}
