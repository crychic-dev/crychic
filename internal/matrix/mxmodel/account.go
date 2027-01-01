// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/id"
)

// OwnDeviceInfo summarizes one of the current account's Matrix devices.
type OwnDeviceInfo struct {
	DeviceID    id.DeviceID
	DisplayName string
	LastSeenIP  string
	LastSeen    time.Time
	IsCurrent   bool
	Verified    bool
	TrustState  id.TrustState
	Fingerprint string
}

// UserDeviceInfo summarizes an encryption device belonging to a Matrix user.
type UserDeviceInfo struct {
	DeviceID    id.DeviceID
	Name        string
	Fingerprint string
	Verified    bool
	TrustState  id.TrustState
}

// UserEncryptionInfo summarizes a user's cross-signing, TOFU, and device verification status.
type UserEncryptionInfo struct {
	DevicesTracked bool
	MasterKey      string
	FirstMasterKey string
	UserTrusted    bool
	KeyChanged     bool
	Devices        []UserDeviceInfo
	Errors         []string
}
