// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
)

// roomHistorySharing reports whether members invited to roomID later may read
// messages sent there now (MSC4268). It tracks sync, so the hints follow
// history visibility changes.
func (a *App) roomHistorySharing(roomID id.RoomID) mxmodel.HistorySharing {
	a.observeRoomList()
	a.observeService()
	if roomID == "" {
		return mxmodel.HistorySharing{}
	}
	if a.historySharingFn != nil {
		return a.historySharingFn(roomID)
	}
	if a.matrix == nil {
		return mxmodel.HistorySharing{}
	}
	return a.matrix.RoomHistorySharing(roomID)
}

// inviteHistoryHint tells the user, before they invite or approve someone,
// that the invitee may read earlier messages in roomID.
func (a *App) inviteHistoryHint(roomID func() id.RoomID, text func() string) core.Node {
	return core.Show{
		When: func() bool { return a.roomHistorySharing(roomID()).Shared },
		Then: func(*core.Scope) core.Node {
			return core.View{
				TestID: "invite-history-sharing",
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        a.uiPt(8),
				},
				Children: []core.Node{
					core.Icon{
						SVG:   lucide.Eye(),
						Style: core.Style{FontSize: a.uiPt(13), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
					},
					core.Text{
						ContentFunc: text,
						Style:       core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: a.uiPt(12.5), Color: theme.ColorTextMuted},
					},
				},
			}
		},
	}
}
