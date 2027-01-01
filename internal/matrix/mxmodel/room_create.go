// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"

	"maunium.net/go/mautrix/id"
)

var (
	ErrRoomNameRequired      = errors.New("room name is required")
	ErrRoomCreationUncertain = errors.New("room creation outcome is unknown")
	// ErrAddToSpaceFailed means the room was created but could not be
	// listed in its space.
	ErrAddToSpaceFailed = errors.New("room was created but not added to the space")
)

// CreateRoomOptions describes a group room or a space. Public controls joining
// permission. Encrypted is ignored for a space, which holds no messages.
type CreateRoomOptions struct {
	Name      string
	Topic     string
	Public    bool
	Encrypted bool
	// Space creates a space instead of a room.
	Space bool
	// Parent lists the new room in this space. A room that is not public can
	// then be joined by the space's members without an invite.
	Parent id.RoomID
}
