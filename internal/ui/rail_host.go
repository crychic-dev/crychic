// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/state"
	"crychic/internal/ui/rail"
	"slices"

	"maunium.net/go/mautrix/id"
)

func (a *App) railHost() rail.Host {
	return rail.Host{
		Spaces: func() []state.Space {
			return readRoomList(a, func(st *state.Store) []state.Space { return slices.Clone(st.Spaces) })
		},
		Invites: func() []state.Invite {
			a.observeInvites()
			if a.store == nil {
				return nil
			}
			return a.store.SpaceInvites()
		},
		Selected:       a.selectedSpace,
		SelectedInvite: a.selectedInvite,
		Select:         a.selectSpace,
		SelectInvite:   a.selectInvite,
		Reorder:        a.reorderTopLevelSpaceThen,
		CanCreate:      func() bool { return !a.isGuestAccount() },
		Create:         func() { a.openCreateRoom(createRoomTarget{Space: true}) },
		Join:           a.openRoomDirectory,
		OpenDetails:    a.openDetails,
		Report:         func(spaceID id.RoomID) { a.openReportRoom(spaceID, true) },
		ReadBusy:       a.spaceReadBusy,
		MarkReadMenu:   a.spaceMarkReadMenu,
		DisplayName:    a.spaceDisplayName,
		InviteAvatar:   a.inviteAvatarMXC,
		Avatar:         a.adwAvatar,
		Toast:          a.showToast,
	}
}
