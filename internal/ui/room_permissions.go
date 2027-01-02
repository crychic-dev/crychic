// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/permissions"
)

func (a *App) roomPowerLevelsSnapshot(roomID id.RoomID) mxmodel.RoomPowerLevelsSnapshot {
	if a.roomSettingsHooks != nil && a.roomSettingsHooks.getPowerLevels != nil {
		return a.roomSettingsHooks.getPowerLevels(roomID)
	}
	if a.matrix == nil || roomID == "" {
		return mxmodel.RoomPowerLevelsSnapshot{}
	}
	return a.matrix.GetRoomPowerLevels(context.Background(), roomID)
}

func (a *App) updateRoomPowerLevels(ctx context.Context, svc backend.Service, roomID id.RoomID, patch mxmodel.RoomPowerLevelsPatch) error {
	if a.roomSettingsHooks != nil && a.roomSettingsHooks.updatePowerLevels != nil {
		return a.roomSettingsHooks.updatePowerLevels(ctx, roomID, patch)
	}
	if svc == nil {
		return mxerr.ErrClientUnavailable
	}
	return svc.UpdateRoomPowerLevels(ctx, roomID, patch)
}

func (a *App) roomPermissionsSubpage(cx *core.Scope, roomID id.RoomID, isSpace bool) core.Node {
	sections, footer := permissions.Page(cx, permissions.Host{
		Levels: func() mxmodel.RoomPowerLevelsSnapshot { return a.roomPowerLevelsSnapshot(roomID) },
		Updater: func() permissions.UpdateFunc {
			svc := a.matrix
			return func(ctx context.Context, patch mxmodel.RoomPowerLevelsPatch) error {
				return a.updateRoomPowerLevels(ctx, svc, roomID, patch)
			}
		},
		ReadMembers: func(read func([]state.Member)) {
			withMembersStore(a, func(st *state.Store) { read(st.Members[roomID]) })
		},
		ErrorText: func(err error) string { return a.inlineMatrixError(locales.For(cx), err) },
		Toast:     func(text string) { a.showToast(text) },
		OpenUser:  func(cx *core.Scope, user id.UserID) { a.openUserDetails(cx, user, roomID) },
		Avatar: func(cx *core.Scope, member func() state.Member, size, radius, fontSize core.Points) core.Node {
			return a.adwAvatar(
				cx,
				func() id.ContentURIString { return member().AvatarMXC },
				func() string { return member().Abbr },
				func() int { return member().ColorIndex },
				size, radius, fontSize,
			)
		},
	})
	return a.detailsSubpageWithFooter(cx, detailsPagePermissions, isSpace, sections, footer)
}
