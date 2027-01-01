// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// SpaceReadResult counts the rooms a Space read action finished. Failed rooms
// keep their unread state and can be retried by running the action again.
type SpaceReadResult struct {
	MarkedRooms int
	FailedRooms int
}
