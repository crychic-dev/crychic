// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// DirectoryRoom is one public room listed by a room directory.
type DirectoryRoom struct {
	RoomID        id.RoomID
	Alias         id.RoomAlias
	Name          string
	Topic         string
	AvatarMXC     id.ContentURIString
	Members       int
	JoinRule      event.JoinRule
	IsSpace       bool
	WorldReadable bool
	Joined        bool
	// Via names the server that listed the room when searched through a
	// remote directory, empty for the user's own homeserver.
	Via string
}

// DirectoryPage is one page of a room directory search. NextBatch is empty on
// the last page.
type DirectoryPage struct {
	Rooms     []DirectoryRoom
	NextBatch string
	Total     int
}
