// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// RoomSettingsCaps reports which room settings the current user can modify.
type RoomSettingsCaps struct {
	CanEditName        bool
	CanEditTopic       bool
	CanEditAvatar      bool
	CanEditBanner      bool
	CanEditJoinRule    bool
	CanEditGuestAccess bool
	CanEditAliases     bool
	CanEditVisibility  bool
	CanEditPowerLevels bool
	CanUpgrade         bool
	// CanSetPolicyServer is permission to name the room's MSC4284 policy
	// server.
	CanSetPolicyServer bool
}

// CanEditAny reports whether the current user can change any room setting.
func (c RoomSettingsCaps) CanEditAny() bool {
	return c.CanEditName || c.CanEditTopic || c.CanEditAvatar ||
		c.CanEditJoinRule || c.CanEditGuestAccess || c.CanEditAliases || c.CanEditVisibility ||
		c.CanEditPowerLevels || c.CanUpgrade || c.CanSetPolicyServer
}
