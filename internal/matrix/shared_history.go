// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

// RoomHistorySharing reports whether messages sent in roomID now may later be
// readable by members invited after them. Only encrypted rooms qualify: their
// keys follow invites only when the history is shared, while other rooms show
// their history to whoever the server lets read it.
func (s *Service) RoomHistorySharing(roomID id.RoomID) mxmodel.HistorySharing {
	if s == nil || roomID == "" || !s.isRoomEncrypted(context.Background(), roomID) {
		return mxmodel.HistorySharing{}
	}
	hv, ok := s.roomState.HistoryVisibility(roomID)
	if !ok {
		return mxmodel.HistorySharing{}
	}
	// A room without the event has the spec's default, shared.
	return mxmodel.HistorySharing{Shared: hv.Value == "" || hv.Value.SharedHistory(), EventID: hv.EventID}
}
