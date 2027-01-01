// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// KnockRequest is a user asking to join a room whose join rule allows
// knocking.
type KnockRequest struct {
	UserID      id.UserID
	DisplayName string
	Abbr        string
	AvatarMXC   id.ContentURIString
	ColorIndex  int
	Reason      string
	RequestedAt time.Time
}

// JoinRuleAllowsKnock reports whether users outside a room with rule may ask
// to join it.
func JoinRuleAllowsKnock(rule event.JoinRule) bool {
	return rule == event.JoinRuleKnock || rule == event.JoinRuleKnockRestricted
}
