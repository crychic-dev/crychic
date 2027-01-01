// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"slices"
	"strings"

	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

// ForwardVia lists servers that can lead to the room the forward m came
// from.
func ForwardVia(m *state.Message) []string {
	if m == nil {
		return nil
	}
	return ForwardViaLinks(m.Forward, m.Sender)
}

// ForwardViaLinks lists servers that can lead to the room forward fw came from:
// the room ID's own server, if it has one, then those of the original sender
// and of forwarder, the user who forwarded it, who were both in it.
func ForwardViaLinks(fw *state.Forward, forwarder id.UserID) []string {
	if fw == nil || fw.RoomID == "" {
		return nil
	}
	var via []string
	add := func(server string) {
		if server != "" && !slices.Contains(via, server) {
			via = append(via, server)
		}
	}
	if _, server, ok := strings.Cut(string(fw.RoomID), ":"); ok {
		add(server)
	}
	add(fw.Sender.Homeserver())
	add(forwarder.Homeserver())
	return via
}
