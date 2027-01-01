// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// RoomEmotePackStatus describes an MSC2545 pack published in a room and whether
// it is currently watched globally by the user.
type RoomEmotePackStatus struct {
	StateKey  string
	Name      string
	AvatarMXC id.ContentURIString
	Count     int
	Watched   bool
}
