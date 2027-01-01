// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

var (
	// ErrSpaceChildForbidden means the user may not change the space's rooms.
	ErrSpaceChildForbidden = errors.New("not allowed to change the rooms of this space")
	// ErrInvalidSpaceChild means the room cannot be listed in the space.
	ErrInvalidSpaceChild = errors.New("room cannot be added to this space")
	// ErrSpaceMembersNotAdmitted means the room was listed in the space, but
	// its members still need an invite to join it.
	ErrSpaceMembersNotAdmitted = errors.New("room was added but space members cannot join it")
	// ErrSpaceMembersStillAdmitted means the room was removed from the space,
	// but the space's members can still join it without an invite.
	ErrSpaceMembersStillAdmitted = errors.New("room was removed but space members can still join it")
)
