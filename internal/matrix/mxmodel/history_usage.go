// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// HistoryUsage is how many cached message events take how many bytes.
type HistoryUsage struct {
	Count int
	Bytes int64
}

// RoomHistoryUsage is the cached message history of one room.
type RoomHistoryUsage struct {
	RoomID id.RoomID
	HistoryUsage
}

// HistoryCacheUsage breaks locally cached message history down by room.
type HistoryCacheUsage struct {
	Total HistoryUsage
	// Rooms lists rooms with locally cached messages, largest first.
	Rooms []RoomHistoryUsage
}
