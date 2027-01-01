// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// MutualRoom holds resolved display metadata for a room shared with another user.
type MutualRoom struct {
	RoomID      id.RoomID
	Name        string
	Abbr        string
	AvatarMXC   id.ContentURIString
	ColorIndex  int
	IsSpace     bool
	IsDM        bool
	IsEncrypted bool
}

// MutualRoomsResult holds the resolved mutual rooms shared with a user.
type MutualRoomsResult struct {
	Rooms        []MutualRoom
	TotalCount   int
	FromFallback bool
}
