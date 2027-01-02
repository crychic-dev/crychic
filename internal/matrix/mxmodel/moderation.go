// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// RoomModerationCaps describes the current user's moderation permissions in a room.
type RoomModerationCaps struct {
	OwnPowerLevel         int
	OwnIsCreator          bool
	SendThreshold         int
	InviteLevel           int
	KickLevel             int
	BanLevel              int
	PowerLevelsEventLevel int
	CanInvite             bool
	CanKick               bool
	CanBan                bool
	CanChangePowerLevels  bool
	CanNotifyRoom         bool
	// CanRedactMembers is whether a kick or ban may also redact the target's messages.
	CanRedactMembers bool
}

// CanKickUser reports whether the current user can kick a member at targetLevel.
func (c RoomModerationCaps) CanKickUser(targetLevel int) bool {
	return c.CanKick && c.OwnPowerLevel > targetLevel
}

// CanBanUser reports whether the current user can ban a member at targetLevel.
func (c RoomModerationCaps) CanBanUser(targetLevel int) bool {
	return c.CanBan && c.OwnPowerLevel > targetLevel
}

// CanChangeUserLevel reports whether the current user can change a member's power level.
func (c RoomModerationCaps) CanChangeUserLevel(targetLevel int) bool {
	return c.CanChangePowerLevels && c.OwnPowerLevel > targetLevel
}

// BannedMember describes a user currently banned from a room.
type BannedMember struct {
	UserID      id.UserID
	DisplayName string
	Abbr        string
	AvatarMXC   id.ContentURIString
	ColorIndex  int
	Reason      string
}

type InviteHistoryNotice string

const (
	HistoryNoEligibleDevices = InviteHistoryNotice("no_eligible_devices")
	HistoryShareFailed       = InviteHistoryNotice("sharing_failed")
)
