// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// RoomView belongs to one pane of this account. Hidden panes still pin their room.
type RoomView struct {
	PaneID  string
	RoomID  id.RoomID
	Visible bool
	Reading bool
}
