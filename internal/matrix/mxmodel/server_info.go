// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

type ServerRoomVersion struct {
	Version string
	Stable  bool
}

// ServerCapabilityInfo is what /capabilities and the media config allow this account.
type ServerCapabilityInfo struct {
	ForgetForcedUponLeave bool
	DefaultRoomVersion    string
	// RoomVersions is sorted with numbered versions first, in numeric order.
	RoomVersions    []ServerRoomVersion
	ChangePassword  bool
	SetDisplayName  bool
	SetAvatar       bool
	ThreePIDChanges bool
	// UploadSizeLimit is in bytes, or 0 when unknown.
	UploadSizeLimit int64
}

const (
	ServerContactRoleAdmin    = "m.role.admin"
	ServerContactRoleSecurity = "m.role.security"
)
