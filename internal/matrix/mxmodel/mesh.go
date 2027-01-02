// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/rtcwire"
)

// MeshPeer is the authenticated device of a call member on the other end of a
// full mesh connection.
type MeshPeer struct {
	UserID   id.UserID
	DeviceID id.DeviceID
	MemberID string
}

// MeshSignal is a full mesh to-device message whose sender passed every
// MSC4575 check apart from seq ordering and the current connection.
type MeshSignal struct {
	Kind rtcwire.MeshKind
	From MeshPeer
	Msg  rtcwire.MeshMessage
}

// MeshHandler receives full mesh signals on the sync goroutine; it must not block.
type MeshHandler func(MeshSignal)

// ErrMeshPeerUnavailable means a member's full mesh device could not be authenticated.
var ErrMeshPeerUnavailable = errors.New("call member's device cannot be verified")
