// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import "crychic/internal/state"

func isPollMessage(m *state.Message) bool {
	return m != nil && !m.IsRedacted && m.Poll != nil
}

func canRerequestKey(m *state.Message) bool {
	return m != nil && !m.IsRedacted && m.DecryptionError != "" && m.MegolmSessionID != "" && m.RoomID != "" && m.Sender != ""
}
