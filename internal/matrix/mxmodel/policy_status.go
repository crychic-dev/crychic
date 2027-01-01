// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// RoomPolicyServer is the policy server a room names in its MSC4284
// m.room.policy state, which checks every event sent to the room.
type RoomPolicyServer struct {
	// Server is the policy server's server name.
	Server string
	// Key is the policy server's ed25519 signing key.
	Key id.Ed25519
}
