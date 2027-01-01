// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// TypingSource identifies one composer within a room. The zero value belongs to SetTyping.
type TypingSource struct {
	PaneID string
	Thread id.EventID
}
