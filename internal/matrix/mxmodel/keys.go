// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"

	"maunium.net/go/mautrix/id"
)

// CallKeyLength is the m.per_member key size; MSC4195 asks for at least 32 bytes.
const CallKeyLength = 32

// CallKey is a media key a member shared, verified against its membership.
type CallKey struct {
	UserID   id.UserID
	DeviceID id.DeviceID
	MemberID string
	Index    int
	Key      []byte
}

// CallObserver hears about changes to a room's call members or keys.
type CallObserver func(roomID id.RoomID)

// ErrNoCallKeyRecipients means no other member's device could be found.
var ErrNoCallKeyRecipients = errors.New("no call member devices to share the key with")
