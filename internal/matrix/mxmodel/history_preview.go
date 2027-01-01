// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"

	"crychic/internal/state"
)

// ErrHistoryPreviewDenied reports that a room's history can only be read by
// its members.
var ErrHistoryPreviewDenied = errors.New("room history is only visible to members")

// HistoryPreview is a page of a room's history read without joining the room.
type HistoryPreview struct {
	// Messages are oldest first.
	Messages []*state.Message
	// Older continues to the page before Messages; empty once the start of
	// the visible history is reached.
	Older string
}

// HistoryPreviewAllowed reports whether a room the user has not joined may
// let them read its history. Only world_readable history is visible to
// non-members; when the room's setting is unknown the server decides.
func HistoryPreviewAllowed(worldReadable, known bool) bool {
	return worldReadable || !known
}
