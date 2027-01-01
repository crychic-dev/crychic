// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

// Relation places a new message: as a reply, inside a thread, or both.
type Relation struct {
	ReplyTo *state.ReplyRef
	// Thread is the root of the thread the message goes into.
	Thread id.EventID
}
