// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// HistorySharing says whether keys for messages in a room may be shared with
// members invited later (MSC4268).
type HistorySharing struct {
	// Shared is true in an encrypted room whose history visibility lets
	// invited members read earlier messages.
	Shared bool
	// EventID is the history visibility event that decided Shared, empty when
	// the room has none.
	EventID id.EventID
}
