// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"maunium.net/go/mautrix/event"

	"pingwink/internal/state"
)

// previewCandidateURL picks the first web link in a text message's body
// for the homeserver to preview. Matrix permalinks already render as pills.
func previewCandidateURL(msgType, body string) string {
	switch event.MessageType(msgType) {
	case event.MsgText, event.MsgNotice, event.MsgEmote:
	default:
		return ""
	}
	for _, segment := range state.SplitMessageLinks(body) {
		if segment.Web {
			return segment.Text
		}
	}
	return ""
}
