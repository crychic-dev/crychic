// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"maunium.net/go/mautrix/id"
)

// WhoisSession is one device of an account as its homeserver last saw it:
// the latest connection of any of the device's sessions.
type WhoisSession struct {
	DeviceID  id.DeviceID
	IP        string
	LastSeen  time.Time
	UserAgent string
}
