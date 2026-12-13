// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/application/rooms"
	"pingwink/internal/state"
	"pingwink/internal/ui/features/rooms/browser"
)

func (a Account) invitations() []state.Invite {
	a.Revision()
	return append(a.Store.SpaceInvites(), a.Store.InvitesForSpace(state.SpaceIDHome, state.RoomKindAll)...)
}

// Re-read policy and membership when the measured cell is admitted and
// again before publishing pixels, even before the next store notification.
func (a Account) browserPicture(r browser.Row) id.ContentURIString {
	a.Revision()
	if !a.Available() {
		return ""
	}
	if r.Invite.RoomID != "" {
		if !a.InvitePictures() {
			return ""
		}
		i, ok := currentInvitation(a.Store, r.Invite)
		if !ok {
			return ""
		}
		if i.AvatarMXC == "" && i.IsDirect {
			return i.InviterAvatarMXC
		}
		return i.AvatarMXC
	}
	var uri id.ContentURIString
	a.Store.WithRLock(func(s *state.Store) {
		if room := s.Rooms[r.ID]; room != nil && room.IsSpace == r.Space {
			uri = room.AvatarMXC
		}
	})
	return uri
}

func currentInvitation(st *state.Store, i state.Invite) (state.Invite, bool) {
	return rooms.Invitation(st, i.RoomID, i.Inviter, i.ReceivedAt, i.IsSpace, rooms.ViewInvitation)
}

func invitationPreview(cx *core.Scope, a Account, selected *core.Signal[state.Invite]) core.Node {
	close := func() { selected.Set(state.Invite{}) }
	cx.Effect(func() {
		i := selected.Get()
		if i.RoomID == "" {
			return
		}
		a.Revision()
		next, ok := currentInvitation(a.Store, i)
		if !ok || !a.Available() {
			close()
			return
		}
		selected.Set(next)
	})
	return browser.Invitation(cx, selected.Get, close)
}
