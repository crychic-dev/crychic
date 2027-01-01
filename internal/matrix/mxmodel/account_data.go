// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// AccountDataSource is account data as stored on this device, sorted by event
// type.
type AccountDataSource struct {
	Entries []AccountDataEntry
}

// AccountDataEntry is one account data event. Content is the event content as
// pretty-printed JSON.
type AccountDataEntry struct {
	Type    string
	Content string
}
