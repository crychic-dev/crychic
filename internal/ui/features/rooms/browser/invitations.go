// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"cmp"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

func Invitations(cx *core.Scope, invites []state.Invite) []Row {
	rows := make([]Row, 0, len(invites))
	for _, i := range invites {
		name := cmp.Or(i.Name, string(i.RoomID))
		summary := locales.InviteRoomSubtitle(cx)
		switch {
		case i.IsSpace:
			summary = locales.NotifInviteSpace(cx)
		case i.IsDirect:
			summary = locales.InviteDirectSubtitle(cx)
		case i.Inviter != "":
			summary = locales.InviteInvitedBy(cx, cmp.Or(i.InviterName, string(i.Inviter)))
		}
		rows = append(rows, Row{ID: i.RoomID, Name: name, Abbr: cmp.Or(i.Abbr, initial(name)), Preview: summary, Space: i.IsSpace, Invite: i})
	}
	return rows
}

func Invitation(cx *core.Scope, read func() state.Invite, close func()) core.Node {
	title := func() string { i := read(); return locales.InviteRowLabel(cx, cmp.Or(i.Name, string(i.RoomID))) }
	text := func(value func(state.Invite) string) core.Text {
		return core.Text{ContentFunc: func() string { return value(read()) }, Selectable: core.SelectableOn, StyleFunc: func() core.Style {
			s := core.Style{Color: gtk.Colors(cx).Text, FontSize: typography.Body.Size()}
			if value(read()) == "" {
				s.Display = core.DisplayNone
			}
			return s
		}}
	}
	return gtk.Dialog(cx, "invitation", func() bool { return read().RoomID != "" }, close, title,
		gtk.Line(cx, title, typography.Heading),
		core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1)}, Children: []core.Node{
			text(func(i state.Invite) string { return string(i.RoomID) }),
			text(func(i state.Invite) string {
				if i.Inviter == "" {
					return ""
				}
				return locales.InviteInvitedBy(cx, string(i.Inviter))
			}),
			text(func(i state.Invite) string { return i.Topic }),
			text(func(i state.Invite) string { return i.Reason }),
		}}, gtk.Action(cx, "close-invitation", func() string { return locales.CommonClose(cx) }, close))
}
