// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/id"
)

// MessageSource holds inspectable metadata and pretty-printed event JSON for
// the Message Properties / View Source dialog.
type MessageSource struct {
	EventID        id.EventID
	RoomID         id.RoomID
	Sender         id.UserID
	SenderName     string
	KeySharedBy    id.UserID
	PrevSender     id.UserID
	PrevSenderName string
	EventType      string
	Timestamp      time.Time
	Encrypted      bool
	SessionID      id.SessionID
	DecryptedJSON  string
	OriginalJSON   string
	MatrixToLink   string
}
