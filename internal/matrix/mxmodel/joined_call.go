// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

// JoinedCall describes this device's membership in a room's call.
type JoinedCall struct {
	// SlotClosed is closed when the room's call slot closes, which ends the call.
	SlotClosed chan struct{}
	// LoggedOut is closed when the account logs out, which ends the call.
	LoggedOut chan struct{}
	RoomID    id.RoomID
	MemberID  string
	UserID    id.UserID
	DeviceID  id.DeviceID
	SFU       CallSFU
	// FullMesh is set when this device publishes over MSC4575 full mesh.
	FullMesh bool
	// FullMeshRelayOnly forces full mesh peer connections through TURN relays.
	FullMeshRelayOnly bool
	// InitialTurn holds TURN credentials fetched while joining when relay-only is enabled.
	InitialTurn *mautrix.RespTurnServer
}

// HasSFU reports whether this device publishes on a LiveKit SFU.
func (c *JoinedCall) HasSFU() bool { return c.SFU.URL != "" }

// SFUKey identifies an SFU by its URL.
func (c *JoinedCall) SFUKey(sfu CallSFU) string { return strings.TrimRight(sfu.URL, "/") }
