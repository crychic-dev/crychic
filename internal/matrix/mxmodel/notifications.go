// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
)

// Notification groups the accepted messages from one sync by room and thread.
// Calls and invitations have no messages.
type Notification struct {
	AccountID          string
	AccountUserID      id.UserID
	AccountDisplayName string
	RoomID             id.RoomID
	// ThreadRoot is the thread the message is in, "" for the main timeline.
	ThreadRoot    id.EventID
	RoomName      string
	RoomAvatarMXC id.ContentURIString
	IsDM          bool
	IsSpace       bool
	IsInvite      bool
	// IsCall announces an invite to the room's call.
	IsCall    bool
	Sender    string // caller or inviter
	AvatarMXC id.ContentURIString
	Sound     bool
	Messages  []NotificationMessage // timeline order, oldest first
}

type NotificationMessage struct {
	EventID    id.EventID
	SenderID   id.UserID
	SenderName string
	Timestamp  time.Time
	AvatarMXC  id.ContentURIString
	Picture    mxmedia.Ref
	Preview    state.MessagePreview
	Encrypted  bool
	Highlight  bool
}

func (n Notification) Latest() NotificationMessage {
	if len(n.Messages) == 0 {
		return NotificationMessage{}
	}
	return n.Messages[len(n.Messages)-1]
}

// NotificationHandler receives one-way notification events from sync on
// background goroutines.
type NotificationHandler interface {
	OnNotification(Notification)
	OnNotificationsDismissed(roomID id.RoomID)
}
