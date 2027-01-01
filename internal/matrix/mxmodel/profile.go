// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// UserProfile holds the remote profile fields resolved for a user.
type UserProfile struct {
	DisplayName string
	AvatarMXC   id.ContentURIString
	BannerMXC   id.ContentURIString
	TimeZone    string
	Bio         UserBio
	Pronouns    string
}

// DirectoryUser is one user found in the homeserver's user directory.
type DirectoryUser struct {
	UserID      id.UserID
	DisplayName string
	AvatarMXC   id.ContentURIString
}
