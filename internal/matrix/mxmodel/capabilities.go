// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"slices"
	"strconv"

	"maunium.net/go/mautrix/id"
)

// ServerCapabilities summarizes what the homeserver lets this account do,
// from /capabilities and the media /config endpoint.
type ServerCapabilities struct {
	ForgetForcedUponLeave bool
	Loaded                bool
	CanSetDisplayName     bool
	CanSetAvatar          bool
	CanSetTimeZone        bool
	CanSetBio             bool
	CanSetBanner          bool
	CanSetPronouns        bool
	// CanChangePassword is m.change_password, which defaults to true.
	CanChangePassword bool
	// CanChangeThreePIDs is m.3pid_changes, which defaults to true.
	CanChangeThreePIDs bool
	// CanGetLoginToken is m.get_login_token: the account may create tokens
	// that sign another device in. Unlike the other booleans it defaults to
	// false, as the spec says clients assume it is off when not listed.
	CanGetLoginToken bool
	// DefaultRoomVersion is empty when the server does not advertise
	// m.room_versions. The spec fallback ("1" as the only stable version)
	// would turn every upgrade offer into a downgrade, so none is offered.
	DefaultRoomVersion id.RoomVersion
	StableRoomVersions []id.RoomVersion
	// UploadSizeLimit is the server's m.upload.size in bytes, or 0 when unknown.
	UploadSizeLimit int64
	// PreviewURLEnabled is MSC4452's m.preview_url; servers that do not
	// advertise it are assumed to serve previews.
	PreviewURLEnabled bool
	// DelayedEvents is MSC4140 support for sending events later.
	DelayedEvents DelayedSupport
}

// RoomUpgradeTarget returns the room version to offer when upgrading a room
// currently at version current, following the m.room_versions rules.
func (c ServerCapabilities) RoomUpgradeTarget(current string) (id.RoomVersion, bool) {
	if current == "" {
		current = "1"
	}
	def := c.DefaultRoomVersion
	if def == "" || string(def) == current {
		return "", false
	}
	if !slices.Contains(c.StableRoomVersions, id.RoomVersion(current)) {
		return def, true
	}
	// A stable room is only offered the default when it is a newer numbered version.
	cur, curErr := strconv.Atoi(current)
	next, nextErr := strconv.Atoi(string(def))
	return def, curErr == nil && nextErr == nil && next > cur
}
