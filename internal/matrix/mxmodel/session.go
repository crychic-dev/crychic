// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// CallMember is a member joined to a call, with the SFU it publishes on, if any.
type CallMember struct {
	UserID   id.UserID
	DeviceID id.DeviceID
	MemberID string
	SFU      CallSFU
	// FullMesh is set when the member publishes over MSC4575 full mesh.
	FullMesh bool
}
