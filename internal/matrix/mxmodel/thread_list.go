// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/state"
)

// ThreadListItem is one thread of a room's thread list.
type ThreadListItem struct {
	Root    *state.Message
	Summary state.ThreadSummary
}
