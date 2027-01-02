// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// RoomSource is what developer mode shows about a room: the servers in it
// and its current state, as stored on this device.
type RoomSource struct {
	// Servers lists the servers of joined members and of published aliases,
	// most joined members first.
	Servers []RoomServer
	// State lists current state events except memberships, by type and state key.
	State []RoomStateEntry
	// Members counts the room's m.room.member events.
	Members int
	// Sticky lists the room's MSC4354 sticky events that have not expired,
	// oldest first.
	Sticky []StickyEvent
}

type RoomServer struct {
	Name   string
	Joined int
	// Alias reports that a published alias of the room lives on this server.
	Alias bool
}

type RoomStateEntry struct {
	Type     string
	StateKey string
	EventID  id.EventID
}
