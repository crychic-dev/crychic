// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// OwnRoomProfile describes the signed-in user's per-room display name and
// avatar alongside their account-level defaults.
type OwnRoomProfile struct {
	UserID             id.UserID
	DisplayName        string
	AvatarMXC          id.ContentURIString
	AccountDisplayName string
	AccountAvatarMXC   id.ContentURIString
}

// MatchesAccount reports whether this room's profile matches the account's
// default display name and avatar.
func (p OwnRoomProfile) MatchesAccount() bool {
	return p.DisplayName == p.AccountDisplayName && p.AvatarMXC == p.AccountAvatarMXC
}

// EffectiveDisplayName returns the room display name when set, or the user ID.
func (p OwnRoomProfile) EffectiveDisplayName() string {
	if p.DisplayName != "" {
		return p.DisplayName
	}
	return string(p.UserID)
}
