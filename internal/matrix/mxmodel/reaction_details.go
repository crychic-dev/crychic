// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// ReactionSender identifies a user who reacted with a given key on a message.
type ReactionSender struct {
	UserID      id.UserID
	DisplayName string
	Abbr        string
	AvatarMXC   id.ContentURIString
	ColorIndex  int
}

// ReactionDetails summarizes who reacted with a key on a message and any
// discovered MSC4459 / local image pack metadata for custom mxc:// reactions.
type ReactionDetails struct {
	Key        string
	Senders    []ReactionSender
	SourcePack *ImageSourcePackRef
	InPersonal bool
	Subscribed bool
}
