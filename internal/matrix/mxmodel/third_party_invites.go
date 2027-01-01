// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/id"
)

// ThirdPartyInvite is an active m.room.third_party_invite waiting to be claimed.
type ThirdPartyInvite struct {
	Token       string
	DisplayName string
	Sender      id.UserID
	SenderName  string
	Timestamp   time.Time
}
