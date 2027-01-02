// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

// roomAccountDataSourceTarget is the room account data list open in
// developer mode.
type roomAccountDataSourceTarget struct {
	RoomID id.RoomID
}

func (a *App) openRoomAccountDataSource(roomID id.RoomID) {
	presentSourceList(a, "room-account-data-source", &roomAccountDataSourceTarget{RoomID: roomID}, sourceListSpec[roomAccountDataSourceTarget, mxmodel.AccountDataSource]{
		TestID: "room-account-data-source-list",
		Title:  func(cx *core.Scope, _ *roomAccountDataSourceTarget) string { return locales.DetailsRoomAccountData(cx) },
		Loader: func(target *roomAccountDataSourceTarget) func(context.Context) (*mxmodel.AccountDataSource, error) {
			svc := a.matrix
			rid := target.RoomID
			return func(ctx context.Context) (*mxmodel.AccountDataSource, error) {
				return a.getRoomAccountDataSource(ctx, svc, rid)
			}
		},
		Items: func(_ *core.Scope, _ *roomAccountDataSourceTarget, src *mxmodel.AccountDataSource) []sourceListItem {
			return a.accountDataSourceItems(src)
		},
		Empty: func(cx *core.Scope, _ *roomAccountDataSourceTarget) string {
			return locales.DetailsRoomAccountDataNone(cx)
		},
	})
}

func (a *App) getRoomAccountDataSource(ctx context.Context, svc backend.Service, roomID id.RoomID) (*mxmodel.AccountDataSource, error) {
	if a.getRoomAccountDataFn != nil {
		return a.getRoomAccountDataFn(ctx, roomID)
	}
	if svc == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return svc.GetRoomAccountDataSource(ctx, roomID)
}
